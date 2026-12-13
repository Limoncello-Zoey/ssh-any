#!/usr/bin/env bash
set -euo pipefail

if (( $# != 4 )); then
    printf 'Usage: bash %s WINDOWS_OBSERVER PI_ALIAS PI_OBSERVER NEW_LOG_DIR\n' "$0" >&2
    exit 2
fi

win=$1
pi=$2
remote=$3
logs=$4
seconds=${SSHANY_WATCH_SECONDS:-90}
: "${SSHANY_WINDOWS_ETHERNET:?set SSHANY_WINDOWS_ETHERNET to the exact Windows Ethernet interface name}"
[[ $pi =~ ^[A-Za-z0-9][A-Za-z0-9_.-]*$ && $seconds =~ ^[1-9][0-9]{0,2}$ ]] || exit 2
(( seconds >= 10 && seconds <= 600 )) || exit 2
[[ $remote =~ ^/[A-Za-z0-9_./-]+$ ]] || { printf 'Pi observer must be an absolute path without shell metacharacters.\n' >&2; exit 2; }
[[ -f $win ]] || { printf 'Windows observer not found.\n' >&2; exit 2; }
mkdir -- "$logs"
run=$(date -u '+wired-%Y%m%dT%H%M%S')
pi_ssh=(ssh -o BatchMode=yes -o ConnectTimeout=5 "$pi")
powershell=${SSHANY_POWERSHELL:-/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe}
windows_health() {
    "$powershell" -NoProfile -NonInteractive -Command '$ErrorActionPreference="Stop"; (Find-NetRoute -RemoteIPAddress 1.1.1.1 | Select-Object -Last 1).InterfaceAlias; (Invoke-WebRequest -UseBasicParsing -TimeoutSec 8 https://www.microsoft.com).StatusCode; [Environment]::OSVersion.Version.ToString()'
}

windows_health > "$logs/windows-before.txt"
"${pi_ssh[@]}" 'ip -4 route show default; uname -sr; systemctl show ssh -p MainPID -p ActiveState' > "$logs/pi-before.txt"
rg -q ' dev wlan0 ' "$logs/pi-before.txt" || { printf 'Pi default route is not on wlan0; stop before observing.\n' >&2; exit 1; }
"$win" -run-id "$run" -interface "$SSHANY_WINDOWS_ETHERNET" -duration "${seconds}s" -interval 200ms > "$logs/windows.jsonl" &
win_pid=$!
"${pi_ssh[@]}" "$remote -run-id $run -interface eth0 -duration ${seconds}s -interval 200ms" > "$logs/pi.jsonl" &
pi_pid=$!

for ((attempt=0; attempt<40; attempt++)); do
    if [[ -s $logs/windows.jsonl && -s $logs/pi.jsonl ]]; then break; fi
    if ! kill -0 "$win_pid" "$pi_pid" 2>/dev/null; then break; fi
    sleep .1
done

if node -e '
  const fs = require("node:fs");
  const run = process.argv[1];
  for (const file of process.argv.slice(2)) {
    const e = JSON.parse(fs.readFileSync(file, "utf8").split("\n")[0]);
    if (e.type !== "initial" || e.run_id !== run || e.interfaces?.[0]?.condition !== "waiting_for_link") process.exit(1);
  }
' -- "$run" "$logs/windows.jsonl" "$logs/pi.jsonl" 2>/dev/null; then
    printf 'Both observers captured the link down. Plug the cable in now; keep Wi-Fi unchanged.\n'
    armed=1
else
    printf 'Initial samples do not show both links down; this run does not qualify as a pre-insertion capture.\n' >&2
    armed=0
fi

status=0
wait "$win_pid" || status=1
wait "$pi_pid" || status=1
"${pi_ssh[@]}" 'ip -4 route show default; uname -sr; systemctl show ssh -p MainPID -p ActiveState' > "$logs/pi-after.txt"
windows_health > "$logs/windows-after.txt"
cmp -s "$logs/pi-before.txt" "$logs/pi-after.txt" || status=1
cmp -s "$logs/windows-before.txt" "$logs/windows-after.txt" || status=1
printf 'Run %s: logs in %s. Record the operator action separately.\n' "$run" "$logs"
(( armed && status == 0 )) || exit 1
node -e '
  const fs = require("node:fs");
  for (const file of process.argv.slice(1)) {
    const samples = fs.readFileSync(file, "utf8").trim().split("\n").map(JSON.parse);
    const up = samples.find(e => e.interfaces?.[0]?.link === "up");
    if (!up) { console.error(`${file}: no link-up seen in this window`); process.exitCode = 1; }
    else console.log(`${file}: first link-up sample at ${up.at} (${up.elapsed_ms} ms from first sample)`);
  }
' -- "$logs/windows.jsonl" "$logs/pi.jsonl"
