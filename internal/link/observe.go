// Package link observes interfaces without opening sockets or changing the network.
package link

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"reflect"
	"sort"
	"time"
)

type Interface struct {
	Index     int            `json:"index"`
	Name      string         `json:"name"`
	Link      string         `json:"link"`
	Broadcast bool           `json:"broadcast"`
	Multicast bool           `json:"multicast"`
	Addresses []netip.Prefix `json:"addresses"`
	Error     string         `json:"address_error,omitempty"`
}

func Snapshot() ([]Interface, error) {
	all, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	out := make([]Interface, 0, len(all))
	for _, n := range all {
		if n.Flags&net.FlagLoopback != 0 {
			continue
		}
		i := Interface{Index: n.Index, Name: n.Name, Link: linkState(n),
			Broadcast: n.Flags&net.FlagBroadcast != 0, Multicast: n.Flags&net.FlagMulticast != 0,
			Addresses: []netip.Prefix{}}
		addrs, err := n.Addrs()
		if err != nil {
			i.Error = err.Error()
		}
		for _, a := range addrs {
			if p, err := netip.ParsePrefix(a.String()); err == nil && (p.Addr().IsGlobalUnicast() || p.Addr().IsLinkLocalUnicast()) {
				i.Addresses = append(i.Addresses, p)
			}
		}
		sort.Slice(i.Addresses, func(a, b int) bool {
			pa, pb := i.Addresses[a], i.Addresses[b]
			if pa.Addr() == pb.Addr() {
				return pa.Bits() < pb.Bits()
			}
			return pa.Addr().Less(pb.Addr())
		})
		out = append(out, i)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Index < out[b].Index })
	return out, nil
}

// Assess reports prerequisites, not reachability. A remote IPv6 link-local
// zone is meaningful only on its receiving host; the chosen interface is local.
func Assess(i Interface, peer netip.Addr) string {
	switch {
	case i.Link == "down" || i.Link == "no_carrier":
		return "waiting_for_link"
	case i.Link != "up":
		return "link_unknown"
	case i.Error != "":
		return "address_unknown"
	case len(i.Addresses) == 0:
		return "waiting_for_address"
	}
	if !peer.IsValid() {
		for _, p := range i.Addresses {
			if p.Addr().Is4() {
				return "ipv4_present"
			}
		}
		for _, p := range i.Addresses {
			if !p.Addr().IsLinkLocalUnicast() {
				return "ipv6_present"
			}
		}
		return "ipv6_link_local_only"
	}
	peer = peer.WithZone("").Unmap()
	sameFamily := false
	inPrefix := false
	for _, p := range i.Addresses {
		if peer.BitLen() == p.Addr().BitLen() {
			sameFamily = true
		}
		if peer == p.Addr() {
			return "peer_is_local_address"
		}
		if p.Contains(peer) {
			inPrefix = true
		}
	}
	if inPrefix {
		return "peer_in_local_prefix"
	}
	if !sameFamily {
		return "waiting_for_peer_address_family"
	}
	return "peer_outside_local_prefix"
}

type Assessment struct {
	Interface
	Condition string `json:"condition"`
}

type Event struct {
	RunID      string       `json:"run_id"`
	At         time.Time    `json:"at"`
	ElapsedMS  int64        `json:"elapsed_ms"`
	Type       string       `json:"type"`
	Interfaces []Assessment `json:"interfaces"`
	Error      string       `json:"error,omitempty"`
}

type Observer struct {
	RunID     string
	Interface string
	Peer      netip.Addr
	started   time.Time
	previous  []Assessment
	lastError string
}

func (o *Observer) Sample(now time.Time, interfaces []Interface, err error) (Event, bool) {
	first := o.started.IsZero()
	if first {
		o.started = now
	}
	e := Event{RunID: o.RunID, At: now.UTC(), ElapsedMS: now.Sub(o.started).Milliseconds()}
	if err != nil {
		e.Type, e.Error = "observation_error", err.Error()
		changed := e.Error != o.lastError
		o.lastError = e.Error
		return e, first || changed
	}
	e.Type, e.Interfaces = "interface_change", []Assessment{}
	if first {
		e.Type = "initial"
	} else if o.lastError != "" {
		e.Type = "observation_recovered"
	}
	for _, i := range interfaces {
		if o.Interface == "" || i.Name == o.Interface {
			e.Interfaces = append(e.Interfaces, Assessment{i, Assess(i, o.Peer)})
		}
	}
	if o.Interface != "" && len(e.Interfaces) == 0 {
		e.Interfaces = append(e.Interfaces, Assessment{Interface: Interface{Name: o.Interface, Link: "absent", Addresses: []netip.Prefix{}}, Condition: "interface_not_present"})
	}
	changed := first || o.lastError != "" || !reflect.DeepEqual(o.previous, e.Interfaces)
	o.previous, o.lastError = e.Interfaces, ""
	return e, changed
}

func (o *Observer) Watch(ctx context.Context, interval time.Duration, once bool, emit func(Event) error) error {
	if interval <= 0 {
		return fmt.Errorf("poll interval must be positive")
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		now := time.Now()
		interfaces, err := Snapshot()
		if event, changed := o.Sample(now, interfaces, err); changed {
			if writeErr := emit(event); writeErr != nil {
				return writeErr
			}
		}
		if once {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
