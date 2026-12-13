SSH-Any | Temporary SSH Host preview

Select the launch file for your OS and CPU. On Linux, run the .sh file
with sh from a terminal. On Windows, open the .exe directly.

Use -status for JSON diagnostics. For the temporary SSH host, place the
operator's Ed25519 public key at resources/keys/operator.pub, then run the
entry from a terminal with -serve -listen LOCAL_IP:PORT as a normal user.
The device operator must compare and approve the public key fingerprint.
The controller must verify the displayed host fingerprint independently.
SSH user: handover. The preview only accepts the sshany-probe command.
Enter or Ctrl+C stops the host. The entry does not modify system SSH,
firewall rules or network settings. Do not put private keys on this drive.

Independent network observers are under resources/bin. Verify a media
copy from its root with: sha256sum -c SHA256SUMS
