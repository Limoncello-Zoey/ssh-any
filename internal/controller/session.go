// Package controller handles explicitly paired, interface-bound SSH sessions.
package controller

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"runtime"
	"time"

	"golang.org/x/crypto/ssh"

	"sshany/internal/discovery"
	"sshany/internal/host"
	"sshany/internal/link"
	"sshany/internal/path"
)

type Selection struct {
	Interface string               `json:"interface"`
	Local     netip.Addr           `json:"local_address,omitempty"`
	Remote    netip.AddrPort       `json:"remote_address"`
	Pin       string               `json:"confirmed_fingerprint"`
	Nonce     string               `json:"nonce"`
	Candidate *discovery.Candidate `json:"candidate,omitempty"`
	Existing  *ExistingSSH         `json:"existing_ssh,omitempty"`
}

type Pairing struct {
	Confirmed bool           `json:"confirmed"`
	Source    string         `json:"source"`
	Path      discovery.Path `json:"path"`
	Pin       string         `json:"host_fingerprint"`
	Nonce     string         `json:"nonce"`
	Existing  *ExistingSSH   `json:"existing_ssh,omitempty"`
}

const VirtualLoopback = "virtual-loopback"

var loopback = netip.AddrFrom4([4]byte{127, 0, 0, 1})

func Pair(s Selection) (Pairing, error) {
	if s.Interface == VirtualLoopback {
		return selectPath(s, nil, time.Now())
	}
	all, err := link.Snapshot()
	if err != nil {
		return Pairing{}, err
	}
	return selectPath(s, all, time.Now())
}

func selectPath(s Selection, all []link.Interface, now time.Time) (Pairing, error) {
	if s.Interface == "" || !s.Remote.IsValid() || s.Remote.Port() == 0 || !discovery.ValidPin(s.Pin) || !discovery.ValidNonce(s.Nonce) {
		return Pairing{}, fmt.Errorf("select an interface and endpoint, and independently confirm the fingerprint and run nonce")
	}
	remote := s.Remote.Addr()
	if s.Existing != nil {
		if s.Candidate != nil {
			return Pairing{}, fmt.Errorf("system SSH compatibility requires manual pairing")
		}
		if err := s.Existing.validate(s.Pin, s.Remote.Port()); err != nil {
			return Pairing{}, err
		}
	}
	if s.Interface == VirtualLoopback {
		if s.Candidate != nil || remote != loopback || (s.Local.IsValid() && s.Local != loopback) {
			return Pairing{}, fmt.Errorf("virtual-loopback requires a manual 127.0.0.1 endpoint and does not accept a beacon")
		}
		p := discovery.Path{Interface: VirtualLoopback, Local: loopback, Remote: s.Remote}
		return Pairing{Confirmed: true, Source: "manual", Path: p, Pin: s.Pin, Nonce: s.Nonce, Existing: s.Existing}, nil
	}
	if remote.Zone() != "" || !(remote.IsGlobalUnicast() || remote.IsLinkLocalUnicast()) {
		return Pairing{}, fmt.Errorf("remote endpoint must be a unicast LAN address without a zone")
	}
	source := "manual"
	if s.Candidate != nil {
		c := s.Candidate
		if c.Pin != s.Pin || c.Nonce != s.Nonce {
			return Pairing{}, fmt.Errorf("candidate identity does not match the independently confirmed values")
		}
		source = "beacon"
	}
	var selected []discovery.Path
	for _, i := range all {
		if i.Name != s.Interface {
			continue
		}
		if condition := link.Assess(i, remote); condition != "peer_in_local_prefix" {
			return Pairing{}, fmt.Errorf("interface %q: %s", i.Name, condition)
		}
		for _, prefix := range i.Addresses {
			a := prefix.Addr()
			if !prefix.Contains(remote) || a == remote || (s.Local.IsValid() && a != s.Local) {
				continue
			}
			if a.Is4() && (remote == discovery.BroadcastAddr(prefix) || (prefix.Bits() < 31 && remote == prefix.Masked().Addr())) {
				continue
			}
			var firstSeen, seen time.Time
			if c := s.Candidate; c != nil {
				for _, p := range c.Paths {
					age := now.Sub(p.Seen)
					if p.Index == i.Index && p.Interface == i.Name && p.Local == a && p.Remote == s.Remote && age >= 0 && age < discovery.TTL {
						firstSeen = p.FirstSeen
						seen = p.Seen
						break
					}
				}
				if seen.IsZero() {
					continue
				}
			}
			p := discovery.Path{Interface: i.Name, Index: i.Index, Local: a, Remote: s.Remote, FirstSeen: firstSeen, Seen: seen}
			if len(selected) == 0 || selected[len(selected)-1] != p {
				selected = append(selected, p)
			}
		}
	}
	if len(selected) != 1 {
		return Pairing{}, fmt.Errorf("require exactly one current path on %q (found %d); rediscover or select the local address", s.Interface, len(selected))
	}
	return Pairing{Confirmed: true, Source: source, Path: selected[0], Pin: s.Pin, Nonce: s.Nonce, Existing: s.Existing}, nil
}

