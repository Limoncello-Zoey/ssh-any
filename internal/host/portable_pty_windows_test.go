package host

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestPortableWindowsTerminalDrainsInputAfterSSHEOF(t *testing.T) {
	if !supportsTerminal() {
		t.Skip("Windows does not provide ConPTY")
	}
	c := newPortableFixture(t).dial(t)
	s, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.RequestPty("xterm", 24, 80, nil); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	s.Stdin = strings.NewReader("echo DRAIN-%OS%\rexit /b 29\r")
	s.Stdout = &out
	if err := s.Shell(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Wait() }()
	select {
	case err := <-done:
		var status *ssh.ExitError
		if !errors.As(err, &status) || status.ExitStatus() != 29 || !strings.Contains(out.String(), "DRAIN-Windows_NT") {
			t.Fatalf("PTY must consume buffered input before exiting: %v, %q", err, out.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("PTY did not process the exit command")
	}
}

func TestPortableWindowsTerminal(t *testing.T) {
	if !supportsTerminal() {
		t.Skip("Windows does not provide ConPTY")
	}
	f := newPortableFixture(t)
	c := f.dial(t)
	s, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.RequestPty("xterm", 24, 80, nil); err != nil {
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
	if err := s.Shell(); err != nil {
		t.Fatal(err)
	}
	chunks := make(chan []byte, 32)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		defer close(chunks)
		for {
			b := make([]byte, 4096)
			n, err := out.Read(b)
			if n != 0 {
				select {
				case chunks <- b[:n]:
				case <-stop:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	var transcript bytes.Buffer
	read := func(marker string) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for !strings.Contains(strings.ToLower(transcript.String()), strings.ToLower(marker)) {
			select {
			case b, ok := <-chunks:
				if !ok {
					t.Fatalf("PTY closed before %q: %q", marker, transcript.String())
				}
				transcript.Write(b)
			case <-deadline:
				t.Fatalf("PTY did not report %q: %q", marker, transcript.String())
			}
		}
	}
	write := func(text string) {
		t.Helper()
		if _, err := io.WriteString(in, text); err != nil {
			t.Fatal(err)
		}
	}
	const measure = `powershell.exe -NoProfile -Command "Write-Output ('WIDTH=' + [Console]::WindowWidth + ';HEIGHT=' + [Console]::WindowHeight)"`
	write(measure + "\r")
	read("WIDTH=80;HEIGHT=24")
	if err := s.WindowChange(37, 93); err != nil {
		t.Fatal(err)
	}
	write(measure + "\r")
	read("WIDTH=93;HEIGHT=37")
	write(`powershell.exe -NoProfile -Command "Write-Output ('READY-' + $env:OS); Start-Sleep 60"` + "\r")
	read("READY-Windows_NT")
	transcript.Reset()
	write("\x03")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	read(cwd + ">")
	write("echo AFTER-%OS%\r")
	read("AFTER-Windows_NT")
	write("exit /b 19\r")
	done := make(chan error, 1)
	go func() { done <- s.Wait() }()
	select {
	case err := <-done:
		var status *ssh.ExitError
		if !errors.As(err, &status) || status.ExitStatus() != 19 {
			t.Fatalf("PTY shell exit: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("PTY shell failed to exit")
	}
	live, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	if err := live.RequestPty("xterm", 24, 80, nil); err != nil {
		t.Fatal(err)
	}
	live.Stdout = io.Discard
	if err := live.Start(`powershell.exe -NoProfile -Command "Start-Sleep 60"`); err != nil {
		t.Fatal(err)
	}
	f.stop()
	select {
	case err := <-f.done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("revocation did not clean up the ConPTY child")
	}
	if err := live.Wait(); err == nil {
		t.Fatal("revoked terminal reported success")
	}
}
