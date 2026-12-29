class Stackrudder < Formula
  desc "Track unfinished coding tasks and verify fixes with failing tests"
  homepage "https://github.com/TheHypnoo/stackrudder"
  version "0.1.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-darwin-arm64.tar.gz"
      sha256 "594e445c13c5ca34a16ba012d1ea6ec682273f10a7c8f8c3a3bb1f1cfb74c35b"
    end

    on_intel do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-darwin-amd64.tar.gz"
      sha256 "08eaf9b6ff8106dcc7ac2254e2148dda77a91cc7d9ae4e4739e422ec23f68199"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-linux-arm64.tar.gz"
      sha256 "e516120aaeb963eb905abfcb75bd436c46d6809ef6324e7eda9bd2c16a63f504"
    end

    on_intel do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-linux-amd64.tar.gz"
      sha256 "267214bafe2aa49cf6d0a2481fef2e3057514c3722e2be44eb65ee5fd015bb2a"
    end
  end

  def install
    bin.install "stackrudder"
  end

  test do
    system bin/"stackrudder", "work", "--help"
  end
end
