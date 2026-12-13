# Phase 2 acceptance

Phase 1 acceptance in [network-tests.md](network-tests.md) is prior evidence only;
its results are not phase 2 passes. Do not preconfigure interfaces to pass tests.

| Stage | Scenario | Evidence / status |
| --- | --- | --- |
| M1 | Initialize, repeat without overwrite, reject conflicting media key | `internal/operator` tests pass on Linux x64 and native Windows x64 |
| M1 | Denial before listen, wrong key, legacy user, same-run reconnect, revocation, restart rejects previous pin | `cmd/sshany-portable` loopback tests pass on Linux x64 and native Windows x64 |
| M1 | Build personal USB layout, no bundled key | Built all three platforms, verified SHA-256 manifest. On Linux, temporary initialization exported only the matching public key to the USB tree; OpenSSH confirmed both fingerprints and private permissions were `0600`. |
| M1 | Unwritable target home | Linux built binary ran from a temporary USB tree with read-only `/sys` as `HOME`, approved, listened and stopped. This does not substitute for Windows and Raspberry Pi tests. |
| M2a | OpenSSH executes an unregistered command with pinned host identity and returns the exact nonzero exit status | `TestPortableOpenSSHExec` passes with each platform's system OpenSSH, Linux x64 and native Windows x64 loopback |
| M2a | Standard SSH non-PTY input, separate output streams, exit code, reuse, interrupt and revocation with a running subprocess | `TestPortableAcceptsUnregisteredCommands` and `TestPortableInterruptedAndRevokedCommands` pass on Linux x64 and native Windows x64 loopback |
| M2b | Linux native terminal, resize, Ctrl+C, exit, channel reuse | `TestPortableTerminalShell`, `TestPortableTerminalResizeAndInterrupt` and system OpenSSH `-tt` pass in Linux x64 loopback. Raspberry Pi and physical link checks pending. |
| M2c | Windows ConPTY, resize, Ctrl+C, exit, reuse, revocation | `TestPortableWindowsTerminal` and Windows system OpenSSH `-tt` pass in native Windows 11 x64 loopback. Physical link checks pending. |
| M3a | Pinned controller handshake, two probes on one connection, reject wrong fingerprint, run and OS account, generated OpenSSH profile | `TestPinnedSessionAndOpenSSHProfile` passes in Linux x64 and native Windows x64 loopback, including system OpenSSH with the generated profile. |
| M3b | Separate controller process invocations, input/stderr/status, detect lost connection, readdress same identity, reject new identity, disconnect removes profile | Built controller exercised by `TestControllerAcrossProcesses` on Linux x64 and native Windows x64 loopback. Explicit endpoint only; M4 discovery and real Agent acceptance pending. |
| M4a | Discover over IPv4 broadcast and scoped IPv6 multicast, active and passive independently; start before address, change address, restrict link mode | `scripts/test-portable-lan.sh` passes separate Linux veth namespace runs. SSH was bound to the packet's local interface and verified the unchanged run identity after readdressing. Test-supplied classification models wired Ethernet; real Windows and Raspberry Pi links are not covered. |
| M4b | Controller auto selection, scoped OpenSSH profile, keepalive and same-run rediscovery | `TestPathSelection` and `TestScopedAddressProfile` pass in Linux x64 and native Windows x64. `TestControllerAcrossProcesses` covers explicit-address recovery. |
| M5a | Controller auto-connect, interrupted command result, link down, auto-recovery at a new address, no replay, recovered OpenSSH profile | `scripts/test-portable-lan.sh` passes independent IPv4 and scoped IPv6 namespace runs. Only the veth adapter classification is substituted in the controller build. Real CLI processes, UDP, TCP, SSH, link loss, and command execution are exercised. The command wrote one marker before link loss; the controller reported unknown result and did not replay it. |
| M5a | Winsock native IPv4/IPv6 packet interface metadata | `TestNativeUDPPacketInterface` passes on Linux x64 and native Windows x64 loopback. It caught a Windows IPv6 control buffer alignment failure; not a physical multicast result. |
| M5b | Reproduce candidate from a clean checkout; run the same flash drive on Windows and Linux with an unwritable home; retain phase 1 rollback | [Media candidate audit](phase2-media.md): built offline twice, verified from exFAT independently, passed unaided loopback launch and pinned SSH on WSL Linux x64 and native Windows x64. This is one device; cross-device and ARM64 execution are pending. |
| M5c | Protect an active controller from competing processes; recover after a forced controller exit | `TestControllerAcrossProcesses` passed with built Linux and Windows controllers. A second controller did not displace the first; after the test killed the active broker, `status` removed its stale profile and a fresh pinned connection succeeded. IPv4/IPv6 namespace recovery regression also passed. |
| M5 | Same physical media across multiple devices, no persistent identity | Real host checks pending |
| M2/M3 | Standard OpenSSH terminal and commands in both physical roles, then Agent access and reconnect | Pending |
| M4/M5 | Independent Ethernet and Wi-Fi, including Ethernet before insertion and same-run address changes | Pending |
| M5 | Phone hotspot, tested last; retain working phase 1 media | Pending |
