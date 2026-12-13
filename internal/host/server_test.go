package host

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"net/netip"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func testKey(t *testing.T) ssh.Signer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func TestOperatorKey(t *testing.T) {
	encoded := string(ssh.MarshalAuthorizedKey(testKey(t).PublicKey()))
	if _, err := ParseOperatorKey([]byte(encoded)); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", "junk\n" + encoded, encoded + encoded, "restrict " + encoded, "-----BEGIN OPENSSH PRIVATE KEY-----"} {
		if _, err := ParseOperatorKey([]byte(invalid)); err == nil {
			t.Fatal("accepted malformed or non-public input")
		}
	}
}

func TestAuthorizedProbeAndCleanup(t *testing.T) {
	key, wrong := testKey(t), testKey(t)
	srv, err := Listen(netip.MustParseAddrPort("127.0.0.1:0"), key.PublicKey(), []byte("environment\n"))
	if err != nil {
		t.Fatal(err)
	}
	address := srv.Addr().String()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	for _, tc := range []struct {
		name string
		user string
		key  ssh.Signer
		pin  ssh.PublicKey
	}{
		{"wrong operator", User, wrong, srv.HostKey()},
		{"wrong user", "other", key, srv.HostKey()},
		{"wrong fingerprint", User, key, wrong.PublicKey()},
		{"no operator key", User, nil, srv.HostKey()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &ssh.ClientConfig{User: tc.user, HostKeyCallback: ssh.FixedHostKey(tc.pin), Timeout: time.Second}
			if tc.key != nil {
				c.Auth = []ssh.AuthMethod{ssh.PublicKeys(tc.key)}
			}
			if client, err := ssh.Dial("tcp", address, c); err == nil {
				client.Close()
				t.Fatal("unexpected login")
			}
		})
	}
	client, err := ssh.Dial("tcp", address, &ssh.ClientConfig{
		User: User, Auth: []ssh.AuthMethod{ssh.PublicKeys(key)}, HostKeyCallback: ssh.FixedHostKey(srv.HostKey()), Timeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if out, err := session.Output("sshany-probe"); err != nil || string(out) != "environment\n" {
		t.Fatalf("probe: %q, %v", out, err)
	}
	session, err = client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Start("unapproved command"); err == nil {
		t.Fatal("unexpected exec")
	}
	if err := session.Shell(); err == nil {
		t.Fatal("unexpected shell")
	}
	if _, _, err := client.OpenChannel("direct-tcpip", nil); err == nil {
		t.Fatal("unexpected forwarding")
	}
	if ok, _, err := client.SendRequest(AckRequest, true, []byte("old nonce")); err != nil || ok || srv.identity.Acknowledged() {
		t.Fatalf("invalid acknowledgement accepted: %t %v", ok, err)
	}
	if ok, _, err := client.SendRequest(AckRequest, true, []byte(srv.identity.Nonce())); err != nil || !ok || !srv.identity.Acknowledged() {
		t.Fatalf("valid acknowledgement rejected: %t %v", ok, err)
	}
	stop() // Close the open client, rejected session, and listening port.
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown did not finish")
	}
	if srv.identity.Acknowledged() {
		t.Fatal("ended session retained acknowledgement")
	}
	if conn, err := net.DialTimeout("tcp", address, time.Second); err == nil {
		conn.Close()
		t.Fatal("port still listening")
	}
	next, err := Listen(netip.MustParseAddrPort(address), key.PublicKey(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if ssh.FingerprintSHA256(srv.HostKey()) == ssh.FingerprintSHA256(next.HostKey()) {
		t.Fatal("host key reused across starts")
	}
}
