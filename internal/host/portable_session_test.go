package host

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"sshany/internal/operator"
)

type portableFixture struct {
	home     string
	identity *Identity
	addr     netip.AddrPort
	key      ssh.Signer
	stop     context.CancelFunc
	done     <-chan error
}

func newPortableFixture(t *testing.T) portableFixture {
	t.Helper()
	home := t.TempDir()
	if _, err := operator.Init(home, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	key, err := operator.Load(home)
	if err != nil {
		t.Fatal(err)
	}
	id, err := NewPortableIdentity(key.PublicKey(), "session-test", runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := id.Listen(netip.MustParseAddrPort("127.0.0.1:0"))
	if err != nil {
		t.Fatal(err)
	}
	addr := netip.MustParseAddrPort(srv.Addr().String())
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		defer close(done)
		done <- srv.Serve(ctx)
	}()
	t.Cleanup(func() {
		stop()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("server did not clean up its active commands")
		}
	})
	return portableFixture{home, id, addr, key, stop, done}
}

func (f portableFixture) dial(t *testing.T) *ssh.Client {
	t.Helper()
	c, err := ssh.Dial("tcp4", f.addr.String(), &ssh.ClientConfig{
		User: PortableUser, Auth: []ssh.AuthMethod{ssh.PublicKeys(f.key)},
		HostKeyCallback: ssh.FixedHostKey(f.identity.HostKey()), Timeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func osCommand(linux, windows string) string {
	if runtime.GOOS == "windows" {
		return windows
	}
	return linux
}

func TestPortableAcceptsUnregisteredCommands(t *testing.T) {
	c := newPortableFixture(t).dial(t)
	for i, command := range []string{
		osCommand(`cat; printf 'first-err\n' >&2; exit 23`, `findstr . & echo first-err 1>&2 & exit /b 23`),
		osCommand(`cat; printf 'second-err\n' >&2; exit 23`, `findstr . & echo second-err 1>&2 & exit /b 23`),
	} {
		s, err := c.NewSession()
		if err != nil {
			t.Fatal(err)
		}
		input := "unregistered input over SSH"
		var out, stderr bytes.Buffer
		s.Stdin, s.Stdout, s.Stderr = strings.NewReader(input+osCommand("\n", "\r\n")), &out, &stderr
		err = s.Run(command)
		s.Close()
		var status *ssh.ExitError
		if !errors.As(err, &status) || status.ExitStatus() != 23 || strings.TrimSpace(out.String()) != input ||
			strings.TrimSpace(stderr.String()) != []string{"first-err", "second-err"}[i] {
			t.Fatalf("command %d: stdout=%q stderr=%q exit=%v", i, &out, &stderr, err)
		}
	}
}

func TestPortableOpenSSHExec(t *testing.T) {
	path, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("system OpenSSH client not found")
	}
	f := newPortableFixture(t)
	knownHosts := filepath.Join(t.TempDir(), "known_hosts")
	line := knownhosts.Line([]string{f.addr.String()}, f.identity.HostKey())
	if err := os.WriteFile(knownHosts, []byte(line+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	args := []string{"-F", "none", "-oBatchMode=yes", "-oIdentitiesOnly=yes",
		"-oStrictHostKeyChecking=yes", "-oGlobalKnownHostsFile=none", `-oUserKnownHostsFile="` + filepath.ToSlash(knownHosts) + `"`,
		"-i", operator.PrivatePath(f.home), "-p", strconv.Itoa(int(f.addr.Port())),
		PortableUser + "@127.0.0.1"}
	cmd := exec.CommandContext(ctx, path, append([]string{"-T"}, append(args, osCommand(`printf 'ordinary ssh\n'; exit 17`, `echo ordinary ssh & exit /b 17`))...)...)
	out, err := cmd.CombinedOutput()
	var status *exec.ExitError
	if !errors.As(err, &status) || status.ExitCode() != 17 || strings.TrimSpace(string(out)) != "ordinary ssh" {
		t.Fatalf("OpenSSH result: %q, %v", out, err)
	}
	if supportsTerminal() {
		remote := osCommand(`test -t 0 && printf 'openssh tty\n'`, `powershell.exe -NoProfile -Command "if ([Console]::WindowWidth -le 0) { exit 7 }; Write-Output ('openssh ' + 'tty')"`)
		cmd := exec.CommandContext(ctx, path, append([]string{"-tt"}, append(args, remote)...)...)
		if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "openssh tty") {
			t.Fatalf("OpenSSH PTY result: %q, %v", out, err)
		}
	}
}

func TestPortableInterruptedAndRevokedCommands(t *testing.T) {
	f := newPortableFixture(t)
	c := f.dial(t)
	start := func() *ssh.Session {
		t.Helper()
		s, err := c.NewSession()
		if err != nil {
			t.Fatal(err)
		}
		pipe, err := s.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Start(osCommand(`printf 'ready\n'; sleep 60`, `echo ready & ping -n 60 127.0.0.1 >nul`)); err != nil {
			t.Fatal(err)
		}
		ready := make(chan string, 1)
		go func() {
			buf := make([]byte, 5)
			_, _ = io.ReadFull(pipe, buf)
			ready <- string(buf)
		}()
		select {
		case s := <-ready:
			if s != "ready" {
				t.Fatalf("startup marker: %q", s)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("never received startup marker")
		}
		return s
	}
	session := start()
	if err := session.Signal(ssh.SIGTERM); err != nil {
		t.Fatal(err)
	}
	interrupted := make(chan error, 1)
	go func() { interrupted <- session.Wait() }()
	select {
	case err := <-interrupted:
		var status *ssh.ExitError
		if !errors.As(err, &status) || status.ExitStatus() != 143 {
			t.Fatalf("wrong interrupt result: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("signal did not terminate the command tree")
	}
	live := start() // Signal did not invalidate the authenticated connection.
	f.stop()
	select {
	case err := <-f.done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("revocation did not close the connection and clean up the live command")
	}
	if err := live.Wait(); err == nil {
		t.Fatal("revoked command reported success")
	}
}
