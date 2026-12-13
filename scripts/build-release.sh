#!/bin/sh
set -eu
export LC_ALL=C CGO_ENABLED=0 GOTOOLCHAIN=local

usage() {
    printf 'Usage: sh %s NEW_RELEASE_DIRECTORY\n' "$0" >&2
    exit 2
}

[ "$#" -eq 1 ] || usage
output=$1
case "$output" in
    /*) ;;
    *) output="$PWD/$output" ;;
esac
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

goroot=$(go env GOROOT)
go_license_dir=
if [ -r "$goroot/LICENSE" ] && [ -r "$goroot/PATENTS" ]; then
    go_license_dir=$goroot
else
    go_series=$(go env GOVERSION | sed -n 's/^go\([0-9]*\.[0-9]*\).*/\1/p')
    go_copyright="$goroot/../../share/doc/golang-$go_series-src/copyright"
    [ -r "$go_copyright" ] || { printf 'Cannot locate Go runtime license files\n' >&2; exit 1; }
fi

[ ! -e "$output" ] || { printf 'Refusing to overwrite: %s\n' "$output" >&2; exit 1; }
mkdir -p -- "$(dirname -- "$output")"
mkdir -- "$output"
mkdir -p -- "$output/resources/bin" "$output/resources/config" "$output/resources/keys" "$output/resources/licenses"

build() {
    GOOS=$1 GOARCH=$2 go build -trimpath -buildvcs=false -o "$output/$3" "$4"
}

for arch in amd64 arm64; do
    build linux "$arch" "resources/bin/sshany-node-linux-$arch" ./cmd/sshany-node
    build linux "$arch" "resources/bin/sshany-net-linux-$arch" ./cmd/sshany-net
    build linux "$arch" "resources/bin/sshany-control-linux-$arch" ./cmd/sshany-control
done
build windows amd64 '启动-Windows-x64.exe' ./cmd/sshany-node
build windows amd64 'resources/bin/sshany-net-windows-x64.exe' ./cmd/sshany-net
build windows amd64 'resources/bin/sshany-control-windows-x64.exe' ./cmd/sshany-control

for module in golang.org/x/crypto golang.org/x/sys; do
    dir=$(go list -m -f '{{.Dir}}' "$module")
    name=${module##*/}
    install -m 644 "$dir/LICENSE" "$output/resources/licenses/$name-LICENSE.txt"
    install -m 644 "$dir/PATENTS" "$output/resources/licenses/$name-PATENTS.txt"
done

install -m 755 media/launch-linux-x64.sh "$output/启动-Linux-x64.sh"
install -m 755 media/launch-linux-arm64.sh "$output/启动-Linux-ARM64.sh"
install -m 644 media/README.txt "$output/README.txt"
install -m 644 media/使用说明.md "$output/使用说明.md"
install -m 644 media/COMPATIBILITY.md "$output/COMPATIBILITY.md"
acceptance="$output/resources/acceptance"
mkdir -p -- "$acceptance"
for doc in release-audit network-tests media-tests skill-tests command-tests transfer-tests recovery-tests system-ssh-tests; do
    install -m 644 "docs/$doc.md" "$acceptance/$doc.md"
done
skill="$output/resources/skill/ssh-any"
mkdir -p -- "$skill/references" "$skill/scripts"
install -m 644 host_skill/ssh-any/SKILL.md "$skill/SKILL.md"
install -m 644 host_skill/ssh-any/references/controller.md "$skill/references/controller.md"
install -m 644 host_skill/ssh-any/scripts/handover.mjs "$skill/scripts/handover.mjs"
if [ -n "$go_license_dir" ]; then
    install -m 644 "$go_license_dir/LICENSE" "$output/resources/licenses/Go-LICENSE.txt"
    install -m 644 "$go_license_dir/PATENTS" "$output/resources/licenses/Go-PATENTS.txt"
else
    install -m 644 "$go_copyright" "$output/resources/licenses/Go-copyright.txt"
fi

cd "$output"
find . -type f ! -name SHA256SUMS -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS
sha256sum -c SHA256SUMS
