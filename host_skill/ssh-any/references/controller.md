# Controller reference

Use Node.js on the controller side for this helper. The node on the USB media does not need Node.js. When called from WSL2, use the absolute WSL path to the Windows `.exe`; the helper translates absolute Linux input paths with `wslpath` for that process.

```json
{
  "controller": "/path/to/resources/bin/sshany-control-windows-x64.exe",
  "interface": "selected interface name",
  "mode": "manual",
  "remote_address": "192.0.2.75:48901",
  "confirmed_fingerprint": "SHA256:replace-with-the-fingerprint-read-from-the-node",
  "nonce": "replace-with-the-nonce-read-from-the-node",
  "operator_key": "/home/operator/.ssh/handover_key",
  "commands": [{"command": "architecture", "timeout_sec": 10, "max_output_bytes": 2048}],
  "files": [{"local_path": "/home/operator/input.bin", "remote_path": "handover/input.bin"}]
}
```

`mode: "beacon"` selects a fresh result matching the confirmed fingerprint and nonce on the specified interface. Optionally set `remote_address` and `local_address` to disambiguate paths. `mode: "manual"` requires `remote_address`, and discovery results do not choose or change that endpoint. The report records the actual source and both TCP endpoints. `discovery_port` and `wait_seconds` are optional overrides for the discovery window.

For an explicitly selected Windows/WSL localhost test, use `mode: "manual"`, `interface: "virtual-loopback"` and `remote_address: "127.0.0.1:PORT"`. This path accepts no beacon or non-loopback endpoint and is never used automatically. Its report represents a virtual path, not a wired or wireless result.

## Existing system SSH

Start the temporary Host locally with `-serve -listen 127.0.0.1:0` and the usual local approvals. In the manual plan, set `remote_address` to the system SSH address and port. Keep the temporary Host's fingerprint, nonce, and operator key in the usual fields. Add `existing_ssh` with `username`, the independently confirmed system Ed25519 `confirmed_fingerprint`, and the port printed by the temporary Host as `bridge_port`. Provide the local path to the existing account's authorized private key as `existing_ssh_key`.

The account must already be allowed to forward to that loopback port. The controller does not enable forwarding, change the service, execute commands on the outer SSH connection, or fall back to a different path. The report records the outer TCP path and the temporary Host's loopback endpoint separately.

Each command names an entry in the device operator's `-command-file` catalog. By default, a timeout or nonzero exit stops the handover. For explicit acceptance checks, set `expected_exit_code`, `expected_timed_out` (defaults to `false`), `expected_truncated`, `expected_stdout`, or `expected_stderr`. Output expectations compare exact strings, including line endings. An expected timeout defaults to exit code `-1`; a matching result lets the next check run in the same session. Any mismatch stops before file uploads and keeps the result in the report. Each file is written under `-receive-dir`; the parent must already exist. `timeout_seconds` for a file is optional. The helper exits nonzero for an incomplete handover.

For direct tools, run `sshany-control serve` and write one JSON object per line. Each response echoes `id` and contains `result` or `error`. Keep the same process open and use the returned `session_id` in later requests. Closing standard input closes the authenticated session. Discovery is also available as a one-shot CLI subcommand.

| `method` | `params` |
| --- | --- |
| `discover_ssh_hosts` | `interface`, optional `wait_seconds` and `discovery_port` |
| `confirm_device_pairing` | `interface`, `remote_address`, `confirmed_fingerprint`, `nonce`, optional `local_address` and full discovery `candidate`, or explicit manual `existing_ssh` |
| `connect_and_probe` | `operator_key`, optional `existing_ssh_key` for system SSH |
| `send_connection_ack` | `session_id` |
| `run_remote_command` | `session_id`, `command`, `timeout_sec`, `max_output_bytes` |
| `upload_file_and_verify` | `session_id`, `local_path`, `remote_path`, optional `timeout_seconds` |
