package portablecontrol

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"sshany/internal/portablelan"
	"strings"
	"testing"
	"time"
)

func TestPathSelection(t *testing.T) {
	for _, tc := range []struct {
		name  string
		wired time.Duration
		want  portablelan.Mode
	}{
		{"prefer-wired-even-when-wireless-finishes-first", 45 * time.Millisecond, portablelan.Wired},
		{"slow-wired-does-not-block-wireless", 30 * time.Second, portablelan.Wireless},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			offers := []routeOffer{{route: portablelan.Route{Kind: portablelan.Wired}}, {route: portablelan.Route{Kind: portablelan.Wireless}}}
			c, err := pickRoute(ctx, offers, func(ctx context.Context, o routeOffer) (*Connection, error) {
				if o.route.Kind == portablelan.Wired {
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case <-time.After(tc.wired):
					}
				}
				return &Connection{Route: o.route}, nil
			})
			if err != nil || c.Route.Kind != tc.want {
				t.Fatalf("route selection: %+v, %v", c, err)
			}
		})
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if c, err := pickRoute(ctx, []routeOffer{{route: portablelan.Route{Kind: portablelan.Wired}}}, func(context.Context, routeOffer) (*Connection, error) { return nil, errors.New("wired unreachable") }); c != nil || err == nil {
		t.Fatalf("restricted route failed open: %+v %v", c, err)
	}
	if validOverride(portablelan.Wired, netip.MustParseAddrPort("127.0.0.1:22")) {
		t.Fatal("explicit endpoint bypassed link restriction")
	}
}

func TestScopedAddressProfile(t *testing.T) {
	host, err := configAddress("fe80::2%21", true)
	if err != nil || host != `"fe80::2%%21"` {
		t.Fatalf("host expansion: %q %v", host, err)
	}
	bind, err := configAddress("fe80::1%21", false)
	if err != nil || bind != `"fe80::1%21"` {
		t.Fatalf("bind expansion: %q %v", bind, err)
	}
	if _, err := configAddress("fe80::2%21\nProxyCommand", true); err == nil {
		t.Fatal("accepted config control character")
	}
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("system OpenSSH not installed")
	}
	conf := filepath.Join(t.TempDir(), "ssh_config")
	if err := os.WriteFile(conf, []byte("Host ssh-any\n HostName "+host+"\n BindAddress "+bind+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(ssh, "-G", "-F", conf, Alias).CombinedOutput()
	value := strings.ReplaceAll(string(out), "\r\n", "\n")
	if err != nil || !strings.Contains(value, "hostname fe80::2%21\n") || !strings.Contains(value, "bindaddress fe80::1%21\n") {
		t.Fatalf("OpenSSH scoped options: %q %v", value, err)
	}
}
