#!/usr/bin/env bash
set -euo pipefail
kit=$(realpath "$1")
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
src="$work/Extracted kit"
cp -r "$kit" "$src"
mkdir "$work/user" "$work/other"
setup() {
    env HOME="$work/user" CODEX_HOME="$work/custom Codex" sh "$src/setup.sh"
}
if sh "$src/usb/start.sh" </dev/null; then exit 1; fi
setup > "$work/first"
setup > "$work/repeat"
cmp "$work/first" "$work/repeat"
cp -r "$src/usb" "$work/USB copy"
if env HOME="$work/other" CODEX_HOME="$work/other/codex" sh "$src/setup.sh"; then exit 1; fi
cmp "$src/usb/resources/keys/operator.pub" "$work/USB copy/resources/keys/operator.pub"
skill="$work/custom Codex/skills/ssh-any"
cmp "$src/SKILL.md" "$skill/SKILL.md"
echo 'local edit' >> "$skill/SKILL.md"
if setup; then exit 1; fi
grep -q 'local edit' "$skill/SKILL.md"
mv "$src" "$work/moved"
env HOME="$work/user" "$skill/controller/sshany-connect-Linux-x64" status | grep -q '"Connected":false'
printf 'no\n' | sh "$work/USB copy/start.sh" > "$work/host"
grep -Fxf <(grep '^Operator:' "$work/first") "$work/host"
grep -F 'Not authorized' "$work/host"
test "$(find "$work/USB copy/resources/keys" -type f | wc -l)" = 2
