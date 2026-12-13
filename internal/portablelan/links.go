package portablelan

import (
	"fmt"
	"net"
	"net/netip"
	"strconv"

	"sshany/internal/discovery"
	"sshany/internal/link"
	"sshany/internal/path"
)

type Mode string

const (
	Auto     Mode = "auto"
	Wired    Mode = "wired"
	Wireless Mode = "wireless"
)

func ParseMode(value string) (Mode, error) {
	switch m := Mode(value); m {
	case Auto, Wired, Wireless:
		return m, nil
	}
	return "", fmt.Errorf("invalid link mode %q (expected auto, wired or wireless)", value)
}

type adapter struct {
	kind   Mode
	v4, v6 int
}

type localPath struct {
	Name   string
	Kind   Mode
	Index  int
	Prefix netip.Prefix
}

func snapshot(mode Mode) ([]localPath, error) {
	links, err := link.Snapshot()
	if err != nil {
		return nil, err
	}
	metadata, err := adapters(links)
	if err != nil {
		return nil, err
	}
	var out []localPath
	for _, i := range links {
		m, ok := metadata[i.Name]
		if !ok || i.Link != "up" || i.Error != "" || (mode != Auto && mode != m.kind) {
			continue
		}
		for _, p := range i.Addresses {
			if p.Addr().Is4() && i.Broadcast && m.v4 > 0 {
				out = append(out, localPath{i.Name, m.kind, m.v4, p})
			} else if p.Addr().Is6() && i.Multicast && m.v6 > 0 {
				out = append(out, localPath{i.Name, m.kind, m.v6, p})
			}
		}
	}
	return out, nil
}

func scoped(a netip.Addr, index int) netip.Addr {
	if a.Is6() && (a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast()) {
		return a.WithZone(strconv.Itoa(index))
	}
	return a
}

func (p localPath) accepts(peer netip.Addr) bool {
	a := peer.WithZone("").Unmap()
	if a == p.Prefix.Addr() || !p.Prefix.Contains(a) || !(a.IsGlobalUnicast() || a.IsLinkLocalUnicast()) {
		return false
	}
	if a.Is4() && p.Prefix.Bits() <= 30 && (a == p.Prefix.Masked().Addr() || a == discovery.BroadcastAddr(p.Prefix)) {
		return false
	}
	return true
}

type Route struct {
	Interface string         `json:"interface"`
	Kind      Mode           `json:"kind"`
	Index     int            `json:"index"`
	Local     netip.Addr     `json:"local"`
	Remote    netip.AddrPort `json:"remote"`
}

func (r Route) Dialer() *net.Dialer {
	return &net.Dialer{LocalAddr: net.TCPAddrFromAddrPort(netip.AddrPortFrom(r.Local, 0)), Control: path.Bind(r.Index)}
}
