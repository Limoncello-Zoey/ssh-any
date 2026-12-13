// Package portablelan discovers only approved SSH-Any services on local links.
package portablelan

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"time"

	"sshany/internal/discovery"
	"sshany/internal/path"
)

const Port = 48730
const protocol = "ssh-any/2"
const advertisementInterval = time.Second

var group6 = netip.MustParseAddr("ff12::7368:616e")

type message struct {
	Version     string `json:"v"`
	Kind        string `json:"kind"`
	Challenge   string `json:"challenge,omitempty"`
	Name        string `json:"name,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	RunID       string `json:"run_id,omitempty"`
	Port        uint16 `json:"port,omitempty"`
}

func (m message) valid() bool {
	if m.Version != protocol {
		return false
	}
	if m.Kind == "query" {
		return discovery.ValidNonce(m.Challenge) && m.Port == 0 && m.Fingerprint == "" && m.RunID == "" && m.Name == ""
	}
	return m.Kind == "offer" && m.Port > 0 && len(m.Name) <= 255 && discovery.ValidPin(m.Fingerprint) && discovery.ValidNonce(m.RunID) &&
		(m.Challenge == "" || discovery.ValidNonce(m.Challenge))
}

type packet struct {
	from  netip.AddrPort
	index int
	msg   message
}
type socket struct {
	conn   *net.UDPConn
	v6     bool
	joined map[int]bool
}

func openSocket(ctx context.Context, v6 bool, port int, receive chan<- packet) (*socket, error) {
	network := "udp4"
	if v6 {
		network = "udp6"
	}
	c, err := net.ListenUDP(network, &net.UDPAddr{Port: port})
	if err != nil {
		return nil, err
	}
	if v6 {
		err = path.EnablePacketInfo6(c)
	} else {
		err = path.EnablePacketInfo(c)
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	s := &socket{conn: c, v6: v6, joined: make(map[int]bool)}
	go s.read(ctx, receive)
	return s, nil
}

func (s *socket) read(ctx context.Context, receive chan<- packet) {
	stop := context.AfterFunc(ctx, func() { _ = s.conn.Close() })
	defer stop()
	buf, oob := make([]byte, 64<<10), make([]byte, 256)
	for {
		n, nn, _, from, err := s.conn.ReadMsgUDPAddrPort(buf, oob)
		if err != nil {
			return
		}
		if n > 1024 || nn == 0 {
			continue
		}
		var i int
		if s.v6 {
			i = path.ReceivedInterface6(oob[:nn])
		} else {
			i = path.ReceivedInterface(oob[:nn])
		}
		var m message
		if i <= 0 || from.Port() == 0 || json.Unmarshal(buf[:n], &m) != nil || !m.valid() {
			continue
		}
		select {
		case receive <- packet{from, i, m}:
		case <-ctx.Done():
			return
		default:
		}
	}
}

func (s *socket) memberships(paths []localPath) {
	if !s.v6 {
		return
	}
	want := make(map[int]bool)
	for _, p := range paths {
		if p.Prefix.Addr().Is6() {
			want[p.Index] = true
		}
	}
	for i := range s.joined {
		if !want[i] {
			_ = path.Multicast6(s.conn, group6, i, false)
			delete(s.joined, i)
		}
	}
	for i := range want {
		if !s.joined[i] && path.Multicast6(s.conn, group6, i, true) == nil {
			s.joined[i] = true
		}
	}
}

func (s *socket) send(p localPath, dst netip.AddrPort, m message) error {
	a := p.Prefix.Addr()
	var control []byte
	if s.v6 {
		control = path.Control6(p.Index, a)
	} else {
		control = path.BroadcastControl(p.Index, a)
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_ = s.conn.SetWriteDeadline(time.Now().Add(150 * time.Millisecond))
	_, _, err = s.conn.WriteMsgUDPAddrPort(data, control, dst)
	return err
}

func (s *socket) announce(p localPath, port uint16, m message) error {
	if s.v6 {
		return s.send(p, netip.AddrPortFrom(scoped(group6, p.Index), port), m)
	}
	broadcast := discovery.BroadcastAddr(p.Prefix)
	if !broadcast.IsValid() {
		broadcast = netip.MustParseAddr("255.255.255.255")
	}
	return s.send(p, netip.AddrPortFrom(broadcast, port), m)
}

func socketError(network string, err error) string {
	return fmt.Sprintf("%s discovery: %v", network, err)
}
