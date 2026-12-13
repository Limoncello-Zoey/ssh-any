package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"sshany/internal/link"
)

func promptSetup(input *bufio.Reader, out io.Writer, s status) ([]string, string, string, error) {
	if s.Elevated {
		return nil, "", "", fmt.Errorf("close this window and start SSH-Any as a normal user")
	}
	fmt.Fprintf(out, "SSH-Any | %s (%s/%s) | %s\n", s.Hostname, s.OS, s.Arch, s.User)
	var choices []string
	for _, i := range s.Interfaces {
		if !i.Broadcast {
			continue
		}
		choices = append(choices, i.Name)
		fmt.Fprintf(out, "  %d. %s: %s (%s) %v\n", len(choices), i.Name, i.Link, link.Assess(i, netip.Addr{}), i.Addresses)
	}
	if len(choices) == 0 {
		return nil, "", "", fmt.Errorf("no LAN interface is currently visible; use -serve -interface NAME to wait for a known interface")
	}
	read := func(prompt string) (string, error) {
		fmt.Fprint(out, prompt)
		line, err := input.ReadString('\n')
		return strings.TrimSpace(line), err
	}
	selected, err := read("Select LAN interface numbers separated by commas (Enter to exit): ")
	if errors.Is(err, io.EOF) || selected == "" {
		return nil, "", "", nil
	}
	if err != nil {
		return nil, "", "", err
	}
	var names []string
	for field := range strings.SplitSeq(selected, ",") {
		i, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil || i < 1 || i > len(choices) || slices.Contains(names, choices[i-1]) || len(names) >= 8 {
			return nil, "", "", fmt.Errorf("select up to eight distinct listed interface numbers")
		}
		names = append(names, choices[i-1])
	}
	dir, err := read("Existing receive directory (Enter to disallow uploads): ")
	if err != nil {
		return nil, "", "", err
	}
	catalog, err := read("Local JSON command catalog (Enter to disallow commands): ")
	if err != nil {
		return nil, "", "", err
	}
	return names, dir, catalog, nil
}
