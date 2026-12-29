#!/bin/sh
# Run from the extracted release. No network, Go installation or sudo needed.
set -eu
unset CDPATH
case "$0" in */*) cd "${0%/*}" ;; esac
if [ ! -f stackrudder ] || [ -L stackrudder ] || [ ! -f SHA256SUMS ]; then
    echo "Run the installer from an extracted StackRudder release." >&2
    exit 1
fi

IFS= read -r platform < PLATFORM
if [ "$(uname -sm)" != "$platform" ]; then
    echo "This package is for $platform. Download the build for $(uname -sm)." >&2
    exit 1
fi

if command -v sha256sum >/dev/null; then
    actual=$(sha256sum stackrudder)
else
    actual=$(shasum -a 256 stackrudder)
fi
IFS= read -r expected < SHA256SUMS
if [ "$actual" != "$expected" ]; then
    echo "Checksum mismatch. Download the release again." >&2
    exit 1
fi

bin=${HOME:?Set HOME first}/.local/bin
dest=$bin/stackrudder
mkdir -p "$bin"
if [ -L "$dest" ] || [ -e "$dest" ]; then
    if [ ! -L "$dest" ] && [ -f "$dest" ] && [ -x "$dest" ] && cmp -s stackrudder "$dest"; then
        echo "Already installed: $dest"
    else
        echo "Not replacing $dest. Move it aside before installing." >&2
        exit 1
    fi
else
    tmp=$(mktemp "$bin/.stackrudder.XXXXXXXX")
    trap 'rm -f "$tmp"' EXIT
    cp stackrudder "$tmp"
    chmod 755 "$tmp"
    ln "$tmp" "$dest"
    echo "Installed: $dest"
fi
case ":${PATH}:" in
    *:"$bin":*) ;;
    *) echo 'For this shell: export PATH="$HOME/.local/bin:$PATH"' ;;
esac
echo "In a Git project run: stackrudder claude  or  stackrudder codex"
