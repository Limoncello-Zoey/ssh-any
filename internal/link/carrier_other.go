//go:build !linux

package link

import "net"

func linkState(i net.Interface) string {
	// On Windows FlagUp reflects operational status, not administrative status.
	if i.Flags&net.FlagUp == 0 {
		return "down"
	}
	return "up"
}
