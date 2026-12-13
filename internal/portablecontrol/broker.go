package portablecontrol

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"sshany/internal/operator"
	"sshany/internal/portablelan"
)

type Request struct {
	Action  string
	Address netip.AddrPort
	Wait    time.Duration
	Command string
	Input   []byte
}

type Frame struct {
	Status *Status `json:",omitempty"`
	Stream string  `json:",omitempty"`
	Data   []byte  `json:",omitempty"`
	Exit   *int    `json:",omitempty"`
	Error  string  `json:",omitempty"`
}

type Status struct {
	Connected                                              bool
	Address, Account, Platform, Fingerprint, RunID, Config string
	Route                                                  *portablelan.Route `json:",omitempty"`
	Link                                                   portablelan.Mode   `json:",omitempty"`
}

type endpoint struct {
	Address    netip.AddrPort
	Token      string
	CertSHA256 [32]byte
}

func Directory(home string) string {
	return filepath.Join(filepath.Dir(operator.PrivatePath(home)), "session")
}

const endpointFile = "local.json"

type broker struct {
	mu               sync.Mutex
	conn             *Connection
	live             bool
	runs             int
	updating         bool
	dir, home, token string
	signer           ssh.Signer
	ctx              context.Context
	stop             context.CancelFunc
	mode             portablelan.Mode
	autoRecover      bool
}

func Serve(ctx context.Context, home string, address netip.AddrPort, mode portablelan.Mode, wait time.Duration, pin string, ready func() error) (result error) {
	dir := Directory(home)
	lease, err := acquireSession(dir)
	if err != nil {
		return err
	}
	defer lease.Close()
	if err := removeSession(dir); err != nil {
		return err
	}
	if err := operator.CreatePrivateDirectory(dir); err != nil {
		return err
	}
	defer func() { result = errors.Join(result, removeSession(dir)) }()
	signer, err := operator.Load(home)
	if err != nil {
		return err
	}
	if !validOverride(mode, address) {
		return errors.New("an explicit address cannot guarantee the requested link type")
	}
	probe, cancel := context.WithTimeout(ctx, wait)
	var c *Connection
	if address.IsValid() {
		c, err = Connect(probe, &net.Dialer{}, address, pin, "", signer)
	} else {
		c, err = connectDiscovered(probe, mode, pin, "", signer)
	}
	cancel()
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	b := &broker{dir: dir, home: home, signer: signer, ctx: ctx, stop: stop, conn: c, live: true, mode: mode, autoRecover: !address.IsValid()}
	defer func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		_ = b.conn.Close()
	}()
	b.observe(c)
	if err := c.WriteProfile(dir, home); err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return err
	}
	b.token = hex.EncodeToString(secret[:])
	cert, err := localCertificate()
	if err != nil {
		return err
	}
	data, err := json.Marshal(endpoint{listener.Addr().(*net.TCPAddr).AddrPort(), b.token, sha256.Sum256(cert.Certificate[0])})
	if err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(dir, endpointFile), data); err != nil {
		return err
	}
	if err := ready(); err != nil {
		return err
	}
	if b.autoRecover {
		go b.recoverLoop()
	}
	server := &http.Server{Handler: http.HandlerFunc(b.handle), ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout: 8 * time.Second, IdleTimeout: 3 * time.Second, MaxHeaderBytes: 4096,
		TLSConfig:   &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13},
		BaseContext: func(net.Listener) context.Context { return ctx }}
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		grace, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if server.Shutdown(grace) != nil {
			_ = server.Close()
		}
	}()
	err = server.ServeTLS(listener, "", "")
	stop()
	<-done
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (b *broker) observe(c *Connection) {
	done := make(chan struct{})
	go func() {
		_ = c.Client.Wait()
		close(done)
		b.mu.Lock()
		defer b.mu.Unlock()
		if c == b.conn {
			b.live = false
		}
	}()
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-b.ctx.Done():
				return
			case <-ticker.C:
			}
			answered := make(chan error, 1)
			go func() { _, _, err := c.Client.SendRequest("keepalive@openssh.com", true, nil); answered <- err }()
			select {
			case <-done:
				return
			case <-b.ctx.Done():
				return
			case err := <-answered:
				if err != nil {
					return
				}
			case <-time.After(3 * time.Second):
				_ = c.Close()
				return
			}
		}
	}()
}

func (b *broker) recoverLoop() {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-b.ctx.Done():
			return
		case <-t.C:
		}
		if b.status().Connected {
			continue
		}
		ctx, cancel := context.WithTimeout(b.ctx, DefaultWait)
		_ = b.reconnect(ctx, netip.AddrPort{}, true)
		cancel()
	}
}

func (b *broker) status() *Status {
	b.mu.Lock()
	defer b.mu.Unlock()
	c := b.conn
	s := &Status{Connected: b.live, Address: c.Address.String(), Account: c.Info.Account, Platform: c.Info.OS,
		Fingerprint: c.Fingerprint, RunID: c.Info.RunID, Config: ProfilePath(b.dir), Link: b.mode}
	if c.Route.Local.IsValid() {
		s.Route = &c.Route
	}
	return s
}

