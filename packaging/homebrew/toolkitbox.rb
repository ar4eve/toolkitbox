class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.3/toolkitbox-darwin-arm64"
      sha256 "ed8a0b9d7d2d54f0c8096a46bc254f7e7d02df3d5e25dd6686ca288c7c23edd2"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.3/toolkitbox-darwin-amd64"
      sha256 "dbe81fb0b8f682f56f709b829274d04373e2f6dc639a0a45fcb270792982e30e"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.3/toolkitbox-linux-arm64"
      sha256 "39d3f174185e546200f3baaf6bc08e299c636ccfb208647257dd865bad1c9e4f"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.3/toolkitbox-linux-amd64"
      sha256 "ae4ee225190de23c956425f54ec6328ac244c23b22abe169892d6e22211b69a5"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
