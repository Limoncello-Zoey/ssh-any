package host

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"sshany/internal/path"
)

// TestPhysicalProbe is opt-in and only dials an independently pinned test host.
func TestPhysicalProbe(t *testing.T) {
	address := os.Getenv("SSHANY_TEST_ADDRESS")
	if address == "" {
		t.Skip("requires a locally authorized test host")
	}
	pin := os.Getenv("SSHANY_TEST_PIN")
	if pin == "" {
		t.Fatal("missing independently confirmed host fingerprint")
	}
	key, err := os.ReadFile(os.Getenv("SSHANY_TEST_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	if n := os.Getenv("SSHANY_TEST_IFINDEX"); n != "" {
		index, err := strconv.Atoi(n)
		if err != nil || index <= 0 {
			t.Fatal("invalid test interface index")
		}
		dialer.Control = path.Bind(index)
	}
	if ip := os.Getenv("SSHANY_TEST_LOCAL_IP"); ip != "" {
		local := net.ParseIP(ip)
		if local == nil {
			t.Fatal("invalid local IP")
		}
		dialer.LocalAddr = &net.TCPAddr{IP: local}
	}
	raw, err := dialer.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if err := raw.SetDeadline(time.Now().Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	c, ch, reqs, err := ssh.NewClientConn(raw, address, &ssh.ClientConfig{
		User: User,
		Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if ssh.FingerprintSHA256(key) != pin {
				return fmt.Errorf("host fingerprint did not match")
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	client := ssh.NewClient(c, ch, reqs)
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	probe, err := session.Output("sshany-probe")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("route %s -> %s; probe: %s", raw.LocalAddr(), raw.RemoteAddr(), probe)
	if nonce := os.Getenv("SSHANY_TEST_ACK"); nonce != "" {
		if ok, _, err := client.SendRequest(AckRequest, true, []byte("invalid-nonce")); err != nil || ok {
			t.Fatalf("unexpected wrong-nonce result: %t %v", ok, err)
		}
		if ok, _, err := client.SendRequest(AckRequest, true, []byte(nonce)); err != nil || !ok {
			t.Fatalf("acknowledgement failed: %t %v", ok, err)
		}
		if err := raw.SetDeadline(time.Now().Add(12 * time.Second)); err != nil {
			t.Fatal(err)
		}
		time.Sleep(7 * time.Second)
		next, err := client.NewSession()
		if err != nil {
			t.Fatal(err)
		}
		defer next.Close()
		if out, err := next.Output("sshany-probe"); err != nil || string(out) != string(probe) {
			t.Fatalf("post-ack probe failed: %s %v", out, err)
		}
		t.Log("acknowledgement accepted and original SSH connection remained usable")
	}
}
