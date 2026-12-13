SSH-Any | Portable LAN handover

See 使用说明.md for setup and COMPATIBILITY.md for the tested platforms.
Select the launch file for your OS and CPU. On Linux, run the .sh file
with sh from a terminal. On Windows, open the .exe directly. With no
arguments, choose the intended LAN interface(s) and confirm the operator
public key before the entry opens a listener.

Use -status for JSON diagnostics. For the temporary SSH host, place the
operator's Ed25519 public key at resources/keys/operator.pub, then run the
entry from a terminal with -serve -listen LOCAL_IP:PORT as a normal user.
The device operator must compare and approve the public key fingerprint.
The controller must verify the displayed host fingerprint independently.
SSH user: handover. The basic session accepts the sshany-probe command.
Enter or Ctrl+C stops the host. The entry does not modify system SSH,
firewall rules or network settings. Do not put private keys on this drive.

To allow verified uploads, select an existing local receive directory with
-receive-dir. After SSH acknowledgement the controller can upload into
that directory, using relative paths and existing subdirectories. Target
files are never overwritten. Use a filesystem with hard-link support,
such as NTFS or ext4, for the receive directory.
Use a dedicated receive directory. Keep its .sshany-staging-v1 directory
and lease.lock in place while a host may be running. On restart, the
host removes only recognized partial uploads in that directory.

For verification commands, supply -command-file with a locally reviewed
JSON catalog, e.g. {"architecture":["/usr/bin/uname","-m"]} on Linux.
The catalog maps each approved name to an absolute executable and fixed
arguments. Remote requests choose the name, not the executable or arguments.

To wait for a LAN interface instead of supplying an IP, run with
-serve -interface NAME. Repeat -interface for each intended link. IPv4
beacons are sent only while selected interfaces are ready and no current
SSH session has acknowledged the run. IPv6 discovery is not yet enabled.
The controller's discover_ssh_hosts action reports the actual receive
interface. Beacons are not identity proof; compare fingerprints in person.

The controller Skill is under resources/skill/ssh-any. Its reference
describes all six tools and the optional Node.js handover report helper.

Independent network observers are under resources/bin. Verify a media
copy from its root with: sha256sum -c SHA256SUMS
