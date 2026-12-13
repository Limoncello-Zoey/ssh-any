#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 2 || $EUID != 0 ]]; then
    printf 'Usage: sudo bash %s ABSOLUTE_LINUX_ARM64_RELEASE_DIRECTORY NON_ROOT_USER\n' "$0" >&2
    exit 2
fi
release=$1
user=$2
[[ $release = /* && $(id -u "$user") != 0 ]]
node_bin="$release/resources/bin/sshany-node-linux-arm64"
controller="$release/resources/bin/sshany-control-linux-arm64"
handover="$release/resources/skill/ssh-any/scripts/handover.mjs"
for path in "$node_bin" "$controller" "$handover"; do test -f "$path"; done

work=$(mktemp -d /tmp/sshany-paths.XXXXXXXX)
run="sshany-paths-${work##*.}"
tx=$run-tx
rx=$run-rx
cleanup() {
    local result=$? ns pid
    trap - EXIT
    for ns in "$tx" "$rx"; do
        if ip netns exec "$ns" true 2>/dev/null; then
            for pid in $(ip netns pids "$ns"); do kill "$pid" 2>/dev/null || true; done
            ip netns delete "$ns" || result=1
        fi
    done
    rm -r -- "$work" || result=1
    exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

ip netns add "$tx"
ip netns add "$rx"
ip -n "$tx" link set lo up
ip -n "$rx" link set lo up
for pair in 'a 192.0.2' 'b 198.51.100'; do
    read -r lane subnet <<< "$pair"
    ip -n "$rx" link add name "rx-$lane" type veth peer name "tx-$lane" netns "$tx"
    ip -n "$rx" addr add "$subnet.1/24" dev "rx-$lane"
    ip -n "$tx" addr add "$subnet.2/24" dev "tx-$lane"
    ip -n "$rx" link set "rx-$lane" up
    ip -n "$tx" link set "tx-$lane" up
done
in_ns() {
    local ns=$1
    shift
    ip netns exec "$ns" runuser -u "$user" -- "$@"
}

chown -- "$user" "$work"
mkdir "$work/receive"
printf '%s\n' '{"architecture":["/usr/bin/uname","-m"]}' > "$work/catalog.json"
printf 'ssh-any isolated path test\n' > "$work/sample.bin"
chown -R -- "$user" "$work"
runuser -u "$user" -- ssh-keygen -q -t ed25519 -N '' -f "$work/operator"
pin=$(ssh-keygen -lf "$work/operator.pub" | awk '{print $2}')
printf 'Run %s, %s\n' "$run" "$(uname -sr)"
in_ns "$tx" "$node_bin" -serve -interface tx-a -interface tx-b -operator-key "$work/operator.pub" \
    -approve-key "$pin" -receive-dir "$work/receive" -command-file "$work/catalog.json" \
    -lifetime 80s </dev/null > "$work/host.jsonl" &
host=$!
for ((i=0; i<50; i++)); do
    if [[ -f $work/host.jsonl && $(grep -c '"event":"listening"' "$work/host.jsonl") -ge 2 ]]; then break; fi
    kill -0 "$host"
    sleep .1
done
in_ns "$rx" "$controller" discover_ssh_hosts -wait 4s > "$work/before.json"
in_ns "$rx" "$controller" discover_ssh_hosts -wait 12s > "$work/after.json" &
discover=$!
sleep 3
changed=$(date -u '+%FT%T.%3NZ')
ip -n "$tx" addr del 192.0.2.2/24 dev tx-a
ip -n "$tx" addr add 192.0.2.3/24 dev tx-a
wait "$discover"

node --input-type=module - "$work" "$controller" "$changed" <<'NODE'
import fs from 'node:fs';
import assert from 'node:assert/strict';
const [work, controller, changed] = process.argv.slice(2);
const read = name => JSON.parse(fs.readFileSync(`${work}/${name}`, 'utf8'));
const before = read('before.json').candidates;
const after = read('after.json').candidates;
assert.equal(before.length, 1);
assert.equal(after.length, 1);
const [old] = before, [current] = after;
assert.equal(current.nonce, old.nonce);
assert.equal(current.host_fingerprint, old.host_fingerprint);
const local = fs.readFileSync(`${work}/host.jsonl`, 'utf8');
assert.ok(local.includes(current.host_fingerprint) && local.includes(current.nonce));
const paths = device => Object.fromEntries(device.paths.map(p => [p.interface, p]));
assert.equal(old.paths.length, 2);
assert.equal(current.paths.length, 2);
const aOld = paths(old)['rx-a'], aNew = paths(current)['rx-a'];
const bOld = paths(old)['rx-b'], bNew = paths(current)['rx-b'];
assert.match(aOld.remote_address, /^192\.0\.2\.2:/);
assert.match(aNew.remote_address, /^192\.0\.2\.3:/);
assert.equal(bNew.remote_address, bOld.remote_address);
assert.ok(Date.parse(aNew.first_seen) >= Date.parse(changed));
assert.ok(Date.parse(bNew.first_seen) < Date.parse(changed));
assert.ok(Date.parse(bNew.seen) > Date.parse(changed));
const identity = { confirmed_fingerprint: current.host_fingerprint, nonce: current.nonce };
const stale = { id: 'old', method: 'confirm_device_pairing', params: {
  ...identity, interface: aOld.interface, remote_address: aOld.remote_address, candidate: old,
} };
fs.writeFileSync(`${work}/stale.jsonl`, JSON.stringify(stale) + '\n');
for (const p of [aNew, bNew]) {
  fs.writeFileSync(`${work}/${p.interface}.json`, JSON.stringify({
    ...identity, controller, mode: 'beacon', interface: p.interface,
    remote_address: p.remote_address, local_address: p.local_address,
    operator_key: `${work}/operator`, wait_seconds: 4,
    commands: [{ command: 'architecture' }],
    files: [{ local_path: `${work}/sample.bin`, remote_path: `${p.interface}.bin` }],
  }));
}
console.log(JSON.stringify({ changed, before: old.paths, after: current.paths }));
NODE
in_ns "$rx" "$controller" serve < "$work/stale.jsonl" > "$work/rejected.jsonl"
node -e 'const assert = require("node:assert/strict"); const r = JSON.parse(require("node:fs").readFileSync(process.argv[1], "utf8")); assert.equal(r.id, "old"); assert.match(r.error, /require exactly one current path/); console.log("Expired candidate rejected")' "$work/rejected.jsonl"

for lane in rx-a rx-b; do
    in_ns "$rx" node "$handover" "$work/$lane.json" > "$work/$lane-report.json"
    cmp "$work/sample.bin" "$work/receive/$lane.bin"
    node -e 'const assert = require("node:assert/strict"); const [, file, lane] = process.argv; const r = require(file); assert.equal(r.handover_complete, true); assert.equal(r.connection.path.interface, lane); assert.equal(r.connection.remote_endpoint, r.pairing.path.remote_address); assert.equal(r.files[0].hash_matched, true); console.log(`${lane}: ${r.connection.local_endpoint} -> ${r.connection.remote_endpoint}, SHA-256 matched`)' "$work/$lane-report.json" "$lane"
done
