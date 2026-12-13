package discovery

import (
	"net/netip"
	"os"
	"testing"
	"time"

	"sshany/internal/link"
)

func TestPathCatalog(t *testing.T) {
	now := time.Now().UTC()
	all := []link.Interface{
		{Index: 2, Name: "wired", Link: "up", Broadcast: true, Addresses: []netip.Prefix{netip.MustParsePrefix("169.254.1.2/16")}},
		{Index: 3, Name: "wifi", Link: "up", Broadcast: true, Addresses: []netip.Prefix{netip.MustParsePrefix("192.168.137.1/24")}},
	}
	peer := netip.MustParseAddr("192.168.137.29")
	if got := inbound(all, 2, peer, 22, "", now); len(got) != 0 {
		t.Fatal("off-prefix source accepted on wired interface")
	}
	if got := inbound(all, 3, peer, 22, "wired", now); len(got) != 0 {
		t.Fatal("wireless packet accepted during wired observation")
	}
	wifi := inbound(all, 3, peer, 22, "wifi", now)
	wired := inbound(all, 2, netip.MustParseAddr("169.254.2.3"), 2222, "wired", now.Add(time.Second))
	if len(wifi) != 1 || len(wired) != 1 {
		t.Fatal("missing path")
	}
	b := Beacon{Pin: "fixture-pin", Nonce: "fixture-nonce", SSHPort: 22}
	c := catalog{devices: make(map[string]*Candidate)}
	c.add(b, wifi[0])
	b.SSHPort = 2222
	c.add(b, wired[0])
	if d := c.devices[b.Pin+"/"+b.Nonce]; len(c.devices) != 1 || len(d.Paths) != 2 || d.Paths[1].Remote.Port() != 2222 {
		t.Fatal("identity must retain both independent paths")
	}
	c.expire(now.Add(TTL))
	if len(c.devices[b.Pin+"/"+b.Nonce].Paths) != 1 {
		t.Fatal("old address not expired")
	}
	c.expire(now.Add(TTL + time.Second))
	if len(c.devices) != 0 {
		t.Fatal("stale device not expired")
	}
}

func TestPathFirstSeenSurvivesRefreshUntilExpiry(t *testing.T) {
	now := time.Now().UTC()
	makePath := func(index int, at time.Time) Path {
		return Path{Interface: "fixture", Index: index, Local: netip.MustParseAddr("192.0.2.1"), Remote: netip.MustParseAddrPort("192.0.2.2:49000"), FirstSeen: at, Seen: at}
	}
	c := catalog{devices: make(map[string]*Candidate)}
	b := Beacon{Pin: "pin", Nonce: "nonce"}
	c.add(b, makePath(1, now))
	c.add(b, makePath(2, now.Add(time.Second)))
	c.add(b, makePath(1, now.Add(2*time.Second)))
	d := c.devices[b.Pin+"/"+b.Nonce]
	if len(d.Paths) != 2 || !d.Paths[0].FirstSeen.Equal(now) || !d.Paths[0].Seen.Equal(now.Add(2*time.Second)) || !d.Paths[1].FirstSeen.Equal(now.Add(time.Second)) {
		t.Fatalf("expected independent path timestamps: %+v", d.Paths)
	}
	c.expire(now.Add(TTL + time.Second))
	if len(d.Paths) != 1 || d.Paths[0].Index != 1 {
		t.Fatalf("expiry must use the last packet, not the first: %+v", d.Paths)
	}
	c.expire(now.Add(TTL + 2*time.Second))
	newTime := now.Add(TTL + 3*time.Second)
	c.add(b, makePath(1, newTime))
	if got := c.devices[b.Pin+"/"+b.Nonce].Paths[0]; !got.FirstSeen.Equal(newTime) {
		t.Fatalf("new observation inherited an expired timestamp: %+v", got)
	}
}

func TestPhysicalBeacon(t *testing.T) {
	iface := os.Getenv("SSHANY_TEST_BEACON_IFACE")
	if iface == "" {
		t.Skip("only use on an authorized test LAN")
	}
	all, err := link.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSender()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, i := range all {
		if i.Name != iface || i.Link != "up" {
			continue
		}
		for _, p := range i.Addresses {
			if !BroadcastAddr(p).IsValid() {
				continue
			}
			b := Beacon{Name: "sshany-physical-test", Pin: "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", Nonce: "00000000000000000000000000000001", SSHPort: 55555}
			for range 5 {
				if err := s.Send(i.Index, p, Port, b); err != nil {
					t.Fatal(err)
				}
				time.Sleep(250 * time.Millisecond)
			}
			return
		}
	}
	t.Fatal("selected interface has no usable IPv4 address")
}
