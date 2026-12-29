class Stackrudder < Formula
  desc "Track unfinished coding tasks and verify fixes with failing tests"
  homepage "https://github.com/TheHypnoo/stackrudder"
  version "0.1.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-darwin-arm64.tar.gz"
      sha256 "937d80d4b6fc765a66c9d494e73fa7b3909d95db3e77e15eba329e9d15ca222b"
    end

    on_intel do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-darwin-amd64.tar.gz"
      sha256 "eb6271ae8869595a9cb2ca5fe7582085824b922333f8f9294966db502dfd3f37"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-linux-arm64.tar.gz"
      sha256 "f0431d1cda5e65e3d0c60e1bad63d16747019cdd58aae9a18812c4db32680c7d"
    end

    on_intel do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-linux-amd64.tar.gz"
      sha256 "df65ba4a56ce73e23f068b7385ff1360d39b93b427b4cf36a2c301968a8b1082"
    end
  end

  def install
    bin.install "stackrudder"
  end

  test do
    system bin/"stackrudder", "work", "--help"
  end
end
