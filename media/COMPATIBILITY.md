# Compatibility and test status

| Platform | Included | Verified scope |
| --- | --- | --- |
| Windows 11 x64 | Native node, controller, observer | Bidirectional physical hotspot handovers with Raspberry Pi passed. Both physical wired directions passed explicit manual IPv6 link-local handover. |
| Linux x64 | Node, controller, observer | Windows to WSL2 mirrored IPv4 localhost passed explicit manual handover, command and verified upload. WSL2 does not substitute for the Windows hotspot route. Bare-metal Linux x64 has not been tested. |
| Linux ARM64 | Node, controller, observer | Raspberry Pi from VFAT passed hotspot discovery, pairing, acknowledgement, command and verified upload. |
| Windows ARM64, macOS, older Windows | Not included | Added only after platform verification. |

An existing system SSH server can carry an explicitly paired handover to a temporary Host bound to device-local loopback. This needs a previously authorized account, an independently confirmed Ed25519 host key and local forwarding already allowed by the service. Verified with the Raspberry Pi's OpenSSH over the Windows hotspot. The launch media can be exFAT or VFAT; the upload destination must support hard links. IPv4 discovery requires broadcast-capable local interfaces. IPv6 automatic discovery is not included. Interface and firewall policies can prevent discovery or inbound SSH without affecting the local launcher.

Physical replug was observed independently on Windows and Raspberry Pi without assigning addresses. Unplugging invalidated an active wired IPv6 session; after the link-local path returned, a new manual session completed handover. Native wired IPv4 handover was not observed. See [acceptance status](resources/acceptance/release-audit.md) for per-scenario results and outstanding tests.

Phase 1 was verified on the existing Windows hotspot. Phone hotspot compatibility is deferred to the next phase and is not claimed here.
