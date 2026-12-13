package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/netip"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"sshany/internal/host"
	"sshany/internal/operator"
)

func TestDenialNeverListens(t *testing.T) {
	var out bytes.Buffer
	home, usb := t.TempDir(), t.TempDir()
	if _, err := operator.Init(home, usb); err != nil {
		t.Fatal(err)
	}
	// An occupied address makes accidental binding produce an immediate error.
	occupied, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	addr := occupied.Addr().(*net.TCPAddr).AddrPort()
	if err := serve(t.Context(), strings.NewReader("no\n"), &out, usb, "account", addr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `Account: "account"`) || !strings.Contains(out.String(), "no service started") {
		t.Fatalf("unexpected approval transcript: %q", &out)
	}
}

func TestApprovalCanBeCanceledWithoutInput(t *testing.T) {
	usb := t.TempDir()
	if _, err := operator.Init(t.TempDir(), usb); err != nil {
		t.Fatal(err)
	}
	r, w := io.Pipe()
	defer w.Close()
	defer r.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	id, err := approve(ctx, r, io.Discard, usb, "account")
	if id != nil || err != nil || ctx.Err() != context.DeadlineExceeded {
		t.Fatalf("approval did not stop cleanly on cancellation: %v", err)
	}
}

func TestPortableIdentityLifetime(t *testing.T) {
	home, other, usb := t.TempDir(), t.TempDir(), t.TempDir()
	if _, err := operator.Init(home, usb); err != nil {
		t.Fatal(err)
	}
	if _, err := operator.Init(other, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	load := func(home string) ssh.Signer {
		signer, err := operator.Load(home)
		if err != nil {
			t.Fatal(err)
		}
		return signer
	}
	start := func() (*host.Identity, string, func()) {
		var out bytes.Buffer
		id, err := approve(t.Context(), strings.NewReader("yes\n"), &out, usb, "local account")
		if err != nil || id == nil || !strings.Contains(out.String(), ssh.FingerprintSHA256(id.HostKey())) {
			t.Fatalf("approval or displayed pin: %v (%q)", err, &out)
		}
		s, err := id.Listen(netip.MustParseAddrPort("127.0.0.1:0"))
		if err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- s.Serve(ctx) }()
		return id, s.Addr().String(), func() {
			stop()
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(3 * time.Second):
				t.Error("portable listener did not shut down")
			}
		}
	}
	dial := func(addr, user string, pin ssh.PublicKey, key ssh.Signer) (*ssh.Client, error) {
		return ssh.Dial("tcp", addr, &ssh.ClientConfig{
			User: user, Auth: []ssh.AuthMethod{ssh.PublicKeys(key)},
			HostKeyCallback: ssh.FixedHostKey(pin), Timeout: 2 * time.Second,
		})
	}
	id, addr, stop := start()
	correct := load(home)
	for _, attempt := range []struct {
		user string
		key  ssh.Signer
	}{{host.User, correct}, {host.PortableUser, load(other)}} {
		if c, err := dial(addr, attempt.user, id.HostKey(), attempt.key); err == nil {
			c.Close()
			t.Fatal("accepted legacy mode or wrong key")
		}
	}
	var last *ssh.Client
	for range 2 {
		c, err := dial(addr, host.PortableUser, id.HostKey(), correct)
		if err != nil {
			t.Fatal(err)
		}
		ok, payload, err := c.SendRequest(host.InfoRequest, true, nil)
		var info host.PortableInfo
		if err != nil || !ok || ssh.Unmarshal(payload, &info) != nil || info.RunID != id.Nonce() || info.Account != "local account" || info.OS != runtime.GOOS {
			t.Fatalf("incorrect authenticated run metadata: %+v, %v", info, err)
		}
		if last != nil {
			last.Close()
		}
		last = c
	}
	stop()
	defer last.Close()
	if _, _, err := last.SendRequest(host.InfoRequest, true, nil); err == nil {
		t.Fatal("revocation left an authenticated connection usable")
	}
	newID, newAddr, done := start()
	defer done()
	if newID.Nonce() == id.Nonce() {
		t.Fatal("restart retained the run ID")
	}
	if c, err := dial(newAddr, host.PortableUser, id.HostKey(), correct); err == nil {
		c.Close()
		t.Fatal("old host pin accepted after restart")
	}
	if c, err := dial(newAddr, host.PortableUser, newID.HostKey(), correct); err != nil {
		t.Fatal(err)
	} else {
		c.Close()
	}
}
