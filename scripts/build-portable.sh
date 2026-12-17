#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "$0")/.."
channel=preview
if [[ ${1:-} == --release ]]; then
    channel=release
    shift
fi
if (( $# > 1 )) || [[ ${1:-} == --* ]]; then
    printf 'Usage: %s [--release] [output-directory]\n' "$0" >&2
    exit 2
fi
default=dist/ssh-any-portable
[[ $channel != release ]] || default=dist/SSH-Any-Phase2
output="$(realpath -m "${1:-$default}")"
if [[ -e "$output" ]]; then
    printf 'Refusing to overwrite: %s\n' "$output" >&2
    exit 1
fi
mkdir -p -- "$(dirname -- "$output")"
stage="$(mktemp -d "$(dirname -- "$output")/.ssh-any-build.XXXXXXXX")"
trap 'rm -rf -- "$stage"' EXIT
mkdir -p -- "$stage"/{init-keys,controller,docs,usb/{Windows-x64,Linux-x64,Linux-arm64,resources/{keys,licenses}}}

build_platform() {
    local os=$1 arch=$2 name=$3 suffix=$4
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -buildvcs=false -o "$stage/init-keys/init-$name$suffix" ./cmd/sshany-init
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -buildvcs=false -o "$stage/controller/sshany-connect-$name$suffix" ./cmd/sshany-connect
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -buildvcs=false -o "$stage/usb/$name/ssh-any$suffix" ./cmd/sshany-portable
}
build_platform windows amd64 Windows-x64 .exe
build_platform linux amd64 Linux-x64 ''
build_platform linux arm64 Linux-arm64 ''
install -m 644 usb/resources/keys/README.txt "$stage/usb/resources/keys/README.txt"
install -m 644 docs/portable-tests.md "$stage/docs/portable-tests.md"
if [[ $channel == release ]]; then
    install -m 644 media/portable/INSTALL.md "$stage/INSTALL.md"
    for file in Setup.cmd usb/Start.cmd; do
        sed 's/\r*$/\r/' "media/portable/$file" > "$stage/$file"
    done
    for file in setup.sh usb/start.sh; do
        install -m 755 "media/portable/$file" "$stage/$file"
    done
    # Keep the offline landing page independent of repository-only build and release notes.
    sed -e '/^## 从源码构建/,$d' -e 's/ · \[早期双盘交付记录\].*$//' README.md > "$stage/README.md"
    chmod 644 "$stage/README.md"
    install -m 644 docs/quickstart.md "$stage/docs/quickstart.md"
    install -m 644 docs/phase2-compatibility.md "$stage/docs/phase2-compatibility.md"
else
    install -m 644 docs/portable-preview.md "$stage/README.md"
fi
install -m 644 SKILL.md "$stage/SKILL.md"
for module in golang.org/x/crypto golang.org/x/sys; do
    dir=$(go list -m -f '{{.Dir}}' "$module")
    install -m 644 "$dir/LICENSE" "$stage/usb/resources/licenses/${module##*/}-LICENSE.txt"
    install -m 644 "$dir/PATENTS" "$stage/usb/resources/licenses/${module##*/}-PATENTS.txt"
done
goroot=$(go env GOROOT)
if [[ -f "$goroot/LICENSE" ]]; then
    install -m 644 "$goroot/LICENSE" "$stage/usb/resources/licenses/Go-LICENSE.txt"
    install -m 644 "$goroot/PATENTS" "$stage/usb/resources/licenses/Go-PATENTS.txt"
else
    series=$(go env GOVERSION | sed -E 's/^go([0-9]+\.[0-9]+).*/\1/')
    install -m 644 "$goroot/../../share/doc/golang-$series-src/copyright" "$stage/usb/resources/licenses/Go-copyright.txt"
fi
(
    cd -- "$stage"
    find . -type f ! -path './SHA256SUMS' -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS
    sha256sum -c SHA256SUMS
)
mv -T --no-clobber -- "$stage" "$output"
[[ ! -e "$stage" ]]
printf 'Built portable %s: %s\n' "$channel" "$output"
