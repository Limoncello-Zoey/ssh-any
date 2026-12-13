# Compatibility and test status

| Platform | Included | Verified scope |
| --- | --- | --- |
| Windows 11 x64 | Native node, controller, observer | Native Windows controller completed the hotspot handover to Raspberry Pi; node loopback, output/timeout and storage tests passed. Reverse LAN needs a separate result. |
| Linux x64 | Node, controller, observer | Windows to WSL2 mirrored IPv4 localhost passed explicit manual handover, command and verified upload. WSL2 does not substitute for the Windows hotspot route. Bare-metal Linux x64 has not been tested. |
| Linux ARM64 | Node, controller, observer | Raspberry Pi from VFAT passed hotspot discovery, pairing, acknowledgement, command and verified upload. |
| Windows ARM64, macOS, older Windows | Not included | Added only after platform verification. |

An existing system SSH server may continue to run; reusing it as a handover host has not been integrated. The launch media can be exFAT or VFAT; the upload destination must support hard links. IPv4 discovery requires broadcast-capable local interfaces. IPv6 automatic discovery is not included. Interface and firewall policies can prevent discovery or inbound SSH without affecting the local launcher.
