// Package host provides the explicitly authorized, in-process SSH service.
package host

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const User = "handover"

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
	config   *ssh.ServerConfig
	hostKey  ssh.PublicKey
	probe    []byte
}

// Listen binds only the selected local address; no wildcard is allowed.
func Listen(address netip.AddrPort, operator ssh.PublicKey, probe []byte) (*Server, error) {
	a := address.Addr().Unmap()
	if !(a.IsLoopback() || a.IsGlobalUnicast() || a.IsLinkLocalUnicast()) || operator == nil || operator.Type() != ssh.KeyAlgoED25519 {
		return nil, fmt.Errorf("a concrete unicast bind address and one Ed25519 operator key are required")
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
			if c.User() != User || !bytes.Equal(key.Marshal(), operator.Marshal()) {
				return nil, fmt.Errorf("not authorized")
			}
			return &ssh.Permissions{}, nil
		},
	}
	config.AddHostKey(signer)
	network := "tcp6"
	if a.Is4() {
		network = "tcp4"
	}
	l, err := net.Listen(network, netip.AddrPortFrom(a, address.Port()).String())
	if err != nil {
		return nil, err
	}
	return &Server{listener: l, config: config, hostKey: signer.PublicKey(), probe: bytes.Clone(probe)}, nil
}

func (s *Server) HostKey() ssh.PublicKey { return s.hostKey }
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
	active := make(chan struct{}, 1)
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
			conn, channels, requests, err := ssh.NewServerConn(raw, s.config)
			if err != nil {
				return
			}
			select {
			case active <- struct{}{}:
			default:
				return
			}
			defer func() { <-active }()
			_ = raw.SetDeadline(time.Time{})
			go ssh.DiscardRequests(requests)
			s.handleChannels(conn, channels)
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
				if r.Type != "exec" || ssh.Unmarshal(r.Payload, &exec) != nil || exec.Command != "sshany-probe" {
					_ = r.Reply(false, nil)
					continue
				}
				if r.Reply(true, nil) == nil {
					if _, err := ch.Write(s.probe); err == nil {
						_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{0}))
					}
				}
				return
			}
		})
	}
}
