#!/bin/sh
set -eu
cd -- "$(dirname -- "$0")"
case $(uname -m) in
  x86_64) platform=Linux-x64 ;;
  aarch64|arm64) platform=Linux-arm64 ;;
  *) echo 'Supported Linux architectures: x86_64 and aarch64' >&2; exit 1 ;;
esac
case ${1-} in
  --windows) set -- -wsl-windows ;;
  '') set -- ;;
  *) echo 'Usage: sh setup.sh [--windows]' >&2; exit 2 ;;
esac
init=./init-keys/init-$platform
[ -x "$init" ] || chmod u+x "$init"
exec "$init" -install-skill "$@"
