#!/bin/sh
# Public releases only. For private repositories, use an authenticated download.
set -eu
unset CDPATH
case "$#:${1-}" in
    0:|1:--update) ;;
    *) echo "Usage: sh get.sh [--update]" >&2; exit 2 ;;
esac
case "$(uname -sm)" in
    "Linux x86_64") name=stackrudder-linux-amd64 ;;
    "Linux aarch64") name=stackrudder-linux-arm64 ;;
    "Darwin arm64") name=stackrudder-darwin-arm64 ;;
    "Darwin x86_64") name=stackrudder-darwin-amd64 ;;
    *) echo "Unsupported platform: $(uname -sm)" >&2; exit 1 ;;
esac
base=https://github.com/TheHypnoo/stackrudder/releases/latest/download
temp=$(mktemp -d)
temp=$(cd "$temp" && pwd)
trap 'rm -rf "$temp"' EXIT
cd "$temp"
fetch() {
    curl -q --proto '=https' --proto-redir '=https' -fsSL "$base/$1" > "$1"
}
fetch SHA256SUMS
fetch "$name.tar.gz"
awk -v path="./$name.tar.gz" '$2 == path && NF == 2 {print $1 "  " path}' SHA256SUMS > expected
if command -v sha256sum >/dev/null; then
    sha256sum -c expected
else
    shasum -a 256 -c expected
fi
tar -xzf "$name.tar.gz"
/bin/sh "$name/install.sh" "$@"
