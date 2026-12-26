class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.2/toolkitbox-darwin-arm64"
      sha256 "91fda2b683916f4d4573e0e4f8451f18ff1d92c8b72e93cc505010dfddc55e23"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.2/toolkitbox-darwin-amd64"
      sha256 "70cd699cf485d1d005b11e58fc6987a54437bf1618a7285225747f2ccb0f8349"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.2/toolkitbox-linux-arm64"
      sha256 "77e5dfcc6a994f1f1a55d9e77fa0cc3c9fc49cf20d39b426119db26eeb11b1ff"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.2/toolkitbox-linux-amd64"
      sha256 "92f503c9ca0a3081ddd63d48d95743ca89559f5cb3e9e086010584369885a50d"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
