#!/bin/sh
# Exercise the packaged installer with an empty HOME and no Go on PATH.
set -eu
unset CDPATH
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
tmp=$(cd "$tmp" && pwd)
mkdir "$tmp/clean home" "$tmp/tools"
for tool in uname mkdir mktemp cp mv ln rm chmod cmp shasum sha256sum; do
    if path=$(command -v "$tool"); then ln -s "$path" "$tmp/tools/$tool"; fi
done
export HOME="$tmp/clean home" PATH="$tmp/tools"
if command -v go >/dev/null; then exit 1; fi
cp scripts/install.sh "$tmp/install.sh"
cd "$tmp"
printf '#!/bin/sh\necho "installed"\n' > stackrudder
if command -v sha256sum >/dev/null; then
    sha256sum stackrudder > SHA256SUMS
else
    shasum -a 256 stackrudder > SHA256SUMS
fi
saved=$HOME/.local/bin/stackrudder
cp stackrudder original
echo unsupported > PLATFORM
if /bin/sh install.sh 2>/dev/null || [ -e "$saved" ]; then exit 1; fi
uname -sm > PLATFORM
echo damaged >> stackrudder
if /bin/sh ./install.sh 2>/dev/null || [ -e "$saved" ]; then exit 1; fi
cp original stackrudder
/bin/sh install.sh
[ "$("$saved")" = installed ]
/bin/sh ./install.sh
printf 'mine\n' > "$saved"
if /bin/sh ./install.sh 2>/dev/null; then exit 1; fi
printf 'mine\n' > expected
cmp "$saved" expected
rm "$saved"
ln -s "$tmp/other" "$saved"
if /bin/sh ./install.sh 2>/dev/null || [ -e "$tmp/other" ]; then exit 1; fi

# A relative invocation must use the package beside the selected script,
# not a same-named package that the user's shell can find elsewhere.
mkdir -p current/package older/package
cp install.sh PLATFORM SHA256SUMS current/package/
cp install.sh PLATFORM older/package/
cp original current/package/stackrudder
printf 'older download\n' > older/package/stackrudder
(
    cd older/package
    if command -v sha256sum >/dev/null; then
        sha256sum stackrudder > SHA256SUMS
    else
        shasum -a 256 stackrudder > SHA256SUMS
    fi
)
cd current
HOME="$tmp/new user" CDPATH="$tmp/older" /bin/sh package/install.sh
cmp "$tmp/new user/.local/bin/stackrudder" package/stackrudder

# Updates only replace an unchanged binary from a previous installation.
cd "$tmp"
export HOME="$tmp/update"
cp original stackrudder
/bin/sh install.sh
printf '#!/bin/sh\necho updated\n' > stackrudder
if command -v sha256sum >/dev/null; then
    sha256sum stackrudder > SHA256SUMS
else
    shasum -a 256 stackrudder > SHA256SUMS
fi
/bin/sh install.sh --update
[ "$("$HOME/.local/bin/stackrudder")" = updated ]
printf 'modified\n' > "$HOME/.local/bin/stackrudder"
if /bin/sh install.sh --update 2>/dev/null; then exit 1; fi
printf 'modified\n' > expected
cmp "$HOME/.local/bin/stackrudder" expected

# A failed digest must never match an empty receipt. A privileged test
# runner may be able to read an execute-only file, so also check the exit.
dest=$HOME/.local/bin/stackrudder
printf '\n' > "$HOME/.local/bin/.stackrudder.sha256"
chmod 111 "$dest"
if /bin/sh install.sh --update 2>/dev/null; then
    echo "Accepted an unreadable or modified binary and blank receipt" >&2
    exit 1
fi
chmod 700 "$dest"
cmp "$dest" expected
