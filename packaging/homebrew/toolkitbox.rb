class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "Apache-2.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.8.2/toolkitbox-darwin-arm64"
      sha256 "aa223615d75c34e72c20824d04f04d7a46cebab77129ed2e6b8e12d5b19194a9"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.8.2/toolkitbox-darwin-amd64"
      sha256 "e4487de81ffcbdfe1a18d0124f9c86a9c1b3faaf6b0de08e50d44a9f7f7533e1"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.8.2/toolkitbox-linux-arm64"
      sha256 "ebacdf92ebe7c14032cb48e9ef6a31d83e8a7104bd7166657c86d824715cb476"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.8.2/toolkitbox-linux-amd64"
      sha256 "ed91e5cabc84c723df858160b82abc6f71772d9325250f21414e4c01dbb6ee74"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
