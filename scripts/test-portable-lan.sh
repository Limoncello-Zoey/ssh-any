#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "$0")/.."
exec unshare -Urn -- env SSHANY_ISOLATED_LAN=1 go test -v ./internal/portablelan -run '^TestIsolatedDualStackLAN$' -count=1 -timeout=45s
