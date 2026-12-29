class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "Apache-2.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.1/toolkitbox-darwin-arm64"
      sha256 "de8f167d4369d0441b4f01f8e846ade39762ed16772878d62839a1c1bbf57d2d"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.1/toolkitbox-darwin-amd64"
      sha256 "6541d2d9dd94e4d2b4648134fecedfa73b662c08dcf7b026625dbe0e97a9d06d"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.1/toolkitbox-linux-arm64"
      sha256 "8c8b43d47f71b8a7e4b33caaaa9691752759cc5c383b1c01f19025bce45f7a28"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.1/toolkitbox-linux-amd64"
      sha256 "79ab0a1ef79fe0f817df8e031ce4cd3828bd7d7d2d385fe1ff4f6f02685caf88"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
