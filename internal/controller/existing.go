package controller

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"unicode"

	"golang.org/x/crypto/ssh"
	"sshany/internal/discovery"
)

// ExistingSSH opts into an already authorized system SSH server. Only a
// local temporary Host on that same machine can be used as the inner peer.
type ExistingSSH struct {
	User       string `json:"username"`
	Pin        string `json:"confirmed_fingerprint"`
	BridgePort uint16 `json:"bridge_port"`
}

func (e ExistingSSH) validate(innerPin string, outerPort uint16) error {
	if e.User == "" || len(e.User) > 128 || strings.ContainsFunc(e.User, unicode.IsSpace) || strings.ContainsFunc(e.User, unicode.IsControl) {
		return fmt.Errorf("system SSH requires an explicit account name")
	}
	if !discovery.ValidPin(e.Pin) || e.Pin == innerPin || e.BridgePort == 0 || e.BridgePort == outerPort {
		return fmt.Errorf("system SSH requires a separate confirmed fingerprint and a distinct local Host port")
	}
	return nil
}

func (e ExistingSSH) endpoint() netip.AddrPort { return netip.AddrPortFrom(loopback, e.BridgePort) }

func (e ExistingSSH) openBridge(ctx context.Context, raw net.Conn, remote netip.AddrPort, key ssh.Signer) (net.Conn, error) {
	outer, err := authenticatedClient(raw, remote.String(), e.User, e.Pin, key)
	if err != nil {
		return nil, fmt.Errorf("system SSH authentication: %w", err)
	}
	bridge, err := outer.DialContext(ctx, "tcp4", e.endpoint().String())
	if err != nil {
		_ = outer.Close()
		return nil, fmt.Errorf("system SSH did not grant access to the local temporary Host: %w", err)
	}
	return bridge, nil
}

func authenticatedClient(stream net.Conn, address, user, pin string, key ssh.Signer) (*ssh.Client, error) {
	if key == nil {
		return nil, fmt.Errorf("missing explicit SSH credential")
	}
	conn, channels, requests, err := ssh.NewClientConn(stream, address, &ssh.ClientConfig{
		User:              user,
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(key)},
		HostKeyAlgorithms: []string{ssh.KeyAlgoED25519},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if ssh.FingerprintSHA256(key) != pin {
				return fmt.Errorf("host fingerprint differs from the confirmed identity")
			}
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	return ssh.NewClient(conn, channels, requests), nil
}
