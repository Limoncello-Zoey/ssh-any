package portablelan

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
	"sshany/internal/link"
)

func adapters(_ []link.Interface) (map[string]adapter, error) {
	size := uint32(15000)
	for attempt := 0; attempt < 3; attempt++ {
		buf := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, 0, 0, first, &size)
		if errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			continue
		}
		if errors.Is(err, windows.ERROR_NO_DATA) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		out := make(map[string]adapter)
		for a := first; a != nil; a = a.Next {
			var kind Mode
			switch a.IfType {
			case windows.IF_TYPE_IEEE80211:
				kind = Wireless
			case windows.IF_TYPE_ETHERNET_CSMACD:
				row := windows.MibIfRow2{InterfaceLuid: a.Luid}
				const hardwareInterface = 1
				if windows.GetIfEntry2Ex(windows.MibIfTableNormal, &row) != nil || row.InterfaceAndOperStatusFlags&hardwareInterface == 0 {
					continue
				}
				kind = Wired
			default:
				continue
			}
			out[windows.UTF16PtrToString(a.FriendlyName)] = adapter{kind, int(a.IfIndex), int(a.Ipv6IfIndex)}
		}
		return out, nil
	}
	return nil, windows.ERROR_BUFFER_OVERFLOW
}
