#!/bin/sh
# Build the release archives into a new directory. No upload or tagging.
set -eu
unset CDPATH
usage='usage: sh scripts/package.sh NEW_DIRECTORY vX.Y.Z'
out=${1:?$usage}
version=${2:?$usage}
printf '%s\n' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || { echo "$usage" >&2; exit 2; }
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
for os in darwin linux windows; do
    for arch in arm64 amd64; do
        case "$os/$arch" in
            darwin/arm64) platform='Darwin arm64' ;;
            darwin/amd64) platform='Darwin x86_64' ;;
            linux/arm64) platform='Linux aarch64' ;;
            linux/amd64) platform='Linux x86_64' ;;
        esac
        program=stackrudder
        if [ "$os" = windows ]; then program=stackrudder.exe; fi
        name="stackrudder-$os-$arch"
        echo "Building $name"
        dir="$tmp/$name"
        mkdir "$dir"
        GOOS=$os GOARCH=$arch go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -buildid= -X main.version=$version" -o "$dir/$program" ./cmd/stackrudder
        cp LICENSE "$dir/"
        if [ "$os" != windows ]; then # there the user copies the program, without a script
            cp scripts/install.sh "$dir/"
            echo "$platform" > "$dir/PLATFORM"
        fi
        (cd "$dir" && checksum "$program" > SHA256SUMS)
        "$tmp/archive" "$dir" > "$out/$name.tar.gz"
    done
done
(cd "$out" && checksum ./*.tar.gz > SHA256SUMS)
