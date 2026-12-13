# Compatibility and test status

| Platform | Included | Verified scope |
| --- | --- | --- |
| Windows 11 x64 | Native node, controller, observer | Bidirectional physical hotspot handovers with Raspberry Pi passed. Windows to Raspberry Pi on native wired IPv6 passed explicit manual handover; reverse wired success has not been observed. |
| Linux x64 | Node, controller, observer | Windows to WSL2 mirrored IPv4 localhost passed explicit manual handover, command and verified upload. WSL2 does not substitute for the Windows hotspot route. Bare-metal Linux x64 has not been tested. |
| Linux ARM64 | Node, controller, observer | Raspberry Pi from VFAT passed hotspot discovery, pairing, acknowledgement, command and verified upload. |
| Windows ARM64, macOS, older Windows | Not included | Added only after platform verification. |

An existing system SSH server can carry an explicitly paired handover to a temporary Host bound to device-local loopback. This needs a previously authorized account, an independently confirmed Ed25519 host key and local forwarding already allowed by the service. Verified with the Raspberry Pi's OpenSSH over the Windows hotspot. The launch media can be exFAT or VFAT; the upload destination must support hard links. IPv4 discovery requires broadcast-capable local interfaces. IPv6 automatic discovery is not included. Interface and firewall policies can prevent discovery or inbound SSH without affecting the local launcher.

Physical replug was observed independently on Windows and Raspberry Pi without assigning addresses. The Pi briefly had an IPv6 link-local address and then lost it while the link stayed up; native wired IPv4 handover and unplug/replug during an active session remain unverified. See [acceptance status](resources/acceptance/release-audit.md) for per-scenario results and outstanding tests.
