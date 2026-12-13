// Package discovery advertises only temporary, locally authorized SSH listeners.
package discovery

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"sshany/internal/link"
	"sshany/internal/path"
)

const Port = 48729
const Interval = time.Second
const TTL = 4 * Interval
const protocol = "ssh-any/1"

type Beacon struct {
	Protocol string `json:"protocol"`
	Name     string `json:"name"`
	Pin      string `json:"host_fingerprint"`
	Nonce    string `json:"nonce"`
	SSHPort  uint16 `json:"ssh_port"`
}

type Path struct {
	Interface string         `json:"interface"`
	Index     int            `json:"interface_index"`
	Local     netip.Addr     `json:"local_address"`
	Remote    netip.AddrPort `json:"remote_address"`
	FirstSeen time.Time      `json:"first_seen,omitzero"`
	Seen      time.Time      `json:"seen,omitzero"`
}

func (p Path) sameEndpoint(other Path) bool {
	return p.Index == other.Index && p.Interface == other.Interface && p.Local == other.Local && p.Remote == other.Remote
}

type Candidate struct {
	Name  string `json:"name"`
	Pin   string `json:"host_fingerprint"`
	Nonce string `json:"nonce"`
	Paths []Path `json:"paths"`
}

type catalog struct{ devices map[string]*Candidate }

func ValidPin(pin string) bool {
	digest, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(pin, "SHA256:"))
	return strings.HasPrefix(pin, "SHA256:") && err == nil && len(digest) == 32
}

func ValidNonce(nonce string) bool {
	b, err := hex.DecodeString(nonce)
	return err == nil && len(b) == 16
}

func (b Beacon) valid() bool {
	return b.Protocol == protocol && b.SSHPort != 0 && len(b.Name) <= 255 && ValidPin(b.Pin) && ValidNonce(b.Nonce)
}

func (c *catalog) expire(now time.Time) {
	for id, d := range c.devices {
		d.Paths = slices.DeleteFunc(d.Paths, func(p Path) bool { return now.Sub(p.Seen) >= TTL })
		if len(d.Paths) == 0 {
			delete(c.devices, id)
		}
	}
}

func (c *catalog) add(b Beacon, p Path) {
	key := b.Pin + "/" + b.Nonce
	d := c.devices[key]
	if d == nil {
		if len(c.devices) >= 128 {
			return
		}
		d = &Candidate{Name: b.Name, Pin: b.Pin, Nonce: b.Nonce}
		c.devices[key] = d
	}
	for i, other := range d.Paths {
		if p.sameEndpoint(other) {
			p.FirstSeen = other.FirstSeen
			d.Paths[i] = p
			return
		}
	}
	if len(d.Paths) < 16 {
		d.Paths = append(d.Paths, p)
	}
}

type Sender struct{ conn *net.UDPConn }

func NewSender() (*Sender, error) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return nil, err
	}
	return &Sender{c}, nil
}

func (s *Sender) Close() error { return s.conn.Close() }

func BroadcastAddr(p netip.Prefix) netip.Addr {
	bits := p.Bits()
	if !p.Addr().Is4() || bits < 1 || bits > 30 {
		return netip.Addr{}
	}
	a := p.Addr().As4()
	binary.BigEndian.PutUint32(a[:], binary.BigEndian.Uint32(a[:])|uint32(1<<(32-bits)-1))
	return netip.AddrFrom4(a)
}

func (s *Sender) Send(index int, local netip.Prefix, port uint16, beacon Beacon) error {
	beacon.Protocol = protocol
	if index <= 0 || !beacon.valid() || port == 0 || !local.Addr().Is4() {
		return fmt.Errorf("invalid broadcast path or beacon")
	}
	b, err := json.Marshal(beacon)
	if err != nil {
		return err
	}
	dst := BroadcastAddr(local)
	if !dst.IsValid() {
		return fmt.Errorf("no broadcast address for %s", local)
	}
	_ = s.conn.SetWriteDeadline(time.Now().Add(250 * time.Millisecond))
	_, _, err = s.conn.WriteMsgUDPAddrPort(b, path.BroadcastControl(index, local.Addr()), netip.AddrPortFrom(dst, port))
	return err
}

func inbound(all []link.Interface, index int, source netip.Addr, port uint16, name string, now time.Time) []Path {
	var out []Path
	for _, i := range all {
		if i.Index != index || i.Link != "up" || i.Error != "" || !i.Broadcast || (name != "" && i.Name != name) {
			continue
		}
		for _, a := range i.Addresses {
			if a.Addr().Is4() && source != a.Addr() && source != a.Masked().Addr() && source != BroadcastAddr(a) && a.Contains(source) {
				out = append(out, Path{Interface: i.Name, Index: i.Index, Local: a.Addr(), Remote: netip.AddrPortFrom(source, port), FirstSeen: now.UTC(), Seen: now.UTC()})
			}
		}
	}
	return out
}

// Discover observes a caller-supplied window. Only peers with a same-prefix
// source and an actual receive interface are returned. Beacons are not proof
// of identity; callers must independently confirm the host fingerprint.
func Discover(ctx context.Context, port uint16, iface string) ([]Candidate, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: int(port)})
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := path.EnablePacketInfo(conn); err != nil {
		return nil, fmt.Errorf("enable receive interface metadata: %w", err)
	}
	addresses, err := link.Snapshot()
	if err != nil {
		return nil, err
	}
	nextRefresh := time.Now().Add(500 * time.Millisecond)
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	c := catalog{devices: make(map[string]*Candidate)}
	// Read the complete datagram even on platforms that error on truncation,
	// then discard oversized inputs before parsing JSON.
	message, oob := make([]byte, 64<<10), make([]byte, 256)
	for ctx.Err() == nil {
		n, control, _, peer, err := conn.ReadMsgUDPAddrPort(message, oob)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			return nil, err
		}
		idx := path.ReceivedInterface(oob[:control])
		if idx == 0 || n > 1024 || !(peer.Addr().IsGlobalUnicast() || peer.Addr().IsLinkLocalUnicast()) {
			continue
		}
		var b Beacon
		if json.Unmarshal(message[:n], &b) != nil || !b.valid() {
			continue
		}
		now := time.Now()
		if !now.Before(nextRefresh) {
			addresses, err = link.Snapshot()
			if err != nil {
				return nil, err
			}
			nextRefresh = now.Add(500 * time.Millisecond)
		}
		c.expire(now)
		for _, p := range inbound(addresses, idx, peer.Addr(), b.SSHPort, iface, now) {
			c.add(b, p)
		}
	}
	end := time.Now()
	c.expire(end)
	current, err := link.Snapshot()
	if err != nil {
		return nil, err
	}
	out := make([]Candidate, 0, len(c.devices))
	for _, d := range c.devices {
		d.Paths = slices.DeleteFunc(d.Paths, func(p Path) bool {
			return !slices.ContainsFunc(inbound(current, p.Index, p.Remote.Addr(), p.Remote.Port(), p.Interface, p.Seen), p.sameEndpoint)
		})
		if len(d.Paths) > 0 {
			out = append(out, *d)
		}
	}
	slices.SortFunc(out, func(a, b Candidate) int { return strings.Compare(a.Pin+"/"+a.Nonce, b.Pin+"/"+b.Nonce) })
	return out, nil
}
