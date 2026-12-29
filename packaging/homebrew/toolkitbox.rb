class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "Apache-2.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.0/toolkitbox-darwin-arm64"
      sha256 "615edb912929e86835a1e77a5504e3d9cdda79741680fae9640d69b95023b243"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.0/toolkitbox-darwin-amd64"
      sha256 "112b9c62a460d2af1e4ac51f23b904c97d8407b201c9fdf8ac5943bf736537d9"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.0/toolkitbox-linux-arm64"
      sha256 "87160102b0b68b69868f01d49b715efff57e279a5c7115a57e8f47826e8424b4"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.10.0/toolkitbox-linux-amd64"
      sha256 "e3cb709b9bf1fe15f490f23fed35446c4ae53500de4c7d2ae770832855dc8268"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
