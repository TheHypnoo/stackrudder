class Stackrudder < Formula
  desc "Track unfinished coding tasks and verify fixes with failing tests"
  homepage "https://github.com/TheHypnoo/stackrudder"
  version "0.2.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.2.0/stackrudder-darwin-arm64.tar.gz"
      sha256 "90306a7820710f38d6658e9df4ea14f0729ae16f26c515b92dfa4f00939f648e"
    end

    on_intel do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.2.0/stackrudder-darwin-amd64.tar.gz"
      sha256 "62617346ef3dd480c4ce3e8408efa10912454cc24e286d739158e2c4683f26e4"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.2.0/stackrudder-linux-arm64.tar.gz"
      sha256 "10fe7429da90995b78883d45026f398fbb048fbfd40de41e4e969ccb4bffbc51"
    end

    on_intel do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.2.0/stackrudder-linux-amd64.tar.gz"
      sha256 "ee6ccb976714ead6fd73e57648fe0e7a274abb3efae657b0f04ed87653d7ae54"
    end
  end

  def install
    bin.install "stackrudder"
  end

  test do
    system bin/"stackrudder", "work", "--help"
  end
end
