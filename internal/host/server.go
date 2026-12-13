// Package host provides the explicitly authorized, in-process SSH service.
package host

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"

	"sshany/internal/command"
	"sshany/internal/transfer"
)

const User = "handover"
const AckRequest = "sshany-ack"
const PortableUser = "sshany"
const InfoRequest = "info@ssh-any"

// PortableInfo is returned only inside an authenticated SSH connection.
type PortableInfo struct {
	RunID   string
	Account string
	OS      string
}

func ParseOperatorKey(data []byte) (ssh.PublicKey, error) {
	data = bytes.TrimSpace(data)
	if bytes.ContainsAny(data, "\r\n") || !bytes.HasPrefix(data, []byte("ssh-ed25519 ")) {
		return nil, fmt.Errorf("expected one ssh-ed25519 public key line")
	}
	key, _, options, rest, err := ssh.ParseAuthorizedKey(data)
	if err != nil || len(options) != 0 || len(bytes.TrimSpace(rest)) != 0 || key.Type() != ssh.KeyAlgoED25519 {
		return nil, fmt.Errorf("expected exactly one unadorned ssh-ed25519 public key")
	}
	return key, nil
}

type Server struct {
	listener net.Listener
	identity *Identity
}

type Identity struct {
	config            *ssh.ServerConfig
	hostKey           ssh.PublicKey
	probe             []byte
	commands          command.Catalog
	nonce             string
	active            chan struct{}
	acked             atomic.Bool
	receive           *transfer.Storage
	uploading         atomic.Bool
	keepaliveInterval time.Duration
	keepaliveTimeout  time.Duration
	portable          *PortableInfo
}

func NewIdentity(operator ssh.PublicKey, probe []byte) (*Identity, error) {
	i, err := newIdentity(operator, User, 1)
	if err == nil {
		i.probe = bytes.Clone(probe)
	}
	return i, err
}

func NewPortableIdentity(operator ssh.PublicKey, account, platform string) (*Identity, error) {
	if account == "" || platform == "" {
		return nil, fmt.Errorf("portable identity requires the local account and platform")
	}
	i, err := newIdentity(operator, PortableUser, 8)
	if err == nil {
		i.portable = &PortableInfo{RunID: i.nonce, Account: account, OS: platform}
	}
	return i, err
}

func newIdentity(operator ssh.PublicKey, user string, slots int) (*Identity, error) {
	if operator == nil || operator.Type() != ssh.KeyAlgoED25519 {
		return nil, fmt.Errorf("one Ed25519 operator key is required")
	}
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		return nil, err
	}
	config := &ssh.ServerConfig{
		PublicKeyAuthAlgorithms: []string{ssh.KeyAlgoED25519},
		MaxAuthTries:            3,
		PublicKeyCallback: func(c ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if c.User() != user || !bytes.Equal(key.Marshal(), operator.Marshal()) {
				return nil, fmt.Errorf("not authorized")
			}
			return &ssh.Permissions{}, nil
		},
	}
	config.AddHostKey(signer)
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	return &Identity{config: config, hostKey: signer.PublicKey(), nonce: hex.EncodeToString(nonce[:]), active: make(chan struct{}, slots), keepaliveInterval: 5 * time.Second, keepaliveTimeout: 3 * time.Second}, nil
}

func (i *Identity) HostKey() ssh.PublicKey { return i.hostKey }
func (i *Identity) Nonce() string          { return i.nonce }
func (i *Identity) Acknowledged() bool     { return i.acked.Load() }

// SetReceiveDirectory is called before the identity starts listening.
func (i *Identity) SetReceiveDirectory(s *transfer.Storage) { i.receive = s }

func (i *Identity) SetCommands(c command.Catalog) { i.commands = c }

func Listen(address netip.AddrPort, operator ssh.PublicKey, probe []byte) (*Server, error) {
	i, err := NewIdentity(operator, probe)
	if err != nil {
		return nil, err
	}
	return i.Listen(address)
}

// Listen binds only the selected local address; no wildcard is allowed.
func (i *Identity) Listen(address netip.AddrPort) (*Server, error) {
	a := address.Addr().Unmap()
	if !(a.IsLoopback() || a.IsGlobalUnicast() || a.IsLinkLocalUnicast()) {
		return nil, fmt.Errorf("a concrete unicast bind address is required")
	}
	network := "tcp6"
	if a.Is4() {
		network = "tcp4"
	}
	l, err := net.Listen(network, netip.AddrPortFrom(a, address.Port()).String())
	if err != nil {
		return nil, err
	}
	return &Server{listener: l, identity: i}, nil
}

