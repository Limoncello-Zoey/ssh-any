---
name: ssh-any
description: Connect to a portable SSH-Any host the user has authorized, check or recover the active connection, use it for requested remote tasks, and disconnect.
---

# SSH-Any

Resolve `controller/sshany-connect-*` **relative to this SKILL.md**, not the
working directory. An installed skill contains exactly one controller: use
that executable, including the Windows `.exe` when installed from WSL with
`--windows`. Keep using that OS account and its key for all calls. When using
the full kit select Windows-x64.exe, Linux-x64 or Linux-arm64 according to the
operator's setup. For a Windows controller use `ssh.exe` for native terminals.
If there is no controller, ask the operator to run Setup from the release.

1. Run `status` first. If `Connected` is true for the intended device, reuse it
   and report the authenticated account, platform, and selected path. A request
   just to connect is complete once the connection is verified. Do not invent
   a remote task or transfer a test file. If `Connected` is false but `RunID`
   is nonempty, a previous approval is still tracked locally; follow step 4
   rather than starting another connection. If the retained session belongs
   to a different device, confirm before disconnecting it to switch targets.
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
   `rediscover` to actively look for the same approved run. The tool retains
   the original link restriction. A tracked `RunID` alone does not mean the
   device is reachable or authorization is still valid. If the operator says
   access was revoked or declined, stop trying and run `disconnect` to clear
   the old session. If the host restarted and the user wants to reconnect,
   disconnect the stale session and follow step 2 with fresh approval and
   the new displayed fingerprint. Never replay a command with an unknown
   outcome.
5. Run `disconnect` to end the Agent connection and remove its profile. Close
   any separate OpenSSH terminals as well; closing the host application revokes
   access for all clients.

Phase 1 reports are for compatibility and acceptance, not a dependency for
this workflow. Do not change routes, interface settings or firewall rules to
make access work.
