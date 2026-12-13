package link

import (
	"net"
	"os"
	"path/filepath"
	"strings"
)

func linkState(i net.Interface) string {
	if i.Flags&net.FlagUp == 0 {
		return "down"
	}
	if b, err := os.ReadFile(filepath.Join("/sys/class/net", i.Name, "carrier")); err == nil {
		switch strings.TrimSpace(string(b)) {
		case "0":
			return "no_carrier"
		case "1":
			return "up"
		}
	}
	if i.Flags&net.FlagRunning != 0 {
		return "up"
	}
	return "unknown"
}
