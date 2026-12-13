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

# Model restrictions on the selected client link only; rx-b remains reachable.
ip netns exec "$rx" nft -f - <<'NFT'
table ip sshany_test {
    chain input {
        type filter hook input priority filter; policy accept;
        iifname "rx-a" udp dport 48729 counter drop
    }
}
NFT
node --input-type=module - "$work" <<'NODE'
import fs from 'node:fs';
const work = process.argv[2];
const plan = JSON.parse(fs.readFileSync(`${work}/rx-a.json`, 'utf8'));
plan.mode = 'manual';
plan.files[0].remote_path = 'manual-broadcast-filter.bin';
fs.writeFileSync(`${work}/manual.json`, JSON.stringify(plan));
plan.files[0].remote_path = 'manual-client-isolation.bin';
fs.writeFileSync(`${work}/isolated.json`, JSON.stringify(plan));
NODE
in_ns "$rx" node "$handover" "$work/manual.json" > "$work/manual-report.json"
cmp "$work/sample.bin" "$work/receive/manual-broadcast-filter.bin"
node -e 'const a = require("node:assert/strict"); const r = require(process.argv[1]); a.deepEqual(r.discovery.candidates, []); a.equal(r.pairing.source, "manual"); a.equal(r.connection.path.interface, "rx-a"); a.equal(r.handover_complete, true); console.log("Broadcast filtered: selected manual path completed handover")' "$work/manual-report.json"

ip netns exec "$rx" nft add rule ip sshany_test input iifname rx-a ip saddr 192.0.2.3 ip protocol tcp counter drop
if in_ns "$rx" node "$handover" "$work/isolated.json" > "$work/isolated-report.json"; then
    printf 'Unexpected successful handover on the isolated link.\n' >&2
    exit 1
fi
test ! -e "$work/receive/manual-client-isolation.bin"
node -e 'const a = require("node:assert/strict"); const r = require(process.argv[1]); a.deepEqual(r.discovery.candidates, []); a.equal(r.pairing.source, "manual"); a.equal(r.failed_step, "connect_and_probe"); a.match(r.error, /connect via "rx-a"/); a.equal(r.handover_complete, false); a.equal(r.connection, null); a.equal(r.acknowledgement, null); a.deepEqual(r.commands, []); a.deepEqual(r.files, []); console.log(`Broadcast and TCP filtered: ${r.error}`)' "$work/isolated-report.json"
ip netns exec "$rx" nft -j list chain ip sshany_test input > "$work/counters.json"
node -e 'const a = require("node:assert/strict"); const rules = require(process.argv[1]).nftables.flatMap(x => x.rule ? [x.rule] : []); const packets = rules.map(r => r.expr.find(e => e.counter).counter.packets); a.equal(packets.length, 2); a.ok(packets.every(n => n > 0)); console.log(`Drop counters: UDP ${packets[0]}, TCP ${packets[1]}`)' "$work/counters.json"
in_ns "$rx" "$controller" discover_ssh_hosts -interface rx-b -wait 3s > "$work/control-path.json"
ip netns exec "$rx" nft delete table ip sshany_test
in_ns "$rx" "$controller" discover_ssh_hosts -interface rx-a -wait 3s > "$work/restored.json"
node -e 'const a = require("node:assert/strict"); const [, b, r] = process.argv; const [other] = require(b).candidates; const [restored] = require(r).candidates; a.equal(other.nonce, restored.nonce); a.equal(other.host_fingerprint, restored.host_fingerprint); a.deepEqual(other.paths.map(p => p.interface), ["rx-b"]); a.deepEqual(restored.paths.map(p => p.interface), ["rx-a"]); console.log("Alternate link stayed discoverable; selected link rediscovered after removing filters")' "$work/control-path.json" "$work/restored.json"
