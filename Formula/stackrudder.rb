class Stackrudder < Formula
  desc "Track unfinished coding tasks and verify fixes with failing tests"
  homepage "https://github.com/TheHypnoo/stackrudder"
  version "0.1.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-darwin-arm64.tar.gz"
      sha256 "8b7a22724f7e8323623930373e72a1ee92eb2aef88d9503806ca75097ee245af"
    end

    on_intel do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-darwin-amd64.tar.gz"
      sha256 "08b72e8e0538f97e30912a5f32cd1aadb70fbcd4e22ec0c07cecffa2c7577bbc"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-linux-arm64.tar.gz"
      sha256 "54ee113ae3e8117199d564e79a014ee19b6722bf204c9ab72b9c4610647e64a7"
    end

    on_intel do
      url "https://github.com/TheHypnoo/stackrudder/releases/download/v0.1.0/stackrudder-linux-amd64.tar.gz"
      sha256 "dd2413674bd71d2c90a72a0f57508618b98505640244d825f7b29e2b290b97c3"
    end
  end

  def install
    bin.install "stackrudder"
  end

  test do
    system bin/"stackrudder", "work", "--help"
  end
end
