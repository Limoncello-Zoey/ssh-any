package path

import (
	"encoding/binary"
	"net/netip"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
)

func packetInfo(fd uintptr) error {
	return windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, windows.IP_PKTINFO, 1)
}

func packetInfo6(fd uintptr) error {
	return windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IPV6, windows.IPV6_PKTINFO, 1)
}

func multicast6(fd uintptr, group [16]byte, index int, join bool) error {
	opt := windows.IPV6_LEAVE_GROUP
	if join {
		opt = windows.IPV6_JOIN_GROUP
	}
	// x/sys/windows.SetsockoptIPv6Mreq is a stub; pass the native structure.
	req := windows.IPv6Mreq{Multiaddr: group, Interface: uint32(index)}
	return windows.Setsockopt(windows.Handle(fd), windows.IPPROTO_IPV6, int32(opt), (*byte)(unsafe.Pointer(&req)), int32(unsafe.Sizeof(req)))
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
	return receivedInterface(oob, windows.IPPROTO_IP, windows.IP_PKTINFO, 4)
}

func ReceivedInterface6(oob []byte) int {
	return receivedInterface(oob, windows.IPPROTO_IPV6, windows.IPV6_PKTINFO, 16)
}

func receivedInterface(oob []byte, level, typeID uint32, addressSize int) int {
	for len(oob) >= header {
		size := uint64(binary.NativeEndian.Uint32(oob))
		if word == 8 {
			size = binary.NativeEndian.Uint64(oob)
		}
		if size < header || size > uint64(len(oob)) {
			return 0
		}
		if binary.NativeEndian.Uint32(oob[word:]) == level && binary.NativeEndian.Uint32(oob[word+4:]) == typeID && size == uint64(header+addressSize+4) {
			return int(binary.NativeEndian.Uint32(oob[header+addressSize:]))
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
	return packetControl(index, source.AsSlice(), windows.IPPROTO_IP, windows.IP_PKTINFO)
}

func Control6(index int, source netip.Addr) []byte {
	return packetControl(index, source.AsSlice(), windows.IPPROTO_IPV6, windows.IPV6_PKTINFO)
}

func packetControl(index int, address []byte, level, typeID uint32) []byte {
	size := header + len(address) + 4
	// Winsock expects WSA_CMSG_SPACE for the buffer but WSA_CMSG_LEN in the header.
	b := make([]byte, (size+word-1)&^(word-1))
	if word == 8 {
		binary.NativeEndian.PutUint64(b, uint64(size))
	} else {
		binary.NativeEndian.PutUint32(b, uint32(size))
	}
	binary.NativeEndian.PutUint32(b[word:], level)
	binary.NativeEndian.PutUint32(b[word+4:], typeID)
	copy(b[header:], address)
	binary.NativeEndian.PutUint32(b[header+len(address):], uint32(index))
	return b
}
