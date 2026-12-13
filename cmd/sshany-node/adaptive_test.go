package main

import (
	"net/netip"
	"testing"

	"sshany/internal/link"
)

func TestSelectedPathsReevaluatesWithoutFallback(t *testing.T) {
	wifi := link.Interface{Name: "wifi", Index: 2, Link: "up", Broadcast: true, Addresses: []netip.Prefix{netip.MustParsePrefix("192.168.1.2/24")}}
	wired := link.Interface{Name: "wired", Index: 3, Link: "no_carrier", Broadcast: true}
	names := []string{"wired"}
	verify := func(want, condition string) {
		t.Helper()
		paths, state := selectedPaths([]link.Interface{wifi, wired}, names)
		if state["wired"] != condition || (want == "" && len(paths) != 0) || (want != "" && (len(paths) != 1 || paths[0].name != "wired" || paths[0].ip.String() != want)) {
			t.Fatalf("states %v paths %v", state, paths)
		}
	}
	verify("", "waiting_for_link")
	wired.Link = "up"
	verify("", "waiting_for_address")
	wired.Addresses = []netip.Prefix{netip.MustParsePrefix("fe80::1/64")}
	verify("", "ipv6_link_local_only")
	wired.Addresses[0] = netip.MustParsePrefix("169.254.2.2/16")
	verify("169.254.2.2/16", "ipv4_broadcast_ready")
	wired.Addresses[0] = netip.MustParsePrefix("169.254.3.3/16")
	verify("169.254.3.3/16", "ipv4_broadcast_ready")
	wired.Link = "down"
	verify("", "waiting_for_link")
}
