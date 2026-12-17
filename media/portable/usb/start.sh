#!/bin/sh
set -eu
cd -- "$(dirname -- "$0")"
if [ ! -f resources/keys/operator.pub ]; then
  echo 'Run Setup on the controller first, then copy the prepared usb folder.' >&2
  exit 1
fi
case $(uname -m) in
  x86_64) host=./Linux-x64/ssh-any ;;
  aarch64|arm64) host=./Linux-arm64/ssh-any ;;
  *) echo 'Supported Linux architectures: x86_64 and aarch64' >&2; exit 1 ;;
esac
if [ ! -x "$host" ]; then
  chmod u+x "$host" 2>/dev/null || :
  if [ ! -x "$host" ]; then
    echo 'Copy the usb folder to your home directory, then run sh start.sh there.' >&2
    exit 1
  fi
fi
exec "$host"