func (b *broker) reconnect(ctx context.Context, address netip.AddrPort, automatic bool) error {
	if !validOverride(b.mode, address) {
		return errors.New("rediscovery must honor the original link restriction")
	}
	b.mu.Lock()
	if automatic && b.live {
		b.mu.Unlock()
		return nil
	}
	if b.updating || b.runs != 0 {
		b.mu.Unlock()
		return errors.New("another session operation or command is active")
	}
	old := b.conn
	if b.live && old.Address == address {
		b.mu.Unlock()
		return nil
	}
	b.updating = true
	b.mu.Unlock()
	defer func() { b.mu.Lock(); b.updating = false; b.mu.Unlock() }()
	var current *Connection
	var err error
	if address.IsValid() {
		current, err = Connect(ctx, &net.Dialer{}, address, old.Fingerprint, old.Info.RunID, b.signer)
	} else {
		current, err = connectDiscovered(ctx, b.mode, old.Fingerprint, old.Info.RunID, b.signer)
	}
	if err != nil {
		return err
	}
	if current.Info != old.Info {
		current.Close()
		return errors.New("the approved run account or platform changed")
	}
	if b.ctx.Err() != nil {
		current.Close()
		return b.ctx.Err()
	}
	if err := current.WriteProfile(b.dir, b.home); err != nil {
		current.Close()
		return err
	}
	b.mu.Lock()
	if b.ctx.Err() != nil {
		b.mu.Unlock()
		current.Close()
		return b.ctx.Err()
	}
	b.conn, b.live = current, true
	b.mu.Unlock()
	b.observe(current)
	_ = old.Close()
	return nil
}

func (b *broker) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/session" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+b.token)) != 1 {
		http.Error(w, "not authorized", http.StatusUnauthorized)
		return
	}
	var req Request
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "invalid controller request", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	encoder := json.NewEncoder(w)
	var mu sync.Mutex
	send := func(f Frame) error {
		mu.Lock()
		defer mu.Unlock()
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := encoder.Encode(f); err != nil {
			return err
		}
		return http.NewResponseController(w).Flush()
	}
	fail := func(err error) { _ = send(Frame{Error: err.Error()}) }
	switch req.Action {
	case "status":
		_ = send(Frame{Status: b.status()})
	case "rediscover":
		wait := min(max(req.Wait, time.Second), time.Minute)
		ctx, cancel := context.WithTimeout(r.Context(), wait)
		defer cancel()
		if err := b.reconnect(ctx, req.Address, false); err != nil {
			fail(err)
			return
		}
		_ = send(Frame{Status: b.status()})
	case "disconnect":
		_ = send(Frame{Status: &Status{}})
		b.stop()
	case "run":
		b.mu.Lock()
		if !b.live || b.updating {
			b.mu.Unlock()
			fail(errors.New("no live SSH connection; check status and rediscover"))
			return
		}
		c := b.conn
		b.runs++
		b.mu.Unlock()
		defer func() { b.mu.Lock(); b.runs--; b.mu.Unlock() }()
		code, err := c.Run(r.Context(), req.Command, strings.NewReader(string(req.Input)), frameWriter{"stdout", send}, frameWriter{"stderr", send})
		if err != nil {
			fail(err)
			return
		}
		_ = send(Frame{Exit: &code})
	default:
		fail(errors.New("unknown controller action"))
	}
}

type frameWriter struct {
	stream string
	send   func(Frame) error
}

func (w frameWriter) Write(data []byte) (int, error) {
	if err := w.send(Frame{Stream: w.stream, Data: data}); err != nil {
		return 0, err
	}
	return len(data), nil
}

func Call(ctx context.Context, home string, req Request, receive func(Frame) error) error {
	dir := Directory(home)
	if err := operator.CheckPrivateDirectory(dir); err != nil {
		return err
	}
	path := filepath.Join(dir, endpointFile)
	if err := operator.CheckPrivateFile(path); err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var target endpoint
	if err := json.Unmarshal(data, &target); err != nil {
		return err
	}
	if target.Address.Addr() != netip.MustParseAddr("127.0.0.1") || target.Address.Port() == 0 || len(target.Token) != 64 {
		return errors.New("invalid local controller endpoint")
	}
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+target.Address.String()+"/session", strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+target.Token)
	transport := &http.Transport{DisableKeepAlives: true, DialContext: (&net.Dialer{Timeout: time.Second}).DialContext,
		TLSHandshakeTimeout: 3 * time.Second,
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true,
			// This is an ephemeral loopback certificate. Pin its exact DER before sending the token.
			VerifyConnection: func(state tls.ConnectionState) error {
				if len(state.PeerCertificates) != 1 || sha256.Sum256(state.PeerCertificates[0].Raw) != target.CertSHA256 {
					return errors.New("wrong local controller certificate")
				}
				return nil
			}}}
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("local controller returned %s", res.Status)
	}
	dec := json.NewDecoder(res.Body)
	for {
		var frame Frame
		if err := dec.Decode(&frame); err != nil {
			if errors.Is(err, io.EOF) {
				return errors.New("controller closed without a result; do not retry a dispatched command")
			}
			return err
		}
		if frame.Error != "" {
			return errors.New(frame.Error)
		}
		if err := receive(frame); err != nil {
			return err
		}
		if frame.Exit != nil || frame.Status != nil {
			return nil
		}
	}
}

func localCertificate() (tls.Certificate, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(10, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}, nil
}
