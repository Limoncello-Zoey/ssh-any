#!/usr/bin/env bash
set -eu
test "$1" = -run-id
if [[ $TEST_WIRED_LINK == down ]]; then
    condition=waiting_for_link
else
    condition=ipv4_present
fi
printf '{"run_id":"%s","type":"initial","interfaces":[{"link":"%s","condition":"%s"}]}\n' "$2" "$TEST_WIRED_LINK" "$condition"
printf '{"run_id":"%s","type":"interface_change","at":"2026-12-14T00:00:01Z","elapsed_ms":1000,"interfaces":[{"link":"up","condition":"waiting_for_address"}]}\n' "$2"
