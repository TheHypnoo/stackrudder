#!/bin/sh
# Build the four release archives into a new directory. No upload or tagging.
set -eu
unset CDPATH
out=${1:?usage: sh scripts/package.sh NEW_DIRECTORY}
mkdir "$out"
out=$(cd "$out" && pwd)
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export CGO_ENABLED=0
go build -mod=readonly -buildvcs=false -o "$tmp/archive" ./scripts/archive.go
checksum() {
    if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi
}
for os in darwin linux; do
    for arch in arm64 amd64; do
        case "$os/$arch" in
            darwin/arm64) platform='Darwin arm64' ;;
            darwin/amd64) platform='Darwin x86_64' ;;
            linux/arm64) platform='Linux aarch64' ;;
            linux/amd64) platform='Linux x86_64' ;;
        esac
        name="stackrudder-$os-$arch"
        echo "Building $name"
        dir="$tmp/$name"
        mkdir "$dir"
        GOOS=$os GOARCH=$arch go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -buildid=" -o "$dir/stackrudder" ./cmd/stackrudder
        cp LICENSE scripts/install.sh "$dir/"
        echo "$platform" > "$dir/PLATFORM"
        (cd "$dir" && checksum stackrudder > SHA256SUMS)
        "$tmp/archive" "$dir" > "$out/$name.tar.gz"
    done
done
(cd "$out" && checksum ./*.tar.gz > SHA256SUMS)
