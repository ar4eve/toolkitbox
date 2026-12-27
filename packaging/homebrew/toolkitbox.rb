class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.5/toolkitbox-darwin-arm64"
      sha256 "128fdd9d87c68b5e15d715db3ebc0b6fe67bdf0ee92d33c61b564e023a93a8df"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.5/toolkitbox-darwin-amd64"
      sha256 "b84848e72877b4a48b59308e6d34b0996ee65f932a965c28499bd7f8d2a1ba94"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.5/toolkitbox-linux-arm64"
      sha256 "b19b3daf36ddd5f9d25fed97ae81af7c88b0bff4b6d13a1b610e1c91c821b56e"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.5/toolkitbox-linux-amd64"
      sha256 "99a3b315a77e66f3da0d93b6a58f11bc81abe814f1f3ef18e632bf36faf91270"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
