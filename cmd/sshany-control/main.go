package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"sshany/internal/discovery"
)

func run(args []string) error {
	if len(args) == 1 && args[0] == "serve" {
		return serve(os.Stdin, os.Stdout)
	}
	if len(args) == 0 || args[0] != "discover_ssh_hosts" {
		return fmt.Errorf("usage: sshany-control serve | discover_ssh_hosts [-interface NAME] [-wait 3s]")
	}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	iface := f.String("interface", "", "name of the receiving interface, or empty to observe all")
	wait := f.Duration("wait", 3*time.Second, "observation window")
	port := f.Uint("discovery-port", discovery.Port, "UDP discovery port")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if f.NArg() != 0 || *wait <= 0 || *wait > time.Minute || *port == 0 || *port > 65535 {
		return fmt.Errorf("invalid discovery window, port or arguments")
	}
	ctx, cancel := context.WithTimeout(context.Background(), *wait)
	defer cancel()
	candidates, err := discovery.Discover(ctx, uint16(*port), *iface)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		Candidates []discovery.Candidate `json:"candidates"`
	}{candidates})
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		if err == flag.ErrHelp {
			return
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
