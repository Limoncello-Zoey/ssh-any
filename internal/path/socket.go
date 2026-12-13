// Package path provides socket-level interface selection and UDP path metadata.
package path

import (
	"encoding/binary"
	"net"
	"net/netip"
	"syscall"
)

func option(c syscall.RawConn, fn func(uintptr) error) error {
	var inner error
	if err := c.Control(func(fd uintptr) { inner = fn(fd) }); err != nil {
		return err
	}
	return inner
}

func EnablePacketInfo(c *net.UDPConn) error {
	raw, err := c.SyscallConn()
	if err != nil {
		return err
	}
	return option(raw, packetInfo)
}

func EnablePacketInfo6(c *net.UDPConn) error {
	raw, err := c.SyscallConn()
	if err != nil {
		return err
	}
	return option(raw, packetInfo6)
}

func Multicast6(c *net.UDPConn, group netip.Addr, index int, join bool) error {
	raw, err := c.SyscallConn()
	if err != nil {
		return err
	}
	return option(raw, func(fd uintptr) error { return multicast6(fd, group.As16(), index, join) })
}

func Bind(index int) func(string, string, syscall.RawConn) error {
	return func(network, _ string, c syscall.RawConn) error {
		return option(c, func(fd uintptr) error { return bind(fd, index, network == "tcp6" || network == "udp6") })
	}
}

func networkIndex(index int) int {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(index))
	return int(binary.NativeEndian.Uint32(b[:]))
}
