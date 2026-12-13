package command

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCommandFixture(t *testing.T) {
	if len(os.Args) < 4 || os.Args[2] != "--" {
		return
	}
	switch os.Args[3] {
	case "streams":
		fmt.Fprint(os.Stdout, "normal")
		fmt.Fprint(os.Stderr, "diagnostic")
		os.Exit(7)
	case "large":
		fmt.Fprint(os.Stdout, strings.Repeat("x", 128<<10))
		os.Exit(0)
	case "spawn":
		cmd := exec.Command(os.Args[0], "-test.run=^TestCommandFixture$", "--", "child", os.Args[4])
		if err := cmd.Start(); err != nil {
			os.Exit(2)
		}
		fmt.Fprintln(os.Stdout, "child started")
		time.Sleep(10 * time.Second)
		os.Exit(0)
	case "child":
		time.Sleep(1750 * time.Millisecond)
		_ = os.WriteFile(os.Args[4], []byte("child was not stopped"), 0o600)
		os.Exit(0)
	}
}

func TestApprovedCommandResultsAndProcessCleanup(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	args := func(a ...string) []string {
		return append([]string{exe, "-test.run=^TestCommandFixture$", "--"}, a...)
	}
	marker := filepath.Join(t.TempDir(), "child-still-alive")
	c := Catalog{"streams": args("streams"), "large": args("large"), "timeout": args("spawn", marker)}
	if _, err := c.Run(t.Context(), Request{"unapproved", 2, 32}); err == nil {
		t.Fatal("unapproved command was accepted")
	}
	if r, err := c.Run(t.Context(), Request{"streams", 2, 32}); err != nil || r.Stdout != "normal" || r.Stderr != "diagnostic" || r.ExitCode != 7 || r.Truncated || r.TimedOut {
		t.Fatalf("streams: %+v %v", r, err)
	}
	if r, err := c.Run(t.Context(), Request{"large", 2, 23}); err != nil || r.Stdout != strings.Repeat("x", 23) || r.ExitCode != 0 || !r.Truncated || r.TimedOut {
		t.Fatalf("truncation: %+v %v", r, err)
	}
	if r, err := c.Run(t.Context(), Request{"timeout", 1, 64}); err != nil || !r.TimedOut || r.ExitCode != -1 || !strings.Contains(r.Stdout, "child started") {
		t.Fatalf("timeout: %+v %v", r, err)
	}
	time.Sleep(1200 * time.Millisecond)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("command descendant escaped the deadline")
	}
}
