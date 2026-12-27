class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.4/toolkitbox-darwin-arm64"
      sha256 "dfa1aaebab220d604a89dc74d5464021625a3ea3029c7e37309609eefb6beade"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.4/toolkitbox-darwin-amd64"
      sha256 "5da6545e0ef50b28b2fa1bd33fedc4498674d5a9b00e0214bbd01bb0d6515afd"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.4/toolkitbox-linux-arm64"
      sha256 "da93b3e76ff92f0c77c71608e92d546449fa27b84f07fc49afc5ba886a490c26"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.4/toolkitbox-linux-amd64"
      sha256 "e184056f5c2c0d7b4f93e6352d9ae4a7894dd3285e4881d38a2de5970e1fee2b"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
