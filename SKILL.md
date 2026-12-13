---
name: ssh-any
description: Connect to a portable SSH-Any host the user has authorized, check or recover the active connection, use it for requested remote tasks, and disconnect.
---

# SSH-Any

Use `controller/sshany-connect-<platform>` from the built package (`.exe` on
Windows). Use the controller native to the operating system and network path;
in WSL, use the Windows binary for Windows-owned links. From a source checkout,
build the package with `bash scripts/build-portable.sh` if it is not built yet.

1. Run `status` first. Reuse an active connection to the intended device; report
   the authenticated account and platform. An access-only request is complete at
   this point. Do not invent a remote task or transfer a test file.
2. For first access, the person at the device must launch the portable host and
   approve the displayed account and SSH scope. Ask them for the displayed host
   fingerprint and, in the explicit-address preview, the endpoint. Do not trust
   a fingerprint learned from the network alone. Run `connect -address IP:PORT
   -fingerprint SHA256:...`; bracket an IPv6 address. Initial enrollment uses the
   operator key already installed on this controller. If it is missing, use the
   initializer to make a personal USB kit before requesting device approval.
3. For subsequent requested tasks, run `run -- '<whole remote command>'` with
   the CLI. Pass the exact command as a single argument; use POSIX shell syntax on
   Linux and `cmd.exe` syntax on Windows. For a human terminal, run
   `ssh -F <Config from status> ssh-any` with the native OpenSSH client.
4. If the approved host moved, run `rediscover -address IP:PORT`. This retains
   the same pinned run identity. A host restart requires fresh approval and
   fingerprint verification. Never replay a command with an unknown outcome.
5. Run `disconnect` to end the Agent connection and remove its profile. Close
   any separate OpenSSH terminals as well; closing the host application revokes
   access for all clients.

Phase 1 reports are for compatibility and acceptance, not a dependency for
this workflow. Do not change routes, interface settings or firewall rules to
make access work.
