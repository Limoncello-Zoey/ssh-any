package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"time"

	"golang.org/x/crypto/ssh"

	"sshany/internal/discovery"
	"sshany/internal/host"
	"sshany/internal/link"
)

type pathSpec struct {
	name  string
	index int
	ip    netip.Prefix
}

func selectedPaths(all []link.Interface, names []string) ([]pathSpec, map[string]string) {
	var out []pathSpec
	states := make(map[string]string, len(names))
	for _, name := range names {
		states[name] = "interface_not_present"
	}
	for _, i := range all {
		if !slices.Contains(names, i.Name) {
			continue
		}
		states[i.Name] = link.Assess(i, netip.Addr{})
		if i.Link != "up" || !i.Broadcast || i.Error != "" {
			if i.Link == "up" && !i.Broadcast {
				states[i.Name] = "broadcast_unsupported"
			}
			continue
		}
		if states[i.Name] == "ipv4_present" {
			states[i.Name] = "no_broadcast_prefix"
		}
		for _, p := range i.Addresses {
			if discovery.BroadcastAddr(p).IsValid() {
				out = append(out, pathSpec{i.Name, i.Index, p})
				states[i.Name] = "ipv4_broadcast_ready"
			}
		}
	}
	return out, states
}

type bound struct {
	server *host.Server
	done   chan error
	stop   context.CancelFunc
}

func advertise(ctx context.Context, id *host.Identity, name string, interfaces []string, udpPort, sshPort uint16) error {
	sender, err := discovery.NewSender()
	if err != nil {
		return err
	}
	defer sender.Close()
	listeners := map[pathSpec]*bound{}
	lastState := map[string]string{}
	lastError := map[pathSpec]string{}
	lastSent := map[pathSpec]time.Time{}
	var previousAck bool
	closePath := func(p pathSpec, l *bound) {
		l.stop()
		<-l.done
		delete(listeners, p)
		delete(lastSent, p)
	}
	defer func() {
		for p, l := range listeners {
			closePath(p, l)
		}
	}()
	write := json.NewEncoder(os.Stdout).Encode
	pin := ssh.FingerprintSHA256(id.HostKey())
	if err := write(map[string]any{"event": "approved", "host_fingerprint": pin, "nonce": id.Nonce(), "ssh_user": host.User, "interfaces": interfaces}); err != nil {
		return err
	}
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for ctx.Err() == nil {
		all, err := link.Snapshot()
		if err != nil {
			return err
		}
		now := time.Now()
		paths, states := selectedPaths(all, interfaces)
		for _, name := range interfaces {
			if state := states[name]; lastState[name] != state {
				if err := write(map[string]any{"event": "network", "interface": name, "condition": state}); err != nil {
					return err
				}
				lastState[name] = state
			}
		}
		for p, l := range listeners {
			if !slices.Contains(paths, p) {
				closePath(p, l)
				delete(lastError, p)
				if err := write(map[string]any{"event": "path_removed", "interface": p.name, "address": l.server.Addr().String()}); err != nil {
					return err
				}
			}
		}
		if ack := id.Acknowledged(); ack != previousAck {
			if err := write(map[string]any{"event": "discovery_paused", "paused": ack}); err != nil {
				return err
			}
			previousAck = ack
		}
		for _, p := range paths {
			l := listeners[p]
			if l == nil {
				srv, listenErr := id.Listen(netip.AddrPortFrom(p.ip.Addr(), sshPort))
				if listenErr != nil {
					if msg := listenErr.Error(); lastError[p] != msg {
						if err := write(map[string]any{"event": "listen_error", "interface": p.name, "error": msg}); err != nil {
							return err
						}
						lastError[p] = msg
					}
					continue
				}
				pathCtx, stop := context.WithCancel(ctx)
				l = &bound{server: srv, stop: stop, done: make(chan error, 1)}
				listeners[p] = l
				go func() { l.done <- srv.Serve(pathCtx) }()
				delete(lastError, p)
				if err := write(map[string]any{"event": "listening", "interface": p.name, "address": srv.Addr().String()}); err != nil {
					return err
				}
			}
			select {
			case err := <-l.done:
				delete(listeners, p)
				l.stop()
				if err != nil {
					return fmt.Errorf("SSH listener on %s: %w", p.name, err)
				}
				continue
			default:
			}
			if id.Acknowledged() || now.Sub(lastSent[p]) < discovery.Interval {
				continue
			}
			address, _ := netip.ParseAddrPort(l.server.Addr().String())
			lastSent[p] = now
			if err := sender.Send(p.index, p.ip, udpPort, discovery.Beacon{Name: name, Pin: pin, Nonce: id.Nonce(), SSHPort: address.Port()}); err != nil {
				if msg := err.Error(); lastError[p] != msg {
					if err := write(map[string]any{"event": "broadcast_error", "interface": p.name, "error": msg}); err != nil {
						return err
					}
					lastError[p] = msg
				}
			} else {
				delete(lastError, p)
			}
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	return nil
}
