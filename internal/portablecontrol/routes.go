package portablecontrol

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"net/netip"
	"sshany/internal/portablelan"
	"sync"
	"time"
)

const ScanWindow = 1600 * time.Millisecond
const DefaultWait = 15 * time.Second

type routeOffer struct {
	route portablelan.Route
	runID string
}
type routeProbe func(context.Context, routeOffer) (*Connection, error)

func connectDiscovered(ctx context.Context, mode portablelan.Mode, pin, runID string, signer ssh.Signer) (*Connection, error) {
	if err := CheckFingerprint(pin); err != nil {
		return nil, err
	}
	var last error
	for pause := 250 * time.Millisecond; ctx.Err() == nil; pause = min(2*pause, 2*time.Second) {
		scan, cancel := context.WithTimeout(ctx, ScanWindow)
		result := portablelan.Discover(scan, mode)
		cancel()
		var routes []routeOffer
		for _, device := range result.Candidates {
			if device.Fingerprint != pin || (runID != "" && device.RunID != runID) {
				continue
			}
			for _, route := range device.Routes {
				if mode == portablelan.Auto || route.Kind == mode {
					routes = append(routes, routeOffer{route, device.RunID})
				}
			}
		}
		if len(routes) == 0 {
			state := result.State
			if state == "candidates_found" {
				state = "no_matching_approved_run"
			}
			last = fmt.Errorf("%s on %s links", state, mode)
		} else {
			c, err := pickRoute(ctx, routes, func(ctx context.Context, o routeOffer) (*Connection, error) {
				c, err := Connect(ctx, o.route.Dialer(), o.route.Remote, pin, o.runID, signer)
				if err == nil {
					c.Route = o.route
				}
				return c, err
			})
			if err == nil {
				return c, nil
			}
			last = fmt.Errorf("approved run advertised but not yet reachable: %w", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(pause):
		}
	}
	return nil, errors.Join(ctx.Err(), last)
}

func pickRoute(ctx context.Context, offers []routeOffer, probe routeProbe) (*Connection, error) {
	ctx, stop := context.WithCancel(ctx)
	type attempt struct {
		conn  *Connection
		err   error
		wired bool
	}
	results := make(chan attempt, len(offers))
	var workers sync.WaitGroup
	defer func() {
		stop()
		workers.Wait()
		close(results)
		for r := range results {
			if r.conn != nil {
				_ = r.conn.Close()
			}
		}
	}()
	wired := 0
	// Start both classes independently. An unresponsive wired path cannot block wireless.
	var limits = map[bool]chan struct{}{true: make(chan struct{}, 4), false: make(chan struct{}, 4)}
	for _, o := range offers {
		isWired := o.route.Kind == portablelan.Wired
		if isWired {
			wired++
		}
		workers.Go(func() {
			select {
			case limits[isWired] <- struct{}{}:
				defer func() { <-limits[isWired] }()
			case <-ctx.Done():
				results <- attempt{err: ctx.Err(), wired: isWired}
				return
			}
			attemptCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			c, err := probe(attemptCtx, o)
			results <- attempt{c, err, isWired}
		})
	}
	var fallback *Connection
	defer func() {
		if fallback != nil {
			_ = fallback.Close()
		}
	}()
	var grace <-chan time.Time
	var last error
	for range offers {
		select {
		case r := <-results:
			if r.wired {
				wired--
			}
			if r.err != nil {
				last = r.err
			}
			if r.conn != nil {
				if r.wired {
					return r.conn, nil
				}
				if fallback == nil {
					fallback = r.conn
					grace = time.After(900 * time.Millisecond)
				} else {
					_ = r.conn.Close()
				}
			}
			if wired == 0 && fallback != nil {
				c := fallback
				fallback = nil
				return c, nil
			}
		case <-grace:
			c := fallback
			fallback = nil
			return c, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if last == nil {
		last = errors.New("no usable local route")
	}
	return nil, last
}

func validOverride(mode portablelan.Mode, address netip.AddrPort) bool {
	return !address.IsValid() || mode == portablelan.Auto
}
