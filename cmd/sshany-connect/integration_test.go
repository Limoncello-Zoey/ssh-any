package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"sshany/internal/host"
	"sshany/internal/operator"
	"sshany/internal/portablecontrol"
)

func TestControllerAcrossProcesses(t *testing.T) {
	binary := os.Getenv("SSHANY_CONNECT_TEST_BINARY")
	if binary == "" {
		t.Skip("set SSHANY_CONNECT_TEST_BINARY to the built controller")
	}
	home := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", home)
	} else {
		t.Setenv("HOME", home)
	}
	if _, err := operator.Init(home, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	key, err := operator.Load(home)
	if err != nil {
		t.Fatal(err)
	}
	account, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	newID := func() *host.Identity {
		t.Helper()
		id, err := host.NewPortableIdentity(key.PublicKey(), account.Username, runtime.GOOS)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	listen := func(id *host.Identity) (string, func()) {
		t.Helper()
		s, err := id.Listen(netip.MustParseAddrPort("127.0.0.1:0"))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); _ = s.Serve(ctx) }()
		stop := func() {
			cancel()
			select {
			case <-done:
			case <-time.After(4 * time.Second):
				t.Error("host did not shut down")
			}
		}
		t.Cleanup(stop)
		return s.Addr().String(), stop
	}
	call := func(input string, args ...string) (string, string, int) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Stdin = strings.NewReader(input)
		var out, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &stderr
		err := cmd.Run()
		if err == nil {
			return out.String(), stderr.String(), 0
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && ctx.Err() == nil {
			return out.String(), stderr.String(), exit.ExitCode()
		}
		t.Fatalf("controller %q failed: %v; %q", args, err, stderr.String())
		return "", "", -1
	}
	status := func(args ...string) portablecontrol.Status {
		t.Helper()
		out, stderr, code := call("", args...)
		var state portablecontrol.Status
		if code != 0 || json.Unmarshal([]byte(out), &state) != nil {
			t.Fatalf("%q gave status %d (%q, %q)", args, code, out, stderr)
		}
		return state
	}
	id := newID()
	if _, stderr, code := call("", "connect", "-link", "wired", "-wait", "1s", "-fingerprint", ssh.FingerprintSHA256(id.HostKey())); code == 0 ||
		!strings.Contains(stderr, "on wired links") {
		t.Fatalf("missing link diagnostic from broker startup: %d %q", code, stderr)
	}
	first, stopFirst := listen(id)
	second, _ := listen(id)
	wrong, _ := listen(newID())
	defer call("", "disconnect")
	st := status("connect", "-address", first, "-fingerprint", ssh.FingerprintSHA256(id.HostKey()))
	if !st.Connected || st.Address != first || st.RunID != id.Nonce() || st.Config == "" {
		t.Fatalf("invalid connect status: %+v", st)
	}
	var command string
	if runtime.GOOS == "windows" {
		command = `findstr . & echo separated 1>&2 & exit /b 29`
	} else {
		command = `cat; printf 'separated\n' >&2; exit 29`
	}
	for _, input := range []string{"first agent call\r\n", "later agent call\r\n"} {
		out, stderr, code := call(input, "run", "-stdin", "--", command)
		if code != 29 || strings.TrimSpace(out) != strings.TrimSpace(input) || strings.TrimSpace(stderr) != "separated" {
			t.Fatalf("run: %d %q %q", code, out, stderr)
		}
	}
	stopFirst()
	deadline := time.Now().Add(3 * time.Second)
	for status("status").Connected {
		if time.Now().After(deadline) {
			t.Fatal("status did not report lost SSH connection")
		}
		time.Sleep(25 * time.Millisecond)
	}
	if _, stderr, code := call("", "rediscover", "-address", wrong); code == 0 || !strings.Contains(stderr, "fingerprint mismatch") {
		t.Fatalf("accepted another run: %d %q", code, stderr)
	}
	if got := status("rediscover", "-address", second); !got.Connected || got.RunID != st.RunID || got.Address != second {
		t.Fatalf("same run rediscover: %+v", got)
	}
	if _, _, code := call("", "run", "--", "whoami"); code != 0 {
		t.Fatalf("command after readdress: %d", code)
	}
	status("disconnect")
	if _, err := os.Stat(st.Config); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("disconnect did not clear profile: %v", err)
	}
	if status("status").Connected {
		t.Fatal("disconnect left active state")
	}
	// Launch the same broker as a directly tracked child so the test can kill it
	// without allowing its normal deferred cleanup to run.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pin := ssh.FingerprintSHA256(id.HostKey())
	broker := exec.CommandContext(ctx, binary, "_broker", "-address", second, "-fingerprint", pin)
	startup, err := broker.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := broker.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			cancel()
			_ = broker.Wait()
		}
	}()
	line, err := bufio.NewReader(startup).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "ready" {
		t.Fatalf("broker startup: %q %v", line, err)
	}
	if _, stderr, code := call("", "connect", "-address", second, "-fingerprint", pin); code == 0 || !strings.Contains(stderr, "active") {
		t.Fatalf("second broker was not excluded: %d %q", code, stderr)
	}
	active := status("status")
	if !active.Connected || active.RunID != st.RunID {
		t.Fatalf("competing process displaced active broker: %+v", active)
	}
	if err := broker.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = broker.Wait()
	waited = true
	if _, err := os.Stat(active.Config); err != nil {
		t.Fatalf("crash did not leave the profile needed for the test: %v", err)
	}
	if status("status").Connected {
		t.Fatal("crashed broker reported connected")
	}
	if _, err := os.Stat(active.Config); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale profile survived cleanup: %v", err)
	}
	if got := status("connect", "-address", second, "-fingerprint", pin); !got.Connected {
		t.Fatal("crashed lease blocked a fresh verified connection")
	}
}
