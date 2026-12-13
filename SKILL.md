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
   approve the displayed account and SSH scope. Ask for the displayed **Host key**
   fingerprint, not the operator fingerprint. Do not trust a fingerprint learned
   from the network alone. Run `connect -fingerprint SHA256:...`. Use `-link wired`
   or `-link wireless` only when the user requires that path; otherwise the tool
   prefers usable wired paths. Do not request an IP, port or adapter name for
   routine access. Use `discover` with the same link restriction to distinguish
   waiting for a local link from no announcement yet; names in discovery output
   are not authenticated. Report the account, platform and selected path from
   `status`. If the operator key is missing, initialize the personal kit before
   requesting device approval. When the user declines, stop the access request.
3. For subsequent requested tasks, run `run -- '<whole remote command>'` with
   the CLI. Pass the exact command as a single argument; use POSIX shell syntax on
   Linux and `cmd.exe` syntax on Windows. For a human terminal, run
   `ssh -F <Config from status> ssh-any` with the native OpenSSH client.
4. If the link drops, use `status` to see whether recovery succeeded; use
   `rediscover` to actively look for the same approved run. The tool retains the
   original link restriction. A host restart requires fresh approval and
   fingerprint verification. Never replay a command with an unknown outcome.
5. Run `disconnect` to end the Agent connection and remove its profile. Close
   any separate OpenSSH terminals as well; closing the host application revokes
   access for all clients.

Phase 1 reports are for compatibility and acceptance, not a dependency for
this workflow. Do not change routes, interface settings or firewall rules to
make access work.
