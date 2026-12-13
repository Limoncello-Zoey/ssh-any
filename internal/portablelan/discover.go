package portablelan

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/netip"
	"slices"
	"strings"
	"time"
)

type Candidate struct {
	Name        string  `json:"name"`
	Fingerprint string  `json:"fingerprint"`
	RunID       string  `json:"run_id"`
	Routes      []Route `json:"routes"`
}

type Result struct {
	State       string      `json:"state"`
	Candidates  []Candidate `json:"candidates"`
	Diagnostics []string    `json:"diagnostics,omitempty"`
}

type scanOptions struct {
	port            uint16
	paths           func(Mode) ([]localPath, error)
	active, passive bool
}

func Discover(ctx context.Context, mode Mode) Result {
	return discover(ctx, mode, scanOptions{Port, snapshot, true, true})
}

func discover(ctx context.Context, mode Mode, opt scanOptions) Result {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var rnd [16]byte
	result := Result{Candidates: []Candidate{}}
	if _, err := rand.Read(rnd[:]); err != nil {
		result.State = "discovery_error"
		result.Diagnostics = []string{err.Error()}
		return result
	}
	query := message{Version: protocol, Kind: "query", Challenge: hex.EncodeToString(rnd[:])}
	packets := make(chan packet, 128)
	var active, passive [2]*socket
	for family, network := range []string{"IPv4", "IPv6"} {
		if opt.active {
			s, err := openSocket(ctx, family == 1, 0, packets)
			if err != nil {
				result.Diagnostics = append(result.Diagnostics, socketError(network+" active", err))
			} else {
				active[family] = s
				defer s.conn.Close()
			}
		}
		if opt.passive {
			s, err := openSocket(ctx, family == 1, int(opt.port), packets)
			if err != nil {
				result.Diagnostics = append(result.Diagnostics, socketError(network+" passive", err))
			} else {
				passive[family] = s
				defer s.conn.Close()
			}
		}
	}
	var paths []localPath
	lastQuery := make(map[localPath]time.Time)
	refresh := func(send bool) {
		current, err := opt.paths(mode)
		if err != nil {
			if !slices.Contains(result.Diagnostics, err.Error()) {
				result.Diagnostics = append(result.Diagnostics, err.Error())
			}
			return
		}
		paths = current
		if passive[1] != nil {
			passive[1].memberships(paths)
		}
		if !send {
			return
		}
		for p := range lastQuery {
			if !slices.Contains(paths, p) {
				delete(lastQuery, p)
			}
		}
		for _, p := range paths {
			if ctx.Err() != nil {
				return
			}
			if s := active[family(p.Prefix.Addr())]; s != nil && time.Since(lastQuery[p]) >= advertisementInterval {
				lastQuery[p] = time.Now()
				_ = s.announce(p, opt.port, query)
			}
		}
	}
	refresh(true)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	type observed struct {
		candidate Candidate
		seen      map[Route]time.Time
	}
	catalog := make(map[string]*observed)
	collect := func(pkt packet) {
		m := pkt.msg
		if m.Kind != "offer" || (m.Challenge != "" && m.Challenge != query.Challenge) {
			return
		}
		key := m.Fingerprint + "/" + m.RunID
		for _, p := range paths {
			if pkt.index != p.Index || !p.accepts(pkt.from.Addr()) {
				continue
			}
			o := catalog[key]
			if o == nil {
				if len(catalog) >= 128 {
					return
				}
				o = &observed{candidate: Candidate{Name: m.Name, Fingerprint: m.Fingerprint, RunID: m.RunID}, seen: make(map[Route]time.Time)}
				catalog[key] = o
			}
			r := Route{Interface: p.Name, Kind: p.Kind, Index: p.Index, Local: scoped(p.Prefix.Addr(), p.Index), Remote: netip.AddrPortFrom(scoped(pkt.from.Addr().WithZone(""), p.Index), m.Port)}
			if !o.seen[r].IsZero() || len(o.seen) < 32 {
				o.seen[r] = time.Now()
			}
		}
	}
loop:
	for {
		select {
		case pkt := <-packets:
			collect(pkt)
		case <-ticker.C:
			refresh(true)
		case <-ctx.Done():
			break loop
		}
	}
	refresh(false)
	for _, o := range catalog {
		for r, seen := range o.seen {
			if time.Since(seen) < 4*advertisementInterval && slices.ContainsFunc(paths, func(p localPath) bool {
				return p.Name == r.Interface && p.Index == r.Index && p.Kind == r.Kind && p.Prefix.Addr() == r.Local.WithZone("") && p.accepts(r.Remote.Addr())
			}) {
				o.candidate.Routes = append(o.candidate.Routes, r)
			}
		}
		slices.SortFunc(o.candidate.Routes, compareRoute)
		if len(o.candidate.Routes) > 0 {
			result.Candidates = append(result.Candidates, o.candidate)
		}
	}
	slices.SortFunc(result.Candidates, func(a, b Candidate) int { return strings.Compare(a.Fingerprint+"/"+a.RunID, b.Fingerprint+"/"+b.RunID) })
	switch {
	case len(result.Candidates) > 0:
		result.State = "candidates_found"
	case len(paths) == 0:
		result.State = "waiting_for_network"
	case active[0] == nil && active[1] == nil && passive[0] == nil && passive[1] == nil:
		result.State = "discovery_unavailable"
	default:
		result.State = "no_candidates_yet"
	}
	return result
}

func compareRoute(a, b Route) int {
	if a.Kind != b.Kind {
		if a.Kind == Wired {
			return -1
		}
		return 1
	}
	if a.Index != b.Index {
		return a.Index - b.Index
	}
	if addr := a.Local.Compare(b.Local); addr != 0 {
		return addr
	}
	return a.Remote.Compare(b.Remote)
}
