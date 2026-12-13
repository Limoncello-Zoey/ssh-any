#!/bin/sh
set -eu
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
if [ "$(uname -m)" != x86_64 ]; then
    printf '%s\n' 'This entry requires Linux x86_64.' >&2
    exit 1
fi
exec "$here/resources/bin/sshany-node-linux-amd64" "$@"
