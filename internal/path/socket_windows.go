package path

import (
	"encoding/binary"
	"net/netip"
	"strconv"

	"golang.org/x/sys/windows"
)

func packetInfo(fd uintptr) error {
	return windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, windows.IP_PKTINFO, 1)
}

func bind(fd uintptr, index int, v6 bool) error {
	const unicastIf = 31
	if v6 {
		return windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IPV6, unicastIf, index)
	}
	return windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, unicastIf, networkIndex(index))
}

// WSACMSGHDR contains a SIZE_T length, two int32s and aligned payload.
const word = strconv.IntSize / 8
const header = word + 8

func ReceivedInterface(oob []byte) int {
	for len(oob) >= header {
		size := uint64(binary.NativeEndian.Uint32(oob))
		if word == 8 {
			size = binary.NativeEndian.Uint64(oob)
		}
		if size < header || size > uint64(len(oob)) {
			return 0
		}
		if binary.NativeEndian.Uint32(oob[word:]) == windows.IPPROTO_IP && binary.NativeEndian.Uint32(oob[word+4:]) == windows.IP_PKTINFO && size == header+8 {
			return int(binary.NativeEndian.Uint32(oob[header+4:]))
		}
		advance := (int(size) + word - 1) &^ (word - 1)
		if advance > len(oob) {
			return 0
		}
		oob = oob[advance:]
	}
	return 0
}

func BroadcastControl(index int, source netip.Addr) []byte {
	b := make([]byte, header+8)
	if word == 8 {
		binary.NativeEndian.PutUint64(b, uint64(len(b)))
	} else {
		binary.NativeEndian.PutUint32(b, uint32(len(b)))
	}
	binary.NativeEndian.PutUint32(b[word:], windows.IPPROTO_IP)
	binary.NativeEndian.PutUint32(b[word+4:], windows.IP_PKTINFO)
	a := source.As4()
	copy(b[header:], a[:])
	binary.NativeEndian.PutUint32(b[header+4:], uint32(index))
	return b
}
