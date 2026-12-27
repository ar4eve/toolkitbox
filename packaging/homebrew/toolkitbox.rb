class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.3.0/toolkitbox-darwin-arm64"
      sha256 "3994861cdaececd461285b773a45ca33ad9830b34dfcea6e194eeaf5122b86cd"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.3.0/toolkitbox-darwin-amd64"
      sha256 "4a7d22a2ce14c250efa91cb1d55d1ee155206026f09c7162bfa3bb1a446edd58"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.3.0/toolkitbox-linux-arm64"
      sha256 "d0e561259eaabe05474a3e2ab1789c808c6efda5562f412102b9bc650847a89d"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.3.0/toolkitbox-linux-amd64"
      sha256 "adfe217a86bd92daca3ff2f6530d313866aab8b36f5c52e73f03ca79dbbe70a3"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
