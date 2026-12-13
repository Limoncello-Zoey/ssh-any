package link

import (
	"errors"
	"net/netip"
	"testing"
	"time"
)

func iface(index int, name, link string, addresses ...string) Interface {
	i := Interface{Index: index, Name: name, Link: link, Addresses: []netip.Prefix{}}
	for _, a := range addresses {
		i.Addresses = append(i.Addresses, netip.MustParsePrefix(a))
	}
	return i
}

func TestBareCableTimeline(t *testing.T) {
	o := Observer{RunID: "simulated-cable", Interface: "eth0"}
	start := time.Unix(1000, 0)
	wifi := iface(3, "wlan0", "up", "192.168.137.2/24")
	tests := []struct {
		name      string
		ethernet  Interface
		condition string
		emit      bool
	}{
		{"before insertion", iface(2, "eth0", "no_carrier"), "waiting_for_link", true},
		{"carrier only", iface(2, "eth0", "up"), "waiting_for_address", true},
		{"DHCP still pending", iface(2, "eth0", "up"), "waiting_for_address", false},
		{"only IPv6 link local", iface(2, "eth0", "up", "fe80::1/64"), "ipv6_link_local_only", true},
		{"eventual IPv4", iface(2, "eth0", "up", "169.254.5.1/16", "fe80::1/64"), "ipv4_present", true},
		{"cable unplugged, address still assigned", iface(2, "eth0", "no_carrier", "169.254.5.1/16"), "waiting_for_link", true},
		{"carrier returns with old addresses gone", iface(2, "eth0", "up"), "waiting_for_address", true},
		{"reconnect on a new prefix", iface(2, "eth0", "up", "192.168.1.1/24"), "ipv4_present", true},
	}
	for n, tc := range tests {
		e, emit := o.Sample(start.Add(time.Duration(n)*time.Second), []Interface{tc.ethernet, wifi}, nil)
		if emit != tc.emit || e.ElapsedMS != int64(n)*1000 || e.RunID != o.RunID || len(e.Interfaces) != 1 || e.Interfaces[0].Condition != tc.condition || e.Interfaces[0].Name != "eth0" {
			t.Fatalf("%s: %+v, emitted=%v", tc.name, e, emit)
		}
	}
}

func TestDualLinkAndPeerConditions(t *testing.T) {
	peer := netip.MustParseAddr("192.168.137.1")
	wifi := iface(3, "wlan0", "up", "192.168.137.2/24")
	cable := iface(2, "eth0", "up", "169.254.4.1/16")
	o := Observer{Peer: peer}
	e, _ := o.Sample(time.Now(), []Interface{cable, wifi}, nil)
	if len(e.Interfaces) != 2 || e.Interfaces[0].Condition != "peer_outside_local_prefix" || e.Interfaces[1].Condition != "peer_in_local_prefix" {
		t.Fatalf("expected independent assessments, got %+v", e.Interfaces)
	}
	if got := Assess(iface(2, "eth0", "up", "fe80::2/64"), peer); got != "waiting_for_peer_address_family" {
		t.Fatal(got)
	}
	if got := Assess(iface(2, "eth0", "up", "fe80::2/64"), netip.MustParseAddr("fe80::3%eth0")); got != "peer_in_local_prefix" {
		t.Fatal(got)
	}
	if got := Assess(iface(2, "eth0", "up", "192.168.137.2/24", "192.168.137.1/24"), peer); got != "peer_is_local_address" {
		t.Fatal(got)
	}
}

func TestInterfaceMissingAndObservationRecovery(t *testing.T) {
	o := Observer{Interface: "eth0"}
	now := time.Now()
	e, changed := o.Sample(now, nil, nil)
	if !changed || e.Type != "initial" || e.Interfaces[0].Condition != "interface_not_present" {
		t.Fatal(e)
	}
	err := errors.New("temporarily unavailable")
	if e, changed = o.Sample(now, nil, err); !changed || e.Type != "observation_error" {
		t.Fatal(e)
	}
	if _, changed := o.Sample(now, nil, err); changed {
		t.Fatal("duplicate error emitted")
	}
	if e, changed = o.Sample(now, nil, nil); !changed || e.Type != "observation_recovered" {
		t.Fatal(e)
	}
}
