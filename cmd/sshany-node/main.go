package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"net/netip"
	"os"
	"os/user"
	"runtime"

	"sshany/internal/link"
)

type status struct {
	OS         string           `json:"os"`
	Arch       string           `json:"arch"`
	User       string           `json:"user"`
	Hostname   string           `json:"hostname"`
	Executable string           `json:"executable"`
	Elevated   bool             `json:"elevated"`
	Interfaces []link.Interface `json:"interfaces"`
}

func inspect() (status, error) {
	s := status{OS: runtime.GOOS, Arch: runtime.GOARCH}
	u, err := user.Current()
	if err != nil {
		return s, fmt.Errorf("identify user: %w", err)
	}
	s.User = u.Username
	if s.Elevated, err = elevated(); err != nil {
		return s, fmt.Errorf("check privileges: %w", err)
	}
	if s.Hostname, err = os.Hostname(); err != nil {
		return s, err
	}
	if s.Executable, err = os.Executable(); err != nil {
		return s, err
	}
	s.Interfaces, err = link.Snapshot()
	return s, err
}

func run() error {
	statusOnly := flag.Bool("status", false, "print system and interface status as JSON; do not start SSH")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected arguments; see -help")
	}
	s, err := inspect()
	if err != nil {
		return err
	}
	if *statusOnly {
		return json.NewEncoder(os.Stdout).Encode(s)
	}
	fmt.Printf("SSH-Any | %s (%s/%s) | %s | elevated=%t\n", s.Hostname, s.OS, s.Arch, s.User, s.Elevated)
	for _, i := range s.Interfaces {
		fmt.Printf("  %s: %s (%s) %v\n", i.Name, i.Link, link.Assess(i, netip.Addr{}), i.Addresses)
	}
	fmt.Println("Diagnostic preview only. No SSH service was started or modified.")
	return nil
}

func main() {
	err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if runtime.GOOS == "windows" && len(os.Args) == 1 {
		if s, statErr := os.Stdin.Stat(); statErr == nil && s.Mode()&os.ModeCharDevice != 0 {
			fmt.Print("Press Enter to close...")
			_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		}
	}
	if err != nil {
		os.Exit(1)
	}
}
