#!/bin/sh
# Generate the tap formula from the exact artifacts that will be released.
set -eu
tag=${1:?usage: sh scripts/formula.sh vX.Y.Z DIST}
manifest=${2:?missing release folder}/SHA256SUMS
case "$tag" in *[!0-9.v]*) exit 2 ;; esac
printf '%s\n' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'
cat <<RUBY
class Stackrudder < Formula
  desc "Track unfinished coding tasks and verify fixes with failing tests"
  homepage "https://github.com/TheHypnoo/stackrudder"
  version "${tag#v}"
  license "MIT"
RUBY
for os in darwin linux; do
    case "$os" in darwin) echo; echo '  on_macos do' ;; linux) echo; echo '  on_linux do' ;; esac
    for arch in arm64 amd64; do
        name="stackrudder-$os-$arch.tar.gz"
        digest=$(awk -v path="./$name" '$2 == path {print $1}' "$manifest")
        [ "${#digest}" -eq 64 ] && printf '%s\n' "$digest" | grep -Eq '^[0-9a-f]{64}$' || exit 1
        case "$arch" in arm64) echo '    on_arm do' ;; amd64) echo; echo '    on_intel do' ;; esac
        echo "      url \"https://github.com/TheHypnoo/stackrudder/releases/download/$tag/$name\""
        echo "      sha256 \"$digest\""
        echo '    end'
    done
    echo '  end'
done
cat <<'RUBY'

  def install
    bin.install "stackrudder"
  end

  test do
    system bin/"stackrudder", "work", "--help"
  end
end
RUBY
