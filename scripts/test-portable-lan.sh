#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "$0")/.."
scratch=$(mktemp -d)
trap 'find "$scratch" -depth -delete' EXIT
# Only the veth media classification is substituted. Every controller operation
# and all UDP/TCP traffic run through the production code in isolated namespaces.
printf '{"Replace":{"internal/portablelan/adapters_linux.go":"internal/portablelan/testdata/lab_adapters.go"}}\n' > "$scratch/overlay.json"
go build -overlay "$scratch/overlay.json" -o "$scratch/controller" ./cmd/sshany-connect
unshare -Urn -- env SSHANY_ISOLATED_LAN=1 SSHANY_ISOLATED_CONTROLLER="$scratch/controller" \
    bash -ec 'ip link set lo up; exec go test -v ./internal/portablelan -run "^TestIsolatedDualStackLAN$" -count=1 -timeout=85s'
