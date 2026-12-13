# SSH-Any portable command preview

This is a phase 2 development build. It supports per-run authorization,
standard SSH remote commands without a preset command list, native Linux and
Windows terminals (Windows requires ConPTY), and dual-stack local discovery.
The phase 1 release is unchanged.

1. In the built package, run the initializer for the controller's platform from
   `init-keys/`. It creates or reuses `~/.ssh-any/operator` and exports only
   `usb/resources/keys/operator.pub`. Keep the private key off the USB drive.
2. Use the entire `usb/` directory together, retaining its platform and resources
   directories. Launch `ssh-any` (`ssh-any.exe` on Windows) from the appropriate
   platform directory under a non-elevated account. It does not need writable
   storage on the controlled host.
3. The program shows the local account, authorization scope, and fingerprints.
   Typing `yes` allows access for this run. Anything else exits without listening.
   Use Ctrl+C or close the application to revoke access.

By default the device advertises after approval on usable local Ethernet and
Wi-Fi. Use `-link wired` or `-link wireless` to limit exposure, or `-listen
IP:PORT` for an explicit diagnosis without discovery. The SSH protocol username
`sshany` does not select an OS user: permissions always come from the account
running the portable binary.

Use the native program from `controller/`. Start with `status`, then use
`connect -fingerprint SHA256:...` with the fingerprint from
the controlled device (use the **Host key**, not the Operator). Use `run --
'<command>'` for Agent commands, or `ssh -F <Config from status> ssh-any` for a
regular terminal. Linux uses the account owner's absolute `SHELL` (or `/bin/sh`);
Windows uses native `cmd.exe`. The controller tries to restore the same run
after a network change. Use `rediscover` to look immediately, or `disconnect`
to clear the connection and profile. Closing the host application revokes
existing access. Use `-link wired` or `-link wireless` at connect time to require
that link type; the restriction persists through recovery. `-address` is a
diagnostic override available only when not requiring a specific link type.

From source, `bash scripts/build-portable.sh` builds and checks the three-platform
package in `dist/ssh-any-portable` without including an operator key.
