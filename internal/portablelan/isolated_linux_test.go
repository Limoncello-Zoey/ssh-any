package portablelan

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"sshany/internal/host"
)

const labPort = 48732

func labPaths(name string, v6 bool) func(Mode) ([]localPath, error) {
	return func(m Mode) ([]localPath, error) {
		if m == Wireless {
			return nil, nil
		}
		i, err := net.InterfaceByName(name)
		if err != nil || i.Flags&net.FlagUp == 0 {
			return nil, nil
		}
		a, err := i.Addrs()
		if err != nil {
			return nil, err
		}
		var out []localPath
		for _, s := range a {
			if p, err := netip.ParsePrefix(s.String()); err == nil && p.Addr().Is6() == v6 && (!v6 || p.Addr().IsLinkLocalUnicast()) {
				out = append(out, localPath{name, Wired, i.Index, p})
			}
		}
		return out, nil
	}
}

func TestIsolatedLANHost(t *testing.T) {
	if os.Getenv("SSHANY_ISOLATED_ROLE") != "host" {
		t.Skip("isolated namespace helper")
	}
	s := bufio.NewScanner(os.Stdin)
	fmt.Println("namespace-ready")
	if !s.Scan() {
		t.Fatal("missing authorized public key")
	}
	key, err := host.ParseOperatorKey([]byte(s.Text()))
	if err != nil {
		t.Fatal(err)
	}
	id, err := host.NewPortableIdentity(key, "isolated", "linux")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go func() {
		for s.Scan() {
		}
		stop()
	}()
	fmt.Println("approved-ready")
	if err := serve(ctx, id, "isolated", Wired, os.Stdout, hostOptions{labPort, labPaths("lanhost", os.Getenv("SSHANY_ISOLATED_IPV6") == "1")}); err != nil {
		t.Fatal(err)
	}
}

func TestIsolatedDualStackLAN(t *testing.T) {
	if os.Getenv("SSHANY_ISOLATED_LAN") != "1" {
		t.Skip("run via scripts/test-portable-lan.sh")
	}
	for _, tc := range []struct {
		name, local, first, next string
		v6                       bool
	}{
		{"IPv4", "192.0.2.1/24", "192.0.2.2/24", "192.0.2.3/24", false},
		{"IPv6", "fe80::101/64", "fe80::102/64", "fe80::103/64", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("unshare", "-n", "--", os.Args[0], "-test.run=^TestIsolatedLANHost$", "-test.timeout=25s")
			cmd.Env = append(os.Environ(), "SSHANY_ISOLATED_ROLE=host", "SSHANY_ISOLATED_IPV6="+map[bool]string{false: "0", true: "1"}[tc.v6])
			cmd.Stderr = os.Stderr
			reader, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			writer, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = writer.Close(); _ = cmd.Wait() })
			out := bufio.NewReader(reader)
			waitLine := func(want string) {
				t.Helper()
				if got, err := out.ReadString('\n'); err != nil || got != want+"\n" {
					t.Fatalf("helper ready: %q, %v", got, err)
				}
			}
			waitLine("namespace-ready")
			run := func(args ...string) {
				t.Helper()
				if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
					t.Fatalf("%v: %v %s", args, err, out)
				}
			}
			pid := strconv.Itoa(cmd.Process.Pid)
			run("ip", "link", "add", "lanctrl", "type", "veth", "peer", "name", "lanhost", "netns", pid)
			t.Cleanup(func() { run("ip", "link", "del", "lanctrl") })
			hostCmd := func(args ...string) { t.Helper(); run(append([]string{"nsenter", "-t", pid, "-n", "ip"}, args...)...) }
			_, priv, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			signer, err := ssh.NewSignerFromKey(priv)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := writer.Write(ssh.MarshalAuthorizedKey(signer.PublicKey())); err != nil {
				t.Fatal(err)
			}
			waitLine("approved-ready")
			go io.Copy(io.Discard, out)
			scan := func(mode Mode, active, passive bool, duration time.Duration) Result {
				ctx, cancel := context.WithTimeout(t.Context(), duration)
				defer cancel()
				return discover(ctx, mode, scanOptions{labPort, labPaths("lanctrl", tc.v6), active, passive})
			}
			if got := scan(Wired, true, true, 300*time.Millisecond); got.State != "waiting_for_network" {
				t.Fatalf("address unavailable: %+v", got)
			}
			add := func(hostSide bool, addr string) {
				t.Helper()
				name := "lanctrl"
				if hostSide {
					name = "lanhost"
				}
				args := []string{"addr", "add", addr, "dev", name}
				if tc.v6 {
					args = append(args, "nodad")
				}
				if hostSide {
					hostCmd(args...)
				} else {
					run(append([]string{"ip"}, args...)...)
				}
			}
			add(false, tc.local)
			add(true, tc.first)
			run("ip", "link", "set", "lanctrl", "up")
			hostCmd("link", "set", "lanhost", "up")
			check := func(result Result, want string) Candidate {
				t.Helper()
				if len(result.Candidates) != 1 || len(result.Candidates[0].Routes) == 0 {
					t.Fatalf("discovery via %s: %+v", tc.name, result)
				}
				c := result.Candidates[0]
				p := netip.MustParsePrefix(want).Addr()
				for _, route := range c.Routes {
					if route.Remote.Addr().WithZone("") != p {
						continue
					}
					d := route.Dialer()
					ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
					defer cancel()
					raw, err := d.DialContext(ctx, "tcp", route.Remote.String())
					if err != nil {
						t.Fatal(err)
					}
					defer raw.Close()
					_ = raw.SetDeadline(time.Now().Add(2 * time.Second))
					conn, chs, requests, err := ssh.NewClientConn(raw, route.Remote.String(), &ssh.ClientConfig{User: host.PortableUser, Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)}, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
						if ssh.FingerprintSHA256(key) != c.Fingerprint {
							return fmt.Errorf("wrong advertised identity")
						}
						return nil
					}})
					if err != nil {
						t.Fatal(err)
					}
					client := ssh.NewClient(conn, chs, requests)
					defer client.Close()
					ok, data, err := client.SendRequest(host.InfoRequest, true, nil)
					var info host.PortableInfo
					if err != nil || !ok || ssh.Unmarshal(data, &info) != nil || info.RunID != c.RunID {
						t.Fatalf("unverified run: %+v %v", info, err)
					}
					return c
				}
				t.Fatalf("address %s missing from %+v", want, c.Routes)
				return Candidate{}
			}
			first := check(scan(Wired, true, false, 1800*time.Millisecond), tc.first)
			check(scan(Wired, false, true, 1800*time.Millisecond), tc.first)
			if got := scan(Wireless, true, true, 200*time.Millisecond); len(got.Candidates) != 0 {
				t.Fatalf("wireless mode leaked wired candidates: %+v", got)
			}
			hostCmd("addr", "del", tc.first, "dev", "lanhost")
			add(true, tc.next)
			next := check(scan(Wired, true, true, 1800*time.Millisecond), tc.next)
			if next.RunID != first.RunID || next.Fingerprint != first.Fingerprint {
				t.Fatal("readdressed path changed host identity")
			}
			for _, r := range next.Routes {
				if r.Remote.Addr().WithZone("") == netip.MustParsePrefix(tc.first).Addr() {
					t.Fatal("removed address remained discoverable")
				}
			}
		})
	}
}
