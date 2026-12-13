package host

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestUnresponsivePeerReleasesAcknowledgedSession(t *testing.T) {
	key := testKey(t)
	srv, err := Listen(netip.MustParseAddrPort("127.0.0.1:0"), key.PublicKey(), []byte("ready\n"))
	if err != nil {
		t.Fatal(err)
	}
	srv.identity.keepaliveInterval = 50 * time.Millisecond
	srv.identity.keepaliveTimeout = 150 * time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	address := srv.Addr().String()
	conf := &ssh.ClientConfig{User: User, Auth: []ssh.AuthMethod{ssh.PublicKeys(key)}, HostKeyCallback: ssh.FixedHostKey(srv.HostKey()), Timeout: time.Second}
	raw, err := net.DialTimeout("tcp", address, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	conn, _, reqs, err := ssh.NewClientConn(raw, address, conf)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if ok, _, err := conn.SendRequest(AckRequest, true, []byte(srv.identity.Nonce())); err != nil || !ok || !srv.identity.Acknowledged() {
		t.Fatalf("ack %t %v", ok, err)
	}
	select {
	case req := <-reqs:
		if req == nil || req.Type != KeepaliveRequest || !req.WantReply {
			t.Fatalf("expected keepalive, got %v", req)
		}
		// Simulate a silent authenticated peer without sending FIN or RST.
	case <-time.After(time.Second):
		t.Fatal("keepalive was not sent")
	}
	select {
	case <-reqs:
	case <-time.After(time.Second):
		t.Fatal("dead peer was not disconnected")
	}
	limit := time.Now().Add(time.Second)
	for srv.identity.Acknowledged() && time.Now().Before(limit) {
		time.Sleep(10 * time.Millisecond)
	}
	if srv.identity.Acknowledged() {
		t.Fatal("dead peer left discovery paused")
	}
	client, err := ssh.Dial("tcp", address, conf)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	out, err := session.Output("sshany-probe")
	if err != nil || string(out) != "ready\n" {
		t.Fatalf("new handover not possible: %q %v", out, err)
	}
}
