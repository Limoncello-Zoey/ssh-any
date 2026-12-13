package portablelan

import (
	"os"
	"path/filepath"
	"strings"

	"sshany/internal/link"
)

func adapters(links []link.Interface) (map[string]adapter, error) {
	out := make(map[string]adapter, len(links))
	for _, i := range links {
		dir := filepath.Join("/sys/class/net", i.Name)
		uevent, _ := os.ReadFile(filepath.Join(dir, "uevent"))
		kind := Wired
		if strings.Contains("\n"+string(uevent)+"\n", "\nDEVTYPE=wlan\n") || exists(filepath.Join(dir, "phy80211")) || exists(filepath.Join(dir, "wireless")) {
			kind = Wireless
		} else if t, err := os.ReadFile(filepath.Join(dir, "type")); err != nil || strings.TrimSpace(string(t)) != "1" || !exists(filepath.Join(dir, "device")) {
			continue
		}
		out[i.Name] = adapter{kind, i.Index, i.Index}
	}
	return out, nil
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }
