package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"net/netip"
	"os"
	"os/signal"
	"time"

	"sshany/internal/link"
)

func run() error {
	name := flag.String("interface", "", "exact interface name (default: all non-loopback interfaces)")
	peer := flag.String("peer", "", "optional remote address for a local prefix check")
	id := flag.String("run-id", "", "shared experiment identifier")
	once := flag.Bool("once", false, "print initial state and exit")
	interval := flag.Duration("interval", 500*time.Millisecond, "time between observations")
	flag.Parse()
	if flag.NArg() != 0 || *interval < 50*time.Millisecond {
		return fmt.Errorf("unexpected arguments or interval below 50ms")
	}
	var addr netip.Addr
	if *peer != "" {
		var err error
		addr, err = netip.ParseAddr(*peer)
		if err != nil || !(addr.IsGlobalUnicast() || addr.IsLinkLocalUnicast()) {
			return fmt.Errorf("peer must be a unicast LAN address")
		}
	}
	if *id == "" {
		var b [8]byte
		if _, err := rand.Read(b[:]); err != nil {
			return err
		}
		*id = hex.EncodeToString(b[:])
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	o := link.Observer{RunID: *id, Interface: *name, Peer: addr}
	enc := json.NewEncoder(os.Stdout)
	return o.Watch(ctx, *interval, *once, func(e link.Event) error { return enc.Encode(e) })
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