type Probe struct {
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	User     string `json:"user"`
	Hostname string `json:"hostname"`
	Elevated bool   `json:"elevated"`
}

type Connection struct {
	Connected bool           `json:"connected"`
	ID        string         `json:"session_id"`
	Path      discovery.Path `json:"path"`
	Local     netip.AddrPort `json:"local_endpoint"`
	Peer      netip.AddrPort `json:"remote_endpoint"`
	Env       Probe          `json:"env"`
	Transport string         `json:"transport,omitempty"`
	Bridge    netip.AddrPort `json:"bridge_endpoint,omitzero"`
}

type Session struct {
	raw    net.Conn
	client *ssh.Client
	nonce  string
	info   Connection
}

func (s *Session) ID() string { return s.info.ID }
func (s *Session) Close() error {
	defer s.raw.Close()
	return s.client.Close()
}

func Open(ctx context.Context, p Pairing, keyFile, existingKeyFile string) (*Session, Connection, error) {
	if !p.Confirmed {
		return nil, Connection{}, fmt.Errorf("pairing was not confirmed")
	}
	selection := Selection{Interface: p.Path.Interface, Local: p.Path.Local, Remote: p.Path.Remote, Pin: p.Pin, Nonce: p.Nonce, Existing: p.Existing}
	if p.Source == "beacon" {
		selection.Candidate = &discovery.Candidate{Pin: p.Pin, Nonce: p.Nonce, Paths: []discovery.Path{p.Path}}
	}
	current, err := Pair(selection)
	if err != nil {
		return nil, Connection{}, fmt.Errorf("check selected path: %w", err)
	}
	if current.Path.Index != p.Path.Index {
		return nil, Connection{}, fmt.Errorf("selected interface changed after pairing")
	}
	key, err := readKey(keyFile)
	if err != nil {
		return nil, Connection{}, err
	}
	var existingKey ssh.Signer
	if p.Existing != nil {
		existingKey, err = readKey(existingKeyFile)
		if err != nil {
			return nil, Connection{}, fmt.Errorf("read system SSH credential: %w", err)
		}
	} else if existingKeyFile != "" {
		return nil, Connection{}, fmt.Errorf("system SSH was not explicitly paired")
	}
	return open(ctx, p, key, existingKey)
}

func readKey(keyFile string) (ssh.Signer, error) {
	f, err := os.Open(keyFile)
	if err != nil {
		return nil, fmt.Errorf("open operator private key: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
		return nil, fmt.Errorf("operator key must be a regular file no larger than 64 KiB")
	}
	if runtime.GOOS == "linux" && info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("operator private key permissions allow access by other users")
	}
	b, err := io.ReadAll(io.LimitReader(f, 64<<10+1))
	if err != nil || len(b) > 64<<10 {
		return nil, fmt.Errorf("could not read operator key")
	}
	defer clear(b)
	key, err := ssh.ParsePrivateKey(b)
	if err != nil {
		return nil, fmt.Errorf("parse operator key: %w", err)
	}
	return key, nil
}

