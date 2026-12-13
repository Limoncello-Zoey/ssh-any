package portablelan

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNativeLinkDiscoveryDatagram(t *testing.T) {
	selection := os.Getenv("SSHANY_NATIVE_LINK_TEST")
	if selection == "" {
		t.Skip("set SSHANY_NATIVE_LINK_TEST to one or more local test interface indexes")
	}
	selected := make(map[int]bool)
	for _, value := range strings.Split(selection, ",") {
		index, err := strconv.Atoi(value)
		if err != nil || index < 1 {
			t.Fatalf("invalid test interface index %q", value)
		}
		selected[index] = true
	}
	paths, err := snapshot(Auto)
	if err != nil {
		t.Fatal(err)
	}
	type family struct {
		index int
		v6    bool
	}
	seen := make(map[family]bool)
	for _, p := range paths {
		f := family{p.Index, p.Prefix.Addr().Is6()}
		if !selected[p.Index] || seen[f] || (f.v6 && !p.Prefix.Addr().IsLinkLocalUnicast()) {
			continue
		}
		seen[f] = true
		name := string(p.Kind) + "/" + strconv.Itoa(p.Index) + "/IPv" + map[bool]string{false: "4", true: "6"}[f.v6]
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			receive := make(chan packet, 16)
			listener, err := openSocket(ctx, f.v6, 0, receive)
			if err != nil {
				t.Fatal(err)
			}
			defer listener.conn.Close()
			listener.memberships([]localPath{p})
			if f.v6 && !listener.joined[p.Index] {
				t.Fatal("multicast group not joined")
			}
			sender, err := openSocket(ctx, f.v6, 0, make(chan packet, 1))
			if err != nil {
				t.Fatal(err)
			}
			defer sender.conn.Close()
			port := listener.conn.LocalAddr().(*net.UDPAddr).AddrPort().Port()
			var id [16]byte
			if _, err := rand.Read(id[:]); err != nil {
				t.Fatal(err)
			}
			query := message{Version: protocol, Kind: "query", Challenge: hex.EncodeToString(id[:])}
			if err := sender.announce(p, port, query); err != nil {
				t.Fatal(err)
			}
			for {
				select {
				case pkt := <-receive:
					if pkt.msg != query {
						continue
					}
					if pkt.index != p.Index || pkt.from.Addr().WithZone("") != p.Prefix.Addr() {
						t.Fatalf("unexpected receiving interface or source: %d", pkt.index)
					}
					return
				case <-ctx.Done():
					t.Fatal("send completed but no local copy reached the discovery socket")
				}
			}
		})
	}
	for i := range selected {
		if !seen[family{i, false}] && !seen[family{i, true}] {
			t.Errorf("interface %d has no usable test path", i)
		}
	}
}

func TestNativeUDPPacketInterface(t *testing.T) {
	for _, prefix := range []netip.Prefix{netip.MustParsePrefix("127.0.0.1/8"), netip.MustParsePrefix("::1/128")} {
		t.Run(prefix.String(), func(t *testing.T) {
			interfaces, err := net.Interfaces()
			if err != nil {
				t.Fatal(err)
			}
			var selected *net.Interface
			for _, i := range interfaces {
				if i.Flags&net.FlagLoopback == 0 {
					continue
				}
				addresses, err := i.Addrs()
				if err != nil {
					t.Fatal(err)
				}
				for _, a := range addresses {
					p, _ := netip.ParsePrefix(a.String())
					if p.Addr() == prefix.Addr() {
						selected = &i
						break
					}
				}
			}
			if selected == nil {
				t.Skip("loopback address not available")
			}
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			recv := make(chan packet, 2)
			s, err := openSocket(ctx, prefix.Addr().Is6(), 0, recv)
			if err != nil {
				t.Fatal(err)
			}
			defer s.conn.Close()
			port := s.conn.LocalAddr().(*net.UDPAddr).AddrPort().Port()
			q := message{Version: protocol, Kind: "query", Challenge: "0123456789abcdef0123456789abcdef"}
			if err := s.send(localPath{selected.Name, Wired, selected.Index, prefix}, netip.AddrPortFrom(prefix.Addr(), port), q); err != nil {
				t.Fatal(err)
			}
			select {
			case p := <-recv:
				if p.index != selected.Index || p.from.Addr() != prefix.Addr() || p.msg != q {
					t.Fatalf("wrong UDP interface, source or message: %+v", p)
				}
			case <-ctx.Done():
				t.Fatal("no packet with interface metadata received")
			}
		})
	}
}
