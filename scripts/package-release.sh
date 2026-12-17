#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "$0")/.."
mkdir -p dist
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
bash scripts/build-portable.sh --release "$stage/SSH-Any-Phase2"
(
    cd "$stage"
    python3 -m zipfile -c SSH-Any.zip SSH-Any-Phase2
    unzip -q SSH-Any.zip -d extracted
    cd extracted/SSH-Any-Phase2
    sha256sum --strict --quiet -c SHA256SUMS
    test "$(find usb/resources/keys -type f -printf '%f\n')" = README.txt
)
bash scripts/test-portable-kit.sh "$stage/extracted/SSH-Any-Phase2"
mv "$stage/SSH-Any.zip" dist/
cd dist
sha256sum SSH-Any.zip > SSH-Any.zip.sha256
