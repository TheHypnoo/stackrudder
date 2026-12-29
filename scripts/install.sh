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

valid_sum() {
    [ "${#1}" -eq 64 ] || return 1
    case "$1" in *[!0-9a-f]*) return 1 ;; esac
}
digest() {
    if command -v sha256sum >/dev/null; then
        line=$(sha256sum < "$1") || return 1
    else
        line=$(shasum -a 256 < "$1") || return 1
    fi
    sum=${line%% *}
    valid_sum "$sum" || return 1
    printf '%s\n' "$sum"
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
    IFS=' ' read -r prior pending < "$receipt" || refuse "$receipt"
    valid_sum "$prior" || refuse "$receipt"
    if [ -n "$pending" ]; then valid_sum "$pending" || refuse "$receipt"; fi
    installed=$(digest "$dest") || refuse "$dest"
    [ "$installed" = "$prior" ] || [ "$installed" = "$pending" ] || refuse "$dest"
    replace=yes
elif [ -e "$receipt" ]; then
    refuse "$receipt"
fi

stage=$(mktemp -d "$bin/.stackrudder.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
cp stackrudder "$stage/bin"
staged=$(digest "$stage/bin") || exit 1
[ "$staged" = "$actual" ] || exit 1
chmod 755 "$stage/bin"
printf '%s\n' "$actual" > "$stage/receipt"
if [ "$replace" = yes ]; then
    # Either binary can be in place if interrupted between the renames.
    # Record both verified digests first, then narrow to the new one.
    printf '%s %s\n' "$installed" "$actual" > "$stage/pending"
    mv -f "$stage/pending" "$receipt"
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
