package controller

import (
	"net/netip"
	"testing"
	"time"

	"sshany/internal/discovery"
	"sshany/internal/link"
)

func TestPairRequiresLiveSelectedPathAndIndependentIdentity(t *testing.T) {
	const pin = "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	const nonce = "00000000000000000000000000000001"
	now := time.Now().UTC()
	a := netip.MustParseAddr("192.168.137.1")
	remote := netip.MustParseAddrPort("192.168.137.29:55200")
	all := []link.Interface{
		{Name: "wlan", Index: 14, Link: "up", Addresses: []netip.Prefix{netip.MustParsePrefix("192.168.137.1/24")}},
		{Name: "wire", Index: 17, Link: "up", Addresses: []netip.Prefix{netip.MustParsePrefix("169.254.1.1/16")}},
	}
	p := discovery.Path{Interface: "wlan", Index: 14, Local: a, Remote: remote, FirstSeen: now.Add(-2 * time.Second), Seen: now.Add(-time.Second)}
	c := &discovery.Candidate{Pin: pin, Nonce: nonce, Paths: []discovery.Path{p}}
	base := Selection{Interface: "wlan", Remote: remote, Pin: pin, Nonce: nonce, Candidate: c}
	if got, err := selectPath(base, all, now); err != nil || got.Source != "beacon" || got.Path != p {
		t.Fatalf("fresh path: %+v %v", got, err)
	}
	for _, name := range []string{"wrong interface", "wrong pin", "wrong nonce", "wrong local address", "expired"} {
		t.Run(name, func(t *testing.T) {
			s, at := base, now
			switch name {
			case "wrong interface":
				s.Interface = "wire"
			case "wrong pin":
				s.Pin = "SHA256:BAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
			case "wrong nonce":
				s.Nonce = "00000000000000000000000000000002"
			case "wrong local address":
				s.Local = netip.MustParseAddr("192.168.137.2")
			case "expired":
				at = now.Add(discovery.TTL)
			}
			if got, err := selectPath(s, all, at); err == nil {
				t.Fatalf("unsafe pairing: %+v", got)
			}
		})
	}
	base.Candidate = nil
	if got, err := selectPath(base, all, now.Add(time.Minute)); err != nil || got.Source != "manual" || got.Path.Local != a || !got.Path.Seen.IsZero() {
		t.Fatalf("independent manual path: %+v %v", got, err)
	}
}

func TestVirtualLoopbackRequiresExplicitManualIPv4(t *testing.T) {
	s := Selection{Interface: VirtualLoopback, Remote: netip.MustParseAddrPort("127.0.0.1:12345"), Pin: "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", Nonce: "00000000000000000000000000000001"}
	p, err := Pair(s)
	if err != nil || !p.Confirmed || p.Source != "manual" || p.Path.Local != s.Remote.Addr() || p.Path.Interface != VirtualLoopback {
		t.Fatalf("expected isolated manual pairing: %+v %v", p, err)
	}
	for _, bad := range []Selection{
		{Interface: "not-loopback", Remote: s.Remote, Pin: s.Pin, Nonce: s.Nonce},
		{Interface: VirtualLoopback, Remote: netip.MustParseAddrPort("192.0.2.2:12345"), Pin: s.Pin, Nonce: s.Nonce},
		{Interface: VirtualLoopback, Remote: s.Remote, Pin: s.Pin, Nonce: s.Nonce, Candidate: &discovery.Candidate{}},
	} {
		if p, err := Pair(bad); err == nil {
			t.Fatalf("unexpected virtual pairing: %+v", p)
		}
	}
}

func TestExistingSSHRequiresSeparateIdentityAndManualEndpoint(t *testing.T) {
	const pin = "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	const outerPin = "SHA256:BAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	s := Selection{Interface: VirtualLoopback, Remote: netip.MustParseAddrPort("127.0.0.1:22"), Pin: pin, Nonce: "00000000000000000000000000000001"}
	s.Existing = &ExistingSSH{User: "operator", Pin: outerPin, BridgePort: 49152}
	got, err := Pair(s)
	if err != nil || got.Existing == nil || got.Existing.endpoint().String() != "127.0.0.1:49152" || got.Source != "manual" {
		t.Fatalf("expected explicit nested SSH path, got %+v, %v", got, err)
	}
	for _, existing := range []ExistingSSH{
		{User: "operator", Pin: pin, BridgePort: 49152},
		{User: "operator", Pin: outerPin, BridgePort: 22},
		{User: "operator", Pin: outerPin},
		{Pin: outerPin, BridgePort: 49152},
	} {
		s.Existing = &existing
		if _, err := Pair(s); err == nil {
			t.Fatalf("accepted invalid compatibility pairing: %+v", existing)
		}
	}
	s.Existing = got.Existing
	s.Candidate = &discovery.Candidate{}
	if _, err := Pair(s); err == nil {
		t.Fatal("beacon pairing enabled system SSH compatibility")
	}
}
