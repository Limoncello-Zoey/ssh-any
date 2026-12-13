package portablelan

import (
	"context"
	"fmt"
	"io"
	"net/netip"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"sshany/internal/host"
)

type hostPath struct {
	port      uint16
	stop      context.CancelFunc
	done      <-chan struct{}
	next      time.Time
	lastReply time.Time
	failures  int
}

type hostOptions struct {
	port  uint16
	paths func(Mode) ([]localPath, error)
}

func Serve(ctx context.Context, id *host.Identity, name string, mode Mode, out io.Writer) error {
	return serve(ctx, id, name, mode, out, hostOptions{Port, snapshot})
}

func serve(ctx context.Context, id *host.Identity, name string, mode Mode, out io.Writer, opt hostOptions) error {
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	packets := make(chan packet, 64)
	var sockets [2]*socket
	var retrySocket [2]time.Time
	defer func() {
		for _, s := range sockets {
			if s != nil {
				_ = s.conn.Close()
			}
		}
	}()
	base := message{Version: protocol, Kind: "offer", Name: name, RunID: id.Nonce(), Fingerprint: ssh.FingerprintSHA256(id.HostKey())}
	if len(base.Name) > 255 {
		base.Name = ""
	}
	paths := make(map[localPath]*hostPath)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	var waiting = false
	refresh := func() {
		now := time.Now()
		all, err := opt.paths(mode)
		if err != nil {
			all = nil
		}
		present := make(map[localPath]bool, len(all))
		for _, p := range all {
			present[p] = true
		}
		for p, live := range paths {
			if !present[p] {
				if live.stop != nil {
					live.stop()
				}
				delete(paths, p)
			}
		}
		for i, s := range sockets {
			if s == nil && !now.Before(retrySocket[i]) {
				s, err = openSocket(ctx, i == 1, int(opt.port), packets)
				if err != nil {
					retrySocket[i] = now.Add(4 * time.Second)
				} else {
					sockets[i] = s
				}
			}
			if s != nil {
				s.memberships(all)
			}
		}
		active := 0
		for _, p := range all {
			if ctx.Err() != nil {
				return
			}
			live := paths[p]
			if live == nil {
				live = &hostPath{}
				paths[p] = live
			}
			if live.done != nil {
				select {
				case <-live.done:
					live.port = 0
					live.done = nil
					live.stop()
					live.stop = nil
				default:
				}
			}
			if now.Before(live.next) {
				if live.port > 0 {
					active++
				}
				continue
			}
			if live.port == 0 {
				s, err := id.Listen(netip.AddrPortFrom(scoped(p.Prefix.Addr(), p.Index), 0))
				if err != nil {
					live.next = now.Add(backoff(live.failures))
					live.failures++
					continue
				}
				addr := netip.MustParseAddrPort(s.Addr().String())
				pathCtx, stop := context.WithCancel(ctx)
				done := make(chan struct{})
				live.port, live.stop, live.done = addr.Port(), stop, done
				live.failures = 0
				workers.Go(func() { defer close(done); _ = s.Serve(pathCtx) })
			}
			active++
			live.next = now.Add(advertisementInterval)
			if sock := sockets[family(p.Prefix.Addr())]; sock != nil {
				offer := base
				offer.Port = live.port
				if sock.announce(p, opt.port, offer) != nil {
					live.next = now.Add(backoff(live.failures))
					live.failures++
				} else {
					live.failures = 0
				}
			}
		}
		if active == 0 && !waiting {
			_, _ = fmt.Fprintln(out, "Waiting for a usable local network address.")
			waiting = true
		}
		if active != 0 && waiting {
			_, _ = fmt.Fprintln(out, "Local network available; advertising authorized SSH.")
			waiting = false
		}
	}
	refresh()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			refresh()
		case q := <-packets:
			if q.msg.Kind != "query" {
				continue
			}
			for p, live := range paths {
				if live.port == 0 || p.Index != q.index || !p.accepts(q.from.Addr()) || time.Since(live.lastReply) < 200*time.Millisecond {
					continue
				}
				sock := sockets[family(p.Prefix.Addr())]
				if sock == nil {
					continue
				}
				live.lastReply = time.Now()
				offer := base
				offer.Port = live.port
				offer.Challenge = q.msg.Challenge
				_ = sock.send(p, netip.AddrPortFrom(scoped(q.from.Addr().WithZone(""), p.Index), q.from.Port()), offer)
				break
			}
		}
	}
}

func family(a netip.Addr) int {
	if a.Is6() {
		return 1
	}
	return 0
}

func backoff(n int) time.Duration { return time.Second << min(n, 2) }