func open(ctx context.Context, p Pairing, key, existingKey ssh.Signer) (*Session, Connection, error) {
	var info Connection
	remote, local := p.Path.Remote, p.Path.Local
	if remote.Addr().IsLinkLocalUnicast() && remote.Addr().Is6() {
		remote = netip.AddrPortFrom(remote.Addr().WithZone(p.Path.Interface), remote.Port())
		local = local.WithZone(p.Path.Interface)
	}
	network := "tcp4"
	if remote.Addr().Is6() {
		network = "tcp6"
	}
	d := net.Dialer{LocalAddr: net.TCPAddrFromAddrPort(netip.AddrPortFrom(local, 0))}
	if p.Path.Interface != VirtualLoopback {
		d.Control = path.Bind(p.Path.Index)
	}
	raw, err := d.DialContext(ctx, network, remote.String())
	if err != nil {
		return nil, info, fmt.Errorf("connect via %q: %w", p.Path.Interface, err)
	}
	defer func() {
		if !info.Connected {
			_ = raw.Close()
		}
	}()
	info.Local = raw.LocalAddr().(*net.TCPAddr).AddrPort()
	info.Peer = raw.RemoteAddr().(*net.TCPAddr).AddrPort()
	if info.Local.Addr().WithZone("").Unmap() != p.Path.Local || info.Peer.Addr().WithZone("").Unmap() != p.Path.Remote.Addr() || info.Peer.Port() != remote.Port() {
		return nil, Connection{}, fmt.Errorf("connected endpoints differ from the paired path")
	}
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer stop()
	var transport net.Conn = raw
	var outer netip.AddrPort = remote
	if p.Existing != nil {
		transport, err = p.Existing.openBridge(ctx, raw, remote, existingKey)
		if err != nil {
			return nil, Connection{}, err
		}
		outer = p.Existing.endpoint()
		info.Transport, info.Bridge = "system_ssh", outer
	}
	client, err := authenticatedClient(transport, outer.String(), host.User, p.Pin, key)
	if err != nil {
		return nil, Connection{}, err
	}
	s := &Session{raw: raw, client: client, nonce: p.Nonce}
	probe, err := s.probe()
	if err != nil {
		return nil, Connection{}, fmt.Errorf("environment probe: %w", err)
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, Connection{}, err
	}
	if !stop() {
		return nil, Connection{}, fmt.Errorf("connection timed out")
	}
	info.Connected, info.ID, info.Path, info.Env = true, hex.EncodeToString(id[:]), p.Path, probe
	s.info = info
	return s, info, nil
}

func (s *Session) probe() (Probe, error) {
	var probe Probe
	q, err := s.client.NewSession()
	if err != nil {
		return probe, err
	}
	defer q.Close()
	r, err := q.StdoutPipe()
	if err != nil {
		return probe, err
	}
	if err := q.Start("sshany-probe"); err != nil {
		return probe, err
	}
	const maxProbe = 8192
	data, err := io.ReadAll(io.LimitReader(r, maxProbe+1))
	if err != nil || len(data) > maxProbe {
		return probe, fmt.Errorf("could not read bounded probe output")
	}
	if err := q.Wait(); err != nil {
		return probe, err
	}
	err = json.Unmarshal(data, &probe)
	if err != nil || probe.OS == "" || probe.Hostname == "" || probe.Arch == "" {
		return Probe{}, fmt.Errorf("invalid probe response")
	}
	return probe, nil
}

func (s *Session) Ack(ctx context.Context) error {
	stop := context.AfterFunc(ctx, func() { _ = s.raw.Close() })
	defer stop()
	ok, _, err := s.client.SendRequest(host.AckRequest, true, []byte(s.nonce))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("host did not accept this run nonce")
	}
	return nil
}
