package host

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestPortableTerminalShell(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	f := newPortableFixture(t)
	c := f.dial(t)
	s, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.RequestPty("xterm", 24, 80, ssh.TerminalModes{ssh.ECHO: 0}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	s.Stdout = &out
	s.Stdin = strings.NewReader("test -t 0 && printf '\\nSHELL-%s\\n' \"$TERM\"\nexit 19\n")
	if err := s.Shell(); err != nil {
		t.Fatal(err)
	}
	var status *ssh.ExitError
	if err := terminalWait(t, s); !errors.As(err, &status) || status.ExitStatus() != 19 || !strings.Contains(out.String(), "\r\nSHELL-xterm\r\n") {
		t.Fatalf("shell stdout=%q exit=%v", &out, err)
	}
}

func TestPortableTerminalResizeAndInterrupt(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	f := newPortableFixture(t)
	c := f.dial(t)
	s, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.RequestPty("xterm", 24, 80, ssh.TerminalModes{ssh.ECHO: 0, ssh.ISIG: 1, ssh.VINTR: 3}); err != nil {
		t.Fatal(err)
	}
	in, err := s.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(`stty size; read line; stty size; exec sleep 60`); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(out)
	readSize := func(want string) {
		t.Helper()
		result := make(chan string, 1)
		go func() {
			scanner.Scan()
			result <- scanner.Text()
		}()
		select {
		case got := <-result:
			if got != want {
				t.Fatalf("terminal reported %q, expected %q", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("terminal did not report its size")
		}
	}
	readSize("24 80")
	if err := s.WindowChange(37, 93); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(in, "measure\n"); err != nil {
		t.Fatal(err)
	}
	readSize("37 93")
	if _, err := io.WriteString(in, "\x03"); err != nil {
		t.Fatal(err)
	}
	var status *ssh.ExitError
	if err := terminalWait(t, s); !errors.As(err, &status) || status.Signal() != "INT" {
		t.Fatalf("terminal Ctrl+C exit: %v", err)
	}
	// A new terminal channel on this same connection remains available.
	next, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if err := next.RequestPty("xterm", 20, 70, nil); err != nil {
		t.Fatal(err)
	}
	if out, err := next.Output("stty size"); err != nil || strings.TrimSpace(string(out)) != "20 70" {
		t.Fatalf("reused terminal: %q, %v", out, err)
	}
}

func terminalWait(t *testing.T, s *ssh.Session) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- s.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("terminal did not exit")
		return nil
	}
}
