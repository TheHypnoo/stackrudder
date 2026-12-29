class Stackrudder < Formula
  desc "Track unfinished coding tasks and verify fixes with failing tests"
  homepage "https://github.com/TheHypnoo/stackrudder"
  version "0.1.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-darwin-arm64.tar.gz"
      sha256 "14b37e06d66c6ce5c0d2c768d6e5a11dd420f630ae4cf4cf5c47b8bf2865f7d8"
    end

    on_intel do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-darwin-amd64.tar.gz"
      sha256 "157f48696888dd894b845e919f03f32383bddf21031f7516b99a287e013f060f"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-linux-arm64.tar.gz"
      sha256 "8663d814060f1d534175d59b4fb05b6edc519e4c4b33f6d4a6fb004635941da5"
    end

    on_intel do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-linux-amd64.tar.gz"
      sha256 "47a5d808c6eee3ef2befd27384856cd5c0828f1167825e3fa98063304cb526d0"
    end
  end

  def install
    bin.install "stackrudder"
  end

  test do
    system bin/"stackrudder", "work", "--help"
  end
end