func (s *Server) HostKey() ssh.PublicKey { return s.identity.HostKey() }
func (s *Server) Addr() net.Addr         { return s.listener.Addr() }
func (s *Server) Close() error           { return s.listener.Close() }

func (s *Server) Serve(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(ctx, func() { _ = s.Close() })
	var workers sync.WaitGroup
	defer func() {
		cancel()
		stop()
		_ = s.Close()
		workers.Wait()
	}()
	connections := make(chan struct{}, 8)
	for {
		raw, err := s.listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		select {
		case connections <- struct{}{}:
		default:
			_ = raw.Close()
			continue
		}
		workers.Go(func() {
			defer func() { <-connections }()
			defer raw.Close()
			stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
			defer stop()
			_ = raw.SetDeadline(time.Now().Add(5 * time.Second))
			conn, channels, requests, err := ssh.NewServerConn(raw, s.identity.config)
			if err != nil {
				return
			}
			select {
			case s.identity.active <- struct{}{}:
			default:
				return
			}
			defer func() {
				s.identity.acked.Store(false)
				<-s.identity.active
			}()
			_ = raw.SetDeadline(time.Time{})
			aliveCtx, endKeepalive := context.WithCancel(ctx)
			keepaliveDone := make(chan struct{})
			go func() {
				defer close(keepaliveDone)
				keepalive(aliveCtx, conn, raw, s.identity.keepaliveInterval, s.identity.keepaliveTimeout)
			}()
			requestsDone := make(chan struct{})
			go func() {
				defer close(requestsDone)
				for r := range requests {
					if info := s.identity.portable; info != nil {
						if r.Type == InfoRequest && r.WantReply && len(r.Payload) == 0 {
							_ = r.Reply(true, ssh.Marshal(*info))
						} else {
							_ = r.Reply(false, nil)
						}
						continue
					}
					accepted := r.Type == AckRequest && r.WantReply && string(r.Payload) == s.identity.nonce
					if accepted {
						s.identity.acked.Store(true)
					}
					_ = r.Reply(accepted, nil)
				}
			}()
			s.handleChannels(conn, channels)
			endKeepalive()
			<-keepaliveDone
			<-requestsDone
		})
	}
}

func (s *Server) handleChannels(conn *ssh.ServerConn, channels <-chan ssh.NewChannel) {
	slots := make(chan struct{}, 4)
	var sessions sync.WaitGroup
	defer func() {
		_ = conn.Close()
		sessions.Wait()
	}()
	for c := range channels {
		if s.identity.portable != nil {
			_ = c.Reject(ssh.Prohibited, "portable command channels not enabled in this preview")
			continue
		}
		if c.ChannelType() != "session" {
			_ = c.Reject(ssh.UnknownChannelType, "only session channels are enabled")
			continue
		}
		select {
		case slots <- struct{}{}:
		default:
			_ = c.Reject(ssh.ResourceShortage, "session limit reached")
			continue
		}
		ch, reqs, err := c.Accept()
		if err != nil {
			<-slots
			continue
		}
		sessions.Go(func() {
			defer func() { <-slots }()
			defer ch.Close()
			for r := range reqs {
				var exec struct{ Command string }
				if r.Type == "subsystem" && ssh.Unmarshal(r.Payload, &exec) == nil && exec.Command == command.Subsystem {
					ok := len(s.identity.commands) != 0 && s.identity.Acknowledged()
					if r.Reply(ok, nil) == nil && ok {
						s.identity.commands.Serve(ch)
					}
					return
				}
				if r.Type == "subsystem" && ssh.Unmarshal(r.Payload, &exec) == nil && exec.Command == transfer.Subsystem {
					id := s.identity
					if id.receive == nil || !id.Acknowledged() || !id.uploading.CompareAndSwap(false, true) {
						_ = r.Reply(false, nil)
						return
					}
					defer id.uploading.Store(false)
					if r.Reply(true, nil) == nil {
						_ = id.receive.Receive(ch)
					}
					return
				}
				if r.Type != "exec" || ssh.Unmarshal(r.Payload, &exec) != nil || exec.Command != "sshany-probe" {
					_ = r.Reply(false, nil)
					continue
				}
				if r.Reply(true, nil) == nil {
					if _, err := ch.Write(s.identity.probe); err == nil {
						_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{0}))
					}
				}
				return
			}
		})
	}
}
