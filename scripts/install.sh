#!/bin/sh
# Install a verified local release, without a network connection or sudo.
set -eu
unset CDPATH
case "$#:${1-}" in
    0:|1:--update) ;;
    *) echo "Usage: sh install.sh [--update]" >&2; exit 2 ;;
esac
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

digest() {
    if command -v sha256sum >/dev/null; then
        line=$(sha256sum < "$1") || return 1
    else
        line=$(shasum -a 256 < "$1") || return 1
    fi
    printf '%s\n' "${line%% *}"
}
actual=$(digest stackrudder)
IFS= read -r expected < SHA256SUMS
if [ "$actual  stackrudder" != "$expected" ]; then
    echo "Checksum mismatch. Download the release again." >&2
    exit 1
fi

bin=${HOME:?Set HOME first}/.local/bin
dest=$bin/stackrudder
receipt=$bin/.stackrudder.sha256
mkdir -p "$bin"
refuse() {
    echo "Not replacing $1. Move it aside before installing." >&2
    exit 1
}
[ ! -L "$dest" ] || refuse "$dest"
[ ! -L "$receipt" ] || refuse "$receipt"
if [ -e "$receipt" ] && [ ! -f "$receipt" ]; then refuse "$receipt"; fi
replace=no
if [ -e "$dest" ]; then
    [ -f "$dest" ] && [ -x "$dest" ] || refuse "$dest"
    if cmp -s stackrudder "$dest"; then
        echo "Already installed: $dest"
        exit 0
    fi
    [ "${1-}" = --update ] && [ -f "$receipt" ] || refuse "$dest"
    IFS= read -r prior < "$receipt"
    [ "$(digest "$dest")" = "$prior" ] || refuse "$dest"
    replace=yes
elif [ -e "$receipt" ]; then
    refuse "$receipt"
fi

stage=$(mktemp -d "$bin/.stackrudder.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
cp stackrudder "$stage/bin"
[ "$(digest "$stage/bin")" = "$actual" ] || exit 1
chmod 755 "$stage/bin"
printf '%s\n' "$actual" > "$stage/receipt"
if [ "$replace" = yes ]; then
    mv -f "$stage/bin" "$dest"
    mv -f "$stage/receipt" "$receipt"
else
    ln "$stage/bin" "$dest"
    ln "$stage/receipt" "$receipt"
fi
echo "Installed: $dest"
case ":${PATH}:" in
    *:"$bin":*) ;;
    *) echo 'For this shell: export PATH="$HOME/.local/bin:$PATH"' ;;
esac
echo "In a Git project run: stackrudder claude, stackrudder codex or stackrudder opencode"
