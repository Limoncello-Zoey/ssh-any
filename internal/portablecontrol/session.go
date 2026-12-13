// Package portablecontrol pins and verifies a portable SSH run on the controller.
package portablecontrol

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"sshany/internal/host"
	"sshany/internal/portablelan"
)

const ProbeTimeout = 8 * time.Second

type Connection struct {
	Client      *ssh.Client
	Address     netip.AddrPort
	Fingerprint string
	Key         ssh.PublicKey
	Info        host.PortableInfo
	Route       portablelan.Route
}

func CheckFingerprint(pin string) error {
	encoded, ok := strings.CutPrefix(pin, "SHA256:")
	digest, err := base64.RawStdEncoding.Strict().DecodeString(encoded)
	if !ok || err != nil || len(digest) != 32 || base64.RawStdEncoding.EncodeToString(digest) != encoded {
		return errors.New("expected the displayed SHA256: host fingerprint")
	}
	return nil
}

func Connect(ctx context.Context, dialer *net.Dialer, address netip.AddrPort, fingerprint, runID string, signer ssh.Signer) (*Connection, error) {
	if err := CheckFingerprint(fingerprint); err != nil {
		return nil, err
	}
	if !address.IsValid() || address.Port() == 0 || address.Addr().IsUnspecified() || address.Addr().IsMulticast() || signer == nil {
		return nil, errors.New("a concrete endpoint and operator key are required")
	}
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	raw, err := dialer.DialContext(ctx, "tcp", address.String())
	if err != nil {
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			_ = raw.Close()
		}
	}()
	deadline, _ := ctx.Deadline()
	_ = raw.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer stop()
	session := &Connection{Address: address, Fingerprint: fingerprint}
	cc, channels, requests, err := ssh.NewClientConn(raw, address.String(), &ssh.ClientConfig{
		User:              host.PortableUser,
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyAlgorithms: []string{ssh.KeyAlgoED25519},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if ssh.FingerprintSHA256(key) != fingerprint {
				return errors.New("host fingerprint mismatch; verify the current display on the device")
			}
			session.Key = key
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	session.Client = ssh.NewClient(cc, channels, requests)
	session.Info, err = session.readInfo()
	if err != nil {
		return nil, err
	}
	if runID != "" && session.Info.RunID != runID {
		return nil, errors.New("portable run changed; a new authorization and fingerprint check are required")
	}
	if err := session.probe(); err != nil {
		return nil, err
	}
	if !stop() {
		return nil, ctx.Err()
	}
	if err := raw.SetDeadline(time.Time{}); err != nil {
		return nil, err
	}
	ready = true
	return session, nil
}

func (c *Connection) Close() error {
	if c.Client == nil {
		return nil
	}
	return c.Client.Close()
}

func (c *Connection) readInfo() (host.PortableInfo, error) {
	ok, payload, err := c.Client.SendRequest(host.InfoRequest, true, nil)
	if err != nil {
		return host.PortableInfo{}, err
	}
	var info host.PortableInfo
	if !ok || ssh.Unmarshal(payload, &info) != nil || !validInfo(info) {
		return host.PortableInfo{}, errors.New("missing or invalid authenticated SSH-Any run identity")
	}
	return info, nil
}

func validInfo(info host.PortableInfo) bool {
	decoded, err := hex.DecodeString(info.RunID)
	return err == nil && len(decoded) == 16 && info.Account != "" && len(info.Account) <= 512 &&
		!strings.ContainsAny(info.Account, "\r\n\x00") && (info.OS == "linux" || info.OS == "windows")
}

func (c *Connection) probe() error {
	var who probeBuffer
	if status, err := c.Run(context.Background(), "whoami", nil, &who, io.Discard); err != nil || status != 0 {
		return fmt.Errorf("account check failed (status=%d): %v", status, err)
	}
	name := strings.TrimSpace(who.String())
	match := name == c.Info.Account
	if c.Info.OS == "windows" {
		match = strings.EqualFold(name, c.Info.Account)
	}
	if !match {
		return fmt.Errorf("account check mismatch: authenticated %q, command reported %q", c.Info.Account, name)
	}
	var out probeBuffer
	cmd := `printf '%s\n' ssh-any-ready; exit 17`
	if c.Info.OS == "windows" {
		cmd = `echo ssh-any-ready & exit /b 17`
	}
	// A second session on the same TCP connection verifies the output and status.
	if status, err := c.Run(context.Background(), cmd, nil, &out, io.Discard); err != nil || status != 17 || strings.TrimSpace(out.String()) != "ssh-any-ready" {
		return fmt.Errorf("SSH command and reuse probe failed (status=%d): %v", status, err)
	}
	return nil
}

func (c *Connection) Run(ctx context.Context, command string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	if ctx.Err() != nil || len(command) == 0 || len(command) > 32768 || strings.ContainsRune(command, 0) {
		return -1, errors.New("cannot start command: invalid or canceled request")
	}
	s, err := c.Client.NewSession()
	if err != nil {
		return -1, fmt.Errorf("could not open a new SSH session: %w", err)
	}
	defer s.Close()
	stop := context.AfterFunc(ctx, func() { _ = s.Close() })
	defer stop()
	s.Stdin, s.Stdout, s.Stderr = stdin, stdout, stderr
	if err := s.Start(command); err != nil {
		return -1, fmt.Errorf("SSH command start was not confirmed; do not retry automatically: %w", err)
	}
	err = s.Wait()
	if err == nil {
		return 0, nil
	}
	var status *ssh.ExitError
	if errors.As(err, &status) {
		return status.ExitStatus(), nil
	}
	return -1, fmt.Errorf("command result unknown; do not retry automatically: %w", err)
}

type probeBuffer struct{ bytes.Buffer }

func (b *probeBuffer) Write(data []byte) (int, error) {
	if b.Len()+len(data) > 4096 {
		return 0, errors.New("excessive output from probe")
	}
	return b.Buffer.Write(data)
}
