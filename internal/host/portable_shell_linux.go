package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

func shellCommand(raw string, shell bool) (*exec.Cmd, error) {
	path := os.Getenv("SHELL")
	if !filepath.IsAbs(path) {
		path = "/bin/sh"
	}
	if shell {
		return exec.Command(path), nil
	}
	return exec.Command(path, "-c", raw), nil
}

func exitSignal(state *os.ProcessState) string {
	if state == nil {
		return ""
	}
	if w, ok := state.Sys().(syscall.WaitStatus); ok && w.Signaled() {
		return strings.TrimPrefix(unix.SignalName(w.Signal()), "SIG")
	}
	return ""
}
