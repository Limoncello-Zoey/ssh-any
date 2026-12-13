// Package command runs locally approved, fixed-argument handover checks.
package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const Subsystem = "sshany-command-v1"
const MaxOutput = 64 << 10
const MaxSeconds = 120

type Catalog map[string][]string

func Load(file string) (Catalog, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil || len(b) > 65536 {
		return nil, fmt.Errorf("unreadable or oversized local command catalog")
	}
	var catalog Catalog
	if err := json.Unmarshal(b, &catalog); err != nil {
		return nil, err
	}
	if len(catalog) == 0 || len(catalog) > 64 {
		return nil, fmt.Errorf("catalog requires 1 to 64 entries")
	}
	for name, argv := range catalog {
		if !validName(name) || len(argv) == 0 || len(argv) > 32 || !filepath.IsAbs(argv[0]) {
			return nil, fmt.Errorf("invalid command name or nonabsolute executable in catalog entry %q", name)
		}
		for _, arg := range argv {
			if len(arg) > 4096 || strings.ContainsRune(arg, 0) {
				return nil, fmt.Errorf("invalid argument in catalog entry %q", name)
			}
		}
	}
	return catalog, nil
}

func validName(name string) bool {
	if len(name) == 0 || len(name) > 64 {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

type Request struct {
	Command string `json:"command"`
	Timeout int    `json:"timeout_sec"`
	Limit   int    `json:"max_output_bytes"`
}

func (q Request) Validate() error {
	if !validName(q.Command) || q.Timeout < 1 || q.Timeout > MaxSeconds || q.Limit < 1 || q.Limit > MaxOutput {
		return fmt.Errorf("command must name a local catalog entry; require timeout_sec 1..%d and max_output_bytes 1..%d", MaxSeconds, MaxOutput)
	}
	return nil
}

type Result struct {
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr"`
	ExitCode  int    `json:"exit_code"`
	TimedOut  bool   `json:"timed_out"`
	Truncated bool   `json:"truncated"`
}

type Reply struct {
	Result *Result `json:"result,omitempty"`
	Error  string  `json:"error,omitempty"`
}

type output struct {
	mu           sync.Mutex
	out, err     bytes.Buffer
	remaining    int
	wasTruncated bool
}

type stream struct {
	parent *output
	stderr bool
}

func (w stream) Write(p []byte) (int, error) {
	o := w.parent
	o.mu.Lock()
	defer o.mu.Unlock()
	n := min(len(p), o.remaining)
	b := &o.out
	if w.stderr {
		b = &o.err
	}
	_, _ = b.Write(p[:n])
	o.remaining -= n
	o.wasTruncated = o.wasTruncated || n < len(p)
	return len(p), nil
}

func (c Catalog) Run(parent context.Context, q Request) (Result, error) {
	if err := q.Validate(); err != nil {
		return Result{}, err
	}
	argv := c[q.Command]
	if len(argv) == 0 {
		return Result{}, fmt.Errorf("command %q was not approved on this device", q.Command)
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(q.Timeout)*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	o := output{remaining: q.Limit}
	cmd.Stdout, cmd.Stderr = stream{parent: &o}, stream{parent: &o, stderr: true}
	cmd.WaitDelay = 450 * time.Millisecond
	proc, err := start(cmd)
	if err != nil {
		return Result{}, fmt.Errorf("start approved command: %w", err)
	}
	defer proc.close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timedOut := false
	select {
	case err = <-done:
	case <-ctx.Done():
		proc.kill()
		err = <-done
		timedOut = errors.Is(ctx.Err(), context.DeadlineExceeded)
		if !timedOut {
			return Result{}, ctx.Err()
		}
	}
	r := Result{Stdout: o.out.String(), Stderr: o.err.String(), Truncated: o.wasTruncated || errors.Is(err, exec.ErrWaitDelay), TimedOut: timedOut}
	if timedOut {
		r.ExitCode = -1
		return r, nil
	}
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return Result{}, err
		}
		r.ExitCode = exit.ExitCode()
	}
	return r, nil
}

type process struct {
	kill   func()
	close  func()
	signal func(string) bool
}

// ManagedProcess shares the restricted runner's process-group/job containment.
// Callers are responsible for waiting on cmd and serializing these operations.
type ManagedProcess struct{ process }

func StartManaged(cmd *exec.Cmd) (ManagedProcess, error) {
	p, err := start(cmd)
	return ManagedProcess{p}, err
}

func (p ManagedProcess) Kill()                   { p.kill() }
func (p ManagedProcess) Close()                  { p.close() }
func (p ManagedProcess) Signal(name string) bool { return p.signal(name) }
