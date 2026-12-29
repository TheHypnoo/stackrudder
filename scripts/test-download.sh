#!/bin/sh
# Simulate a public release server with a local curl stand-in.
set -eu
unset CDPATH
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HOME="$tmp/home" PATH="$tmp:$PATH" ASSETS="$tmp/assets"
mkdir -p "$ASSETS" "$HOME"
case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
esac
os=$(uname -s | tr '[:upper:]' '[:lower:]')
name=stackrudder-$os-$arch
mkdir "$tmp/$name"
printf '#!/bin/sh\necho demo\n' > "$tmp/$name/stackrudder"
cp scripts/install.sh "$tmp/$name/"
checksum() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi; }
(cd "$tmp/$name"; uname -sm > PLATFORM; checksum stackrudder > SHA256SUMS)
tar -czf "$ASSETS/$name.tar.gz" -C "$tmp" "$name"
(cd "$ASSETS"; checksum "./$name.tar.gz" > SHA256SUMS)
cat > "$tmp/curl" <<'STUB'
#!/bin/sh
set -eu
for url; do :; done
case "$url" in
    https://github.com/TheHypnoo/stackrudder/releases/latest/download/*) cat "$ASSETS/${url##*/}" ;;
    *) exit 2 ;;
esac
STUB
chmod +x "$tmp/curl"
sh scripts/get.sh
[ "$("$HOME/.local/bin/stackrudder")" = demo ]
sh scripts/get.sh --update
echo damaged >> "$ASSETS/$name.tar.gz"
if sh scripts/get.sh --update 2>/dev/null; then exit 1; fi
[ "$("$HOME/.local/bin/stackrudder")" = demo ]
