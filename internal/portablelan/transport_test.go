package portablelan

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"
)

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
