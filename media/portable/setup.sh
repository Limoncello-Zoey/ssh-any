#!/bin/sh
set -eu
cd -- "$(dirname -- "$0")"
case $(uname -m) in
  x86_64) platform=Linux-x64 ;;
  aarch64|arm64) platform=Linux-arm64 ;;
  *) echo 'Supported Linux architectures: x86_64 and aarch64' >&2; exit 1 ;;
esac
if [ "$#" -ne 0 ]; then
  echo 'Usage: sh setup.sh (for Windows keys use Setup.cmd on Windows)' >&2
  exit 2
fi
init=./init-keys/init-$platform
[ -x "$init" ] || chmod u+x "$init"
"$init"
echo 'Ready. Copy the usb folder to your USB drive.'
