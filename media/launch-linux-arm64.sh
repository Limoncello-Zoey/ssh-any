#!/bin/sh
set -eu
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
if [ "$(uname -m)" != aarch64 ]; then
    printf '%s\n' 'This entry requires Linux ARM64.' >&2
    exit 1
fi
exec "$here/resources/bin/sshany-node-linux-arm64" "$@"
