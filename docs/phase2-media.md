# SSH-Any phase 2 media candidate

On December 14, 2026 (China Standard Time), two builds from `git archive
b7a306b` used `GOPROXY=off` and the local Go module cache. The builds produced
identical `SHA256SUMS` files for the Windows x64, Linux x64 and Linux ARM64
packages. The manifest SHA-256 is
`6b0b459fb8bb4665e96ad2289825ecb7e28f390afd4703de934fba5bb3815e06`.

| Location | Result |
| --- | --- |
| `dist/phase2-m5-b7a306b` | Clean-source build; all 18 manifest entries verified. |
| `E:\SSH-Any-Phase2-RC-b7a306b` (exFAT; WSL `/mnt/e/SSH-Any-Phase2-RC-b7a306b`) | Verified directly from the flash drive before and after smoke tests; no extra files or test key remain. |
| `E:\SSH-Any-Phase1` | Independent checksum verification passed; the phase 1 manifest still matches `docs/phase1-media.md`. |
| Raspberry Pi flash drive | Not reached. The device was offline in Tailscale, so neither its phase 1 copy nor the phase 2 candidate was touched. |

`TestMediaBinaryWithUnwritableHome` ran the built media executables under the
current non-elevated account on both WSL Linux x64 and native Windows x64. The
test verified that `/sys` and `C:\Windows\System32`, respectively, rejected file
creation, set the controlled process's home and working directory to that location,
approved loopback SSH with a disposable operator key, pinned the fingerprint printed
by the program, and executed `whoami`. The key initializer left the private key in
a temporary controller home; the test then removed the public key from the media.

This is a single flash drive exercised by two environments on the same machine.
It does not count as carrying the same drive across devices, a Raspberry Pi result,
or a physical network pass. See [phase 2 acceptance](portable-tests.md).

## Candidate 1924181

The refreshed candidate includes the controller crash cleanup and native Windows
IPv6 multicast membership fix. It was rebuilt offline from `git archive 1924181`
into `dist/phase2-m5-1924181` and independently verified on
`E:\SSH-Any-Phase2-RC-1924181`. The manifest SHA-256 is
`c4ecfd5db081a0e6c9224ed5c6cb400dd8c19511ef1ee03b3f453c68daad6a96`.
Both x64 media smoke tests passed again and left no key on the drive. The phase 1
package still verified against its original manifest.

After the Raspberry Pi came back online on December 14, 2026, the same
candidate was transferred over its existing Tailscale management connection to
`/media/zoey/5CB2-F83E/SSH-Any-Phase2-RC-1924181`. The manifest matched the
Windows-side copy, the candidate contained no operator key or extra files, and
the Pi's phase 1 package still passed its original manifest. The ARM64 launcher
ran `-h` from VFAT as `zoey`, without authorizing or starting an SSH listener.
Physical SSH acceptance and moving the same drive between devices remain pending.

## Candidate 7873443

Built offline from a clean `git archive 7873443` into `dist/phase2-m5-7873443`.
Includes the Windows terminal EOF fix and multiline connection diagnostics.
Manifest SHA-256:
`d66419d1ecb959af21dd43d656cf8ff1e69c8a9ce93e87509d574e898d328322`.
Verified directly from `E:\SSH-Any-Phase2-RC-7873443` and
`/media/zoey/5CB2-F83E/SSH-Any-Phase2-RC-7873443` after the attempted reverse
hotspot test. Both copies remained free of the temporary operator public key.
See the [phase 2 acceptance matrix](portable-tests.md) for field results. These
copies reside on separate physical drives; this is not the drive-swap test.

### Same-drive field check

The Windows USB drive (B) was verified as exFAT with volume serial `E2C5082C`;
both phase 1 and candidate manifests passed before WSL unmounted `E:`. The
operator reported moving B to the Pi and reconnecting the Pi's original drive
(A) in a different port. The Pi still responded over Tailscale, but repeated
management connections closed before the SSH banner or key exchange. B's
volume UUID, mount, and executable could not be checked during that outage.
The SSH symptom did not establish a USB fault.

After the Pi restarted at 22:15:58 on December 14, 2026 (China Standard Time),
management SSH recovered. A was disconnected. B enumerated at 22:21:54 as
SuperSpeed USB mass storage and mounted as exFAT with the expected UUID
`E2C5-082C`. The phase 1 and `7873443` manifests passed, and the ARM64 launcher
executed `-h` directly from B. No USB reset, overcurrent, undervoltage, or I/O
error was observed in the checked insertion window. The previous boot journal
was not retained, so this does not diagnose the earlier black screen. An
approved SSH session from B itself remains to be verified.

On December 16, 2026, at 04:16–04:18 China Standard Time, WSL and native
Windows TCP probes to the management SSH port timed out, as did a Tailscale
ping, even though Tailscale status listed the Pi via a relay. Windows E: had
no ready volume. This attempt could not recheck B's mount or start the field
session. The local `7873443` manifest passed all 18 checks, and its native
Windows controller reported an empty session with an isolated profile.

Management SSH recovered over `tailscale0` on December 16 at 04:26 China
Standard Time. The Pi mounted B (`E2C5-082C`) at `/media/zoey/E2C5-082C1`;
phase 1 and `7873443` checks passed again. On the existing WLAN, refusal
and approval ran directly from B but Windows found no candidate. No network
settings were changed. This was not the Windows hotspot retest.

At 04:28, the approved ARM64 host ran directly from B while the verified
Windows `7873443` controller discovered it on native Ethernet IPv6 (interface
22) and pinned the displayed host key. Separate commands on one session
returned `zoey` and `aarch64`, and native Windows OpenSSH opened `/dev/pts/0`.
After host exit, the former SSH endpoint refused the connection. The
controller profile and test keys were removed; B passed all 30 phase 1 and
18 phase 2 checks again, and Tailscale management was still available.

This completes the Pi side of the physical drive move. On Windows the same
B drive had previously hosted the approved `1924181` reverse hotspot session
([M5f](portable-tests.md)) and passed the `7873443` manifest. A successful
Windows hotspot host session directly from B on `7873443` is not claimed.

The ARM64 build of `TestMediaBinaryWithUnwritableHome` also passed natively on
the Pi against drive A's VFAT copy. As the non-root account, the test confirmed
it could not create a file in `/sys`, assigned `/sys` as the controlled process's
home and working directory, then approved and pinned a loopback SSH connection
and checked `whoami`. The test key was removed, and the media manifest passed
both before and after the test. Loopback kept the test separate from the
Ethernet and hotspot results.

## Local documentation refresh 663a92c

`dist/phase2-docs-663a92c` was built offline from a clean archive. All 18
manifest entries passed, and all nine executables were byte-identical to
`7873443`. The refresh includes the updated Agent recovery guide and field
procedure; it contains no operator key. The manifest SHA-256 is
`2bc05e01a4b8009d8b4627f3210d2d9ffec3eae1c86fb122d9f8933b9af3f28e`.
This is a local build, not a deployment to either drive or a field pass.
