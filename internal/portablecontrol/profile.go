package portablecontrol

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh/knownhosts"
	"sshany/internal/operator"
)

const Alias = "ssh-any"

func ProfilePath(dir string) string { return filepath.Join(dir, "ssh_config") }

func (c *Connection) WriteProfile(dir, home string) error {
	known := filepath.Join(dir, "known_hosts")
	alias := "run-" + c.Info.RunID + ".ssh-any"
	quotedKnown, err := configPath(known)
	if err != nil {
		return err
	}
	quotedKey, err := configPath(operator.PrivatePath(home))
	if err != nil {
		return err
	}
	line := knownhosts.Line([]string{alias}, c.Key) + "\n"
	if err := atomicWrite(known, []byte(line)); err != nil {
		return err
	}
	conf := fmt.Sprintf(`Host %s
    HostName %s
    Port %d
    User sshany
    HostKeyAlias %s
    UserKnownHostsFile %s
    GlobalKnownHostsFile none
    StrictHostKeyChecking yes
    HostKeyAlgorithms ssh-ed25519
    UpdateHostKeys no
    CheckHostIP no
    IdentityFile %s
    IdentitiesOnly yes
    IdentityAgent none
    BatchMode yes
    ConnectTimeout 5
    ServerAliveInterval 5
    ServerAliveCountMax 2
    ClearAllForwardings yes
    ForwardAgent no
`, Alias, c.Address.Addr(), c.Address.Port(), alias, quotedKnown, quotedKey)
	return atomicWrite(ProfilePath(dir), []byte(conf))
}

func configPath(path string) (string, error) {
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "\r\n\"\x00") || strings.Contains(path, "${") {
		return "", errors.New("controller storage path cannot be represented safely in SSH configuration")
	}
	path = strings.ReplaceAll(filepath.ToSlash(path), "%", "%%")
	return `"` + strings.ReplaceAll(path, `\`, `\\`) + `"`, nil
}

func atomicWrite(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
