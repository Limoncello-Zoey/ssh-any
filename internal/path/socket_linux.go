package path

import (
	"encoding/binary"
	"net/netip"

	"golang.org/x/sys/unix"
)

func packetInfo(fd uintptr) error {
	return unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_PKTINFO, 1)
}

func bind(fd uintptr, index int, v6 bool) error {
	if v6 {
		return unix.SetsockoptInt(int(fd), unix.IPPROTO_IPV6, unix.IPV6_UNICAST_IF, networkIndex(index))
	}
	return unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_UNICAST_IF, networkIndex(index))
}

func ReceivedInterface(oob []byte) int {
	msgs, _ := unix.ParseSocketControlMessage(oob)
	for _, m := range msgs {
		if m.Header.Level == unix.IPPROTO_IP && m.Header.Type == unix.IP_PKTINFO && len(m.Data) == 12 {
			return int(binary.NativeEndian.Uint32(m.Data[:4]))
		}
	}
	return 0
}

func BroadcastControl(index int, source netip.Addr) []byte {
	return unix.PktInfo4(&unix.Inet4Pktinfo{Ifindex: int32(index), Spec_dst: source.As4()})
}
