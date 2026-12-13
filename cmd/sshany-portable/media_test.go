package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"sshany/internal/host"
	"sshany/internal/operator"
)

func TestMediaBinaryWithUnwritableHome(t *testing.T) {
	binary, readOnly := os.Getenv("SSHANY_MEDIA_HOST_BINARY"), os.Getenv("SSHANY_MEDIA_READONLY_HOME")
	if binary == "" || readOnly == "" {
		t.Skip("set SSHANY_MEDIA_HOST_BINARY and SSHANY_MEDIA_READONLY_HOME for a media smoke test")
	}
	if i, err := os.Stat(readOnly); err != nil || !i.IsDir() {
		t.Fatalf("invalid read-only directory: %v", err)
	}
	if f, err := os.CreateTemp(readOnly, ".sshany-media-probe-*"); err == nil {
		f.Close()
		os.Remove(f.Name())
		t.Fatal("controlled home was writable; run as an ordinary account")
	}
	home, usb := t.TempDir(), filepath.Dir(filepath.Dir(binary))
	pub := operator.PublicPath(usb)
	if _, err := os.Lstat(pub); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("media already contains an operator key or is inaccessible: %v", err)
	}
	if _, err := operator.Init(home, usb); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Remove(pub); err != nil {
			t.Error(err)
		}
	})
	signer, err := operator.Load(home)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(t.Context(), 15*time.Second)
	defer stop()
	cmd := exec.CommandContext(ctx, binary, "-listen", "127.0.0.1:0")
	cmd.Dir = readOnly
	env := "HOME"
	if runtime.GOOS == "windows" {
		env = "USERPROFILE"
	}
	cmd.Env = append(os.Environ(), env+"="+readOnly)
	cmd.Stdin = strings.NewReader("yes\n")
	cmd.Stderr = os.Stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { stop(); _ = cmd.Wait() }()
	line := bufio.NewScanner(pipe)
	var pin string
	var address netip.AddrPort
	for line.Scan() {
		if value, ok := strings.CutPrefix(line.Text(), "Host key: "); ok {
			pin = value
		}
		if _, value, ok := strings.Cut(line.Text(), "Authorized: sshany@"); ok {
			address, err = netip.ParseAddrPort(value)
			if err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if pin == "" || !address.IsValid() {
		t.Fatalf("could not verify media launcher: fingerprint present=%t, address=%v, scanner=%v", pin != "", address, line.Err())
	}
	go io.Copy(io.Discard, pipe)
	c, err := ssh.Dial("tcp4", address.String(), &ssh.ClientConfig{
		User: host.PortableUser, Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)}, Timeout: 2 * time.Second,
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if ssh.FingerprintSHA256(key) != pin {
				return fmt.Errorf("media host fingerprint did not match its display")
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	session, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	got, err := session.Output("whoami")
	if err != nil || !strings.EqualFold(strings.TrimSpace(string(got)), u.Username) {
		t.Fatalf("media host account check: %q, %v", got, err)
	}
}
