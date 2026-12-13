package portablecontrol

import (
	"bytes"
	"context"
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

func runFixture(t *testing.T, signer ssh.Signer, account string) (*host.Identity, netip.AddrPort) {
	t.Helper()
	id, err := host.NewPortableIdentity(signer.PublicKey(), account, runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	s, err := id.Listen(netip.MustParseAddrPort("127.0.0.1:0"))
	if err != nil {
		t.Fatal(err)
	}
	addr := netip.MustParseAddrPort(s.Addr().String())
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx) }()
	t.Cleanup(func() {
		stop()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("portable host did not stop")
		}
	})
	return id, addr
}

func TestPinnedSessionAndOpenSSHProfile(t *testing.T) {
	home := t.TempDir()
	if _, err := operator.Init(home, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	signer, err := operator.Load(home)
	if err != nil {
		t.Fatal(err)
	}
	account, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	id, addr := runFixture(t, signer, account.Username)
	wrong, wrongAddr := runFixture(t, signer, "not-the-current-account")
	dialer := &net.Dialer{}
	for _, bad := range []struct {
		pin  string
		run  string
		addr netip.AddrPort
	}{
		{ssh.FingerprintSHA256(wrong.HostKey()), "", addr},
		{ssh.FingerprintSHA256(id.HostKey()), wrong.Nonce(), addr},
		{ssh.FingerprintSHA256(wrong.HostKey()), "", wrongAddr},
	} {
		if c, err := Connect(t.Context(), dialer, bad.addr, bad.pin, bad.run, signer); err == nil {
			c.Close()
			t.Fatalf("accepted invalid pin, run or account: %+v", bad)
		}
	}
	c, err := Connect(t.Context(), dialer, addr, ssh.FingerprintSHA256(id.HostKey()), id.Nonce(), signer)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for range 2 {
		var out bytes.Buffer
		if code, err := c.Run(t.Context(), "whoami", nil, &out, io.Discard); err != nil || code != 0 || !strings.EqualFold(strings.TrimSpace(out.String()), account.Username) {
			t.Fatalf("reused run: %q, %d, %v", out.String(), code, err)
		}
	}
	dir := filepath.Join(t.TempDir(), "profile with spaces")
	if err := operator.CreatePrivateDirectory(dir); err != nil {
		t.Fatal(err)
	}
	if err := c.WriteProfile(dir, home); err != nil {
		t.Fatal(err)
	}
	if err := c.WriteProfile(dir, home); err != nil {
		t.Fatal(err)
	}
	key, err := os.ReadFile(filepath.Join(dir, "known_hosts"))
	if err != nil || !strings.HasPrefix(string(key), "run-"+id.Nonce()+".ssh-any ") || strings.Contains(string(key), addr.Addr().String()) {
		t.Fatalf("invalid run-bound host file: %q %v", key, err)
	}
	path, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("system OpenSSH unavailable for generated profile check")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "-F", ProfilePath(dir), Alias, "whoami").CombinedOutput()
	if err != nil || !strings.EqualFold(strings.TrimSpace(string(out)), account.Username) {
		t.Fatalf("OpenSSH with generated profile: %q, %v", out, err)
	}
}
