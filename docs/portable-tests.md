# Phase 2 acceptance

Phase 1 acceptance in [network-tests.md](network-tests.md) is prior evidence only;
its results are not phase 2 passes. Do not preconfigure interfaces to pass tests.

| Stage | Scenario | Evidence / status |
| --- | --- | --- |
| M1 | Initialize, repeat without overwrite, reject conflicting media key | `internal/operator` tests pass on Linux x64 and native Windows x64 |
| M1 | Denial before listen, wrong key, legacy user, same-run reconnect, revocation, restart rejects previous pin | `cmd/sshany-portable` loopback tests pass on Linux x64, native Windows x64 and native Pi ARM64. |
| M1 | Build personal USB layout, no bundled key | Built all three platforms, verified SHA-256 manifest. On Linux, temporary initialization exported only the matching public key to the USB tree; OpenSSH confirmed both fingerprints and private permissions were `0600`. |
| M1 | Unwritable target home | Native Windows x64 and WSL Linux x64 passed the media smoke test with an unwritable home. Pi ARM64 passed the same test against its `7873443` VFAT copy: fingerprint-pinned loopback SSH, authenticated account, key cleanup and unchanged checksums. See [the media audit](phase2-media.md). |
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
| M5b | Reproduce candidate from a clean checkout; run the same flash drive on Windows and Linux with an unwritable home; retain phase 1 rollback | [Media candidate audit](phase2-media.md): built offline twice, verified from exFAT independently, passed loopback launch and pinned SSH on WSL Linux x64 and native Windows x64. Pi ARM64 passed on a different drive. The same-drive, cross-device test remains pending. |
| M5c | Protect an active controller from competing processes; recover after a forced controller exit | `TestControllerAcrossProcesses` passed with built Linux and Windows controllers, including the Pi ARM64 `7873443` controller executed from VFAT. A second controller did not displace the first; after the test killed the active broker, `status` removed its stale profile and a fresh pinned connection succeeded. IPv4/IPv6 namespace recovery regression also passed. The ARM64 controller test uses explicit loopback endpoints. |
| M5d | Native Windows broadcast and multicast on real selected interfaces | `TestNativeLinkDiscoveryDatagram` passed on Windows interface 21 (Ethernet) and 14 (Wi-Fi Direct hotspot), IPv4 and IPv6 independently. A first run caught an IPv6 membership failure before sending; the native Winsock call fixed it. The receiver confirmed a local copy on the selected interface, not reception by another device. No networking configuration was changed. |
| M5e | Windows controller to Raspberry Pi host on the existing Windows hotspot | Candidate `1924181`; Pi ARM64 host ran on VFAT. Windows native controller discovered IPv4 and scoped IPv6 via hotspot interface 14. Two runs established pinned sessions (one IPv4 and one IPv6); on IPv6, separate invocations returned `zoey` and `aarch64` using one controller session and native OpenSSH opened `/dev/pts/0`. Explicit refusal returned without starting the service. The approved host and controller stopped, and the test public key was removed. |
| M5f | Raspberry Pi controller to Windows host on the existing Windows hotspot | Initial attempts discovered both addresses but timed out before SSH; cause unconfirmed. Retest on the same candidate, without network changes: Windows verified listeners on its hotspot addresses; native Pi reached the same IPv4 and scoped IPv6 SSH listeners via `wlan0`. The pinned IPv4 controller session handled two separate commands. Pi's OpenSSH opened an interactive Windows `cmd.exe` and read the expanded `%COMSPEC%`; commands were sent after the terminal initialized. Refusal, explicit disconnect, host shutdown, public-key cleanup and checksums passed. A separate immediate-EOF PTY probe did not render its input; see Windows terminal regression. |
| M5h | Windows PTY drains already sent input after SSH half-close | Native `TestPortableWindowsTerminalDrainsInputAfterSSHEOF` reproduced the field symptom: ConPTY shut down before executing queued input. The fix leaves the terminal input pipe open until the shell exits or the channel is closed. Three native repetitions then returned the expected output and exit code; resize, Ctrl+C, revocation, and ordinary OpenSSH regressions also passed. |
| M5g | Wired native preflight and no fallback, separate from hotspot tests | With carrier present but no native address on Pi `eth0`, the approved portable host remained in its wired-only wait state. Windows found no announcement for this run on either wired or wireless and the wired-only connection attempt timed out. No address, route or firewall change was made. No wired SSH or unplug/replug result is claimed. |
| M5i | Candidate `7873443`: Windows to Raspberry Pi on native Ethernet | When Pi `eth0` had naturally acquired a link-local IPv6 address, Windows discovered it on Ethernet index 21 and connected with the displayed fingerprint. One controller session ran separate account and architecture commands; native Windows OpenSSH opened `/dev/pts/0`. Disconnect, host shutdown and removal of the temporary key passed. The cable stayed connected throughout. |
| M5k | Candidate `7873443`: start before physical cable insertion | On December 14, 2026 (China Standard Time), Pi started and waited with no carrier and the Windows native controller initially reported `waiting_for_network`. After the operator inserted the cable, Pi logged carrier at 21:43:41 and a usable link-local IPv6 address at 21:43:42. At 21:43:47 Windows was connected through its native Ethernet interface 22 using automatic discovery and the pinned host identity, and `id -un` returned the expected account. The test window ended without an observed carrier drop or disconnected SSH state, so this is not a reconnection pass. Temporary keys and host were removed; both manifests passed. |
| M5k recovery preflight | Start a separate recovery run with the cable still connected | Windows showed Ethernet up at 1 Gbps and Pi had carrier. Pi no longer had a usable address when the host started; Windows reported no wired candidates in three attempts. The Pi journal shows Ethernet activation failing at 21:44:26, about 45 seconds after M5k insertion, followed by retries and loss of addressing despite carrier. No network settings were changed. This run never established an initial SSH session, so recovery could not be exercised. The host and temporary key were removed; both manifests and the Tailscale management path were verified. |
| M5l | Candidate `7873443`: physical cable unplug/replug during an approved run | On December 14, 2026 (China Standard Time), after the initial wired connection and a successful `id -un`, the Pi logged carrier loss at 21:52:27 and the controller reported `Connected:false`. The operator reinserted the cable after both checks; carrier returned at 21:52:54. The original Windows controller automatically recovered via wired IPv6 with the same run ID and fingerprint, without another approval, `connect`, or `rediscover`. Both IP addresses stayed the same; the host listener port changed. The recovered session returned `aarch64`, and native OpenSSH opened `/dev/pts/0`. Temporary host, controller profile, and keys were removed; both media manifests and the separate Tailscale management path were verified. |
| M5j | Candidate `7873443`: Raspberry Pi to Windows on native Ethernet | Local banner probes reached both Windows Ethernet listeners. The Pi controller reported `waiting_for_network` and timed out without a candidate; `eth0` was subsequently confirmed to have carrier but no address. No Pi-to-Windows connection or immediate-EOF check on this path. Both media copies verified after cleanup. |
| M5j retry | Reverse Ethernet after Pi IPv6 link-local addressing returned | The Pi discovered the Windows wired IPv6 listener via `eth0`; Windows could read its own SSH banner on that listener. The Pi's direct TCP probe and pinned controller attempt timed out before SSH. The Pi still had the IPv6 address after cleanup. No settings were changed, both manifests verified, and the cause of the TCP timeout remains undetermined. |
| M5m | Candidate `7873443`: reverse Ethernet and Windows terminal with immediate input EOF | Without changing network settings, the Pi discovered the Windows wired IPv6 listener on `eth0`, read its SSH banner, and established a fingerprint-pinned controller session. The same session ran separate account and architecture commands. Pi OpenSSH `-tt` sent both `cmd.exe` commands without delays, closed input, received the expanded `%COMSPEC%` marker and exited successfully. The Windows host and Pi controller were stopped, the disposable key was removed, and both media manifests plus the separate Tailscale management path were verified. This pass does not establish the cause of previous TCP timeouts or retest the reverse hotspot. |
| M5h field retry | Candidate `7873443`: Raspberry Pi to Windows on existing hotspot, then immediate-EOF probe | Windows accepted local SSH banner probes on both hotspot listeners and Pi discovered both endpoints. Pi TCP probes timed out on both, so the SSH terminal was not reached. No cause established or network settings changed. Cleanup and both media manifests verified. |
| M5n | Same physical media across multiple devices, no persistent identity | Drive B (`E2C5-082C`) previously hosted the Windows `1924181` session and verified the `7873443` package. After moving B to the Pi, the `7873443` ARM64 host on B passed refusal, pinned discovery and SSH on native Ethernet IPv6, same-session commands, native Windows OpenSSH PTY, exit revocation and key removal. Both manifests verified after cleanup. See [same-drive results](phase2-media.md#same-drive-field-check). |
| M5o | Candidate `7873443`: fresh Windows hotspot, both physical directions | Windows native controller discovered the B-drive Pi host over Wi-Fi and completed pinned SSH, separate commands, native OpenSSH PTY and revocation. The Pi native controller then discovered the Windows host over hotspot IPv4 and scoped IPv6 on `wlan0`; both reached the SSH banner. The pinned IPv4 session ran two commands and the Windows PTY drained immediately closed input. Refusal, disconnect, temporary process and key removal, and B's two manifests passed. See [field notes](#windows-hotspot-retest). |
| M5p / W03 | Real Wi-Fi disconnect, new DHCP address, and recovery under the same approval | The Windows native controller lost its pinned session to the Pi host on B, then recovered automatically after the Pi acquired a different IPv4 address on the same hotspot. The run ID and host fingerprint stayed the same. A fresh scan excluded the prior endpoint; a read-only command on the recovered session passed. See [field notes](#same-approval-after-a-real-wi-fi-address-change). |
| M2/M3 | Standard OpenSSH terminal and commands in both physical roles, then Agent access and reconnect | Native OpenSSH and controller commands passed in both physical roles on Ethernet (`7873443`, M5i/M5l/M5m). These scripted checks do not establish the separate natural-language Agent workflow, which remains pending. |
| M4/M5 | Independent Ethernet and Wi-Fi, including Ethernet before insertion and same-run address changes | Independent Ethernet and Windows hotspot sessions passed in both directions. Reverse hotspot SSH previously timed out on `7873443`; M5o passed on that candidate after recreating the hotspot. Physical start-before-insertion passed in M5k; same-run unplug/replug and recovery with a new listener port passed in M5l. IP readdressing passed in isolated M5a and on real Wi-Fi in M5p; there was no IP change in M5l. |
| M5q / W05 | Phone hotspot, last network scenario | Both devices obtained native Wi-Fi addresses on the phone hotspot. Windows discovered the Pi over IPv4 and IPv6 and pinned SSH over IPv4; the Pi discovered Windows over both families and pinned SSH over IPv6 after both initial direct TCP probes timed out. Both directions passed commands, native PTY and revocation. See [field results](#phone-hotspot-field-results). |

## Agent field procedure: run once in each physical role

Use a real Agent session with the package's root `SKILL.md`, a disposable
operator identity, and the controller native to the controlling machine.
Repeat with Windows and the Pi as controller in turn. Verify the management
connection separately; it is not the path under test.

1. Start from an empty controller `status`. Approve the portable host locally.
   Ask the Agent only to connect, supplying the host's displayed fingerprint
   when asked. Verify the Agent reports the authenticated account, platform,
   and tested link. Its tool trace should show `status` and a pinned `connect`,
   but no task command or file transfer.
2. In a separate turn, ask for a previously unspecified, read-only operation
   appropriate to the remote platform. Check its result and exit status, verify
   that `RunID` and `Fingerprint` match step 1, and confirm the trace shows no
   new pairing. Do not use the result of a scripted controller run as Agent
   evidence.
3. With both processes running, interrupt and restore the tested link. Observe
   `Connected:false` with the original `RunID` before restoration. Ask the Agent
   to check or restore access. Verify that it uses `status` and, if needed,
   `rediscover`, does not issue a fresh `connect`, and resumes the same run.
   Check that no command with an unknown result is replayed.
4. Close the host to revoke authorization, tell the Agent it was closed, and
   verify it stops trying to reconnect and clears the profile with `disconnect`.
   Restart the host only for a fresh-approval test; compare identities without
   logging keys. The old approval must not attach to the new run.

Record the controller platform, host platform, actual link, and outcome of
each turn.

**Forward Agent field observation, December 16 (China Standard Time).** The
Windows native controller connected to the Pi ARM64 host on B over Ethernet
IPv6 in a connect-only turn. At the user's request, the Agent approved that
run via the separate Tailscale management SSH connection and read the host
fingerprint from the process's output. No portable task command or transfer
was issued. In the next turn the original RunID was retained but disconnected:
Pi Ethernet still had carrier and had lost its address. While the unchanged
NetworkManager profile was reactivated, `rediscover` reported another session
operation in progress. A subsequent `status` showed the original run and
fingerprint connected again, with the same IPv6 address and a new port. No
fresh `connect` or command replay was issued. This shows same-run recovery,
not real IP readdressing. There was no command in flight during this outage;
in-flight command replay was not exercised in this field observation.
A later Agent turn reused the same RunID and fingerprint for an Agent-selected
read-only free-space check on B. The command finished successfully; this
was a cross-turn practice check, not a separately user-specified command.
After host shutdown the controller reported the original run disconnected;
`disconnect` cleared the profile. Restart displayed a different fingerprint,
and declining the new approval started no listener. The temporary identities
and test files were removed and the candidate manifest passed again.

**Reverse Agent field observation, December 16 at 04:50 CST.** The Windows
host performed refusal and then explicit delegated approval. The native Pi
ARM64 controller started with an empty test profile, discovered the host
on `eth0` over Ethernet IPv6, and pinned the fingerprint from the Windows
host output. The controller reported a Windows account and retained the
same connected RunID and fingerprint on the immediate status check. No
portable task ran during this connect-only step. In a later Agent turn, Pi
Ethernet lost its address and `status` showed the original run disconnected.
Reactivating the existing NetworkManager profile restored the link, and
`status` showed the original RunID and fingerprint connected on `eth0`.
The Agent then reused the session for the read-only `ver` check (selected
by the Agent, not separately requested by the user). After Windows host
exit, the original run was disconnected, and `disconnect` cleared the
profile. The next launch displayed a different fingerprint; the host did
not listen after approval was declined. Temporary keys were removed and B
passed its candidate checksum again. No command was in flight during the
observed outage; the no-replay regression remains covered by M5a.

## Windows hotspot retest

On December 16, 2026, the Pi first associated to the Windows hotspot but did
not obtain a DHCP lease; the Windows hotspot adapter then only had an IPv4
link-local address. A local fallback restored the original Pi Wi-Fi. After
restarting the Windows hotspot, its adapter had `192.168.137.1/24` and the
Pi obtained `192.168.137.29/24` normally. No static address or firewall rule
was added. This explains why the first association was insufficient to start
this test; the cause of the earlier reverse TCP timeouts remains unconfirmed.

In the forward test, the native Windows controller connected to the Pi host
running directly from B (`E2C5-082C`). In the reverse test, the native Pi
controller came from B and the Windows host ran from a checked temporary copy
of the same `7873443` candidate. The Pi saw both hotspot paths and read an SSH
banner over each; only IPv4 carried the subsequent pinned SSH session. Two
separate calls ran `whoami` and read the Windows processor architecture. Pi
OpenSSH sent the terminal input with no delay, closed input immediately, read
the expanded `%COMSPEC%`, and exited successfully. Disconnect removed the
profile; the old invocation was rejected. The temporary Windows process and
operator identity were removed. B's phase 1 (30 entries) and phase 2 (18
entries) manifests passed. At 05:07 CST the local fallback restored the Pi
to `NKU_WLAN`; management SSH still used Tailscale. The Windows hotspot
was turned off, its public route still used `WLAN`, and a native HTTPS
probe returned 200. This retest establishes hotspot connectivity at the addresses obtained in
this run; it did not exercise a mid-session IP address change.

## Same approval after a real Wi-Fi address change

On December 16, 2026 (China Standard Time), the unprivileged Pi host ran
`7873443` directly from B and kept running locally through a Wi-Fi outage.
The native Windows controller discovered it without a supplied address and
pinned the host's fingerprint. To obtain a different DHCP lease on the same
Windows hotspot, the Pi deliberately disconnected `wlan0` for 12 seconds, then
rejoined using a temporary copy of its hotspot profile with a randomized MAC
and MAC-based DHCP client identity. This forced a new DHCP client identity,
without assigning an address or changing the DHCP server or firewall.

Windows `status` reported `Connected:false` with the original RunID while
Wi-Fi was down. Repeated `status` checks then showed the original RunID and
fingerprint connected on the same Windows hotspot adapter, at a Pi IPv4
address that changed from `192.168.137.29` to `192.168.137.108`. The operator
did not reapprove the host, restart it, reconnect, or issue `rediscover`.
The fresh scan saw the new endpoint and no longer saw the old one, and
`uname -m` on the recovered session returned `aarch64`. There was no command
in flight during the outage; M5a separately covers no replay.

Host exit revoked the session. The temporary identity and profile were
removed and both B manifests passed (30 and 18 entries). The Pi returned to
`NKU_WLAN` with Tailscale SSH available. The temporary Wi-Fi profile and
fallback timer were removed, the Windows hotspot was stopped, and the
Windows native HTTPS probe returned 200.

## Phone hotspot field procedure

1. Record Windows' current WLAN and confirm the Pi management route uses
   Tailscale over Wi-Fi. Verify B is mounted and stage temporary identities;
   keep the original WLAN profiles. Arrange and verify a Pi-local timer that
   restores the original Wi-Fi before either device changes networks.
2. Join the same phone hotspot natively on Windows and Pi. Enter any Wi-Fi
   secret locally. Record the assigned addresses, their interfaces, and the
   Windows public route. Require the tested route to use the phone hotspot
   subnet and interface, never Ethernet or Tailscale.
3. In each direction, start a fresh approved host and controller profile.
   Record automatic discovery and native TCP to the known test listener
   separately, then verify its displayed fingerprint, run read-only commands
   and open a native PTY. If discovery is absent but TCP is reachable, try a
   fingerprint-pinned explicit endpoint as a separate diagnostic. If TCP also
   fails, record reachability and discovery separately; do not infer client
   isolation from a failed scan or ping alone. Do not change the firewall or
   assign addresses to force a pass.
4. Revoke, clean up temporary identities and any temporary hotspot profiles,
   recheck B, and restore the original Windows and Pi WLANs. Verify the
   Windows public path and Tailscale management before stopping the fallback.

## Phone hotspot field results

On December 16, 2026, both devices joined the same physical phone hotspot
and obtained native addresses on `10.106.216.0/24`. The Windows-hosted
hotspot was off. Windows HTTPS returned 200 while on the phone hotspot.
The Pi management session stayed separate on Tailscale.

- Windows → Pi: the native Windows controller found the B-drive ARM64 host
  on `WLAN` (interface 11) over both IPv4 and scoped IPv6. The pinned IPv4
  session ran two separate commands; native OpenSSH allocated `/dev/pts/0`.
  Host exit revoked the old endpoint and the temporary profile was cleared.
- Pi → Windows: the B-drive ARM64 controller found the native Windows host
  on `wlan0` over both families. Two initial two-second direct TCP probes
  timed out. A subsequent fingerprint-pinned IPv6 connection succeeded
  without changing network settings, ran two commands, and opened native
  `cmd.exe` via OpenSSH with immediate input EOF. The temporary process,
  operator key, and controller profile were removed. This shows a working
  IPv6 path in that run; the IPv4 SSH path and the cause of those initial
  timeouts were not established.

Both devices returned to `NKU_WLAN`; the Pi used its local restore service,
and Windows rejoined after disconnecting from the phone hotspot. Both
experimental Wi-Fi profiles were removed. Tailscale SSH and the Windows
native HTTPS probe were verified again. Both B manifests passed.

## Ethernet field procedure: insertion and same-run recovery

An evening preflight on December 14 verified that `7873443` starts with no
carrier on the Pi and that the native Windows controller reports
`waiting_for_network`. No insertion was observed during the window. The first
harness stopped on a missing local `jq` dependency; the revised harness uses
Python's standard library and a remote stop signal. A short no-carrier retry
verified timeout and cleanup; both media manifests still pass. First insertion
was subsequently verified in M5k and recovery in M5l. Because this Pi's native
address was only briefly available after insertion, M5l started with the cable
unplugged. Once initial SSH succeeded, the operator was prompted immediately to
unplug. The recovery result is based on recorded carrier loss and SSH loss.

On December 14, 2026 (China Standard Time), the Pi NetworkManager journal
recorded repeated `eth0` activation attempts, each starting a 45-second DHCPv4
transaction and ending with `ip-config-unavailable`. The last observed failure
in the morning sample was at 07:34:26. A link-local IPv6 address was usable during
the earlier M5i run; the interface later had carrier but no address. This describes the Pi's native
configuration, not a diagnosed defect in the cable or SSH. Do not add an address
or alter autoconnect to obtain a passing sample.

1. Keep the Pi's wireless management and Windows Internet path unchanged.
   On both ends, start recording native carrier and addresses on the experimental
   Ethernet before moving the cable. Use the same candidate throughout the run.
2. With the cable unplugged, launch the Pi host with `-link wired` and approve
   once. Record the displayed fingerprint and verify the host is waiting for a
   usable address. Insert the cable and record carrier, address, discovery and
   successful SSH as separate events. In the native Windows controller, check
   `status` and then use `connect -link wired -wait 1m -fingerprint …`; do not
   supply an address. If no usable address becomes available, record waiting or
   timeout rather than trying on the wireless interface.
3. Once connected, record the `RunID`, `Fingerprint`, `Link`, and `Route` from
   controller `status` and issue a read-only command. Unplug the cable again,
   leaving both applications running. Wait until the controller shows
   `Connected:false` before reconnecting the cable; otherwise the sample cannot
   prove recovery from a lost SSH connection.
4. After carrier and addressing return, poll `status` for automatic recovery
   without issuing another `connect`. If this fails, record it separately and
   then try `rediscover`. A pass requires an Ethernet route, the same run ID
   and fingerprint, and a new read-only command and OpenSSH session succeeding.
   Record whether the native address changed; if not, this does not verify
   physical readdressing. Run interrupted-command assertions separately from
   this operator-driven timing test; M5a already covers no automatic replay.
5. Disconnect, stop the host, remove the disposable key and verify both media
   manifests plus the unchanged management path. No listener should remain
   running while waiting for the operator's next response.
