#!/usr/bin/env bash
set -euo pipefail

fixture=$(mktemp -d)
trap 'unlink "$fixture/observer"; find "$fixture" -mindepth 2 -maxdepth 2 -type f -delete; rmdir "$fixture/pass" "$fixture/fail" "$fixture"' EXIT
ln -s "$PWD/scripts/testdata/wired-observer.sh" "$fixture/observer"

ssh() {
    local command=${!#}
    if [[ $command == *'ip -4 route'* ]]; then
        printf 'default via 192.0.2.1 dev wlan0 proto dhcp\nActiveState=active\n'
    else
        local executable run_flag run rest
        read -r executable run_flag run rest <<< "$command"
        "$TEST_WIRED_OBSERVER" "$run_flag" "$run"
    fi
}
export -f ssh
export TEST_WIRED_OBSERVER="$fixture/observer"
export SSHANY_POWERSHELL=/usr/bin/true SSHANY_WINDOWS_ETHERNET=test SSHANY_WATCH_SECONDS=10

TEST_WIRED_LINK=down bash scripts/watch-wired.sh "$fixture/observer" pi /test/observer "$fixture/pass"
if TEST_WIRED_LINK=up bash scripts/watch-wired.sh "$fixture/observer" pi /test/observer "$fixture/fail"; then
    printf 'Observer unexpectedly accepted a link-up baseline.\n' >&2
    exit 1
fi
