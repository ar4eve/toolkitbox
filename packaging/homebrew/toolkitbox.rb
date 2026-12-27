class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "Apache-2.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.6.0/toolkitbox-darwin-arm64"
      sha256 "ce63f6e568eb4cb651d3bc92b343171a1d53858f04fd9da5c17bc0bfba010cd4"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.6.0/toolkitbox-darwin-amd64"
      sha256 "95f6b1c9caf5248b99d4e0cb8c897cf4075571ee41ba6c151dc101bf06defcc5"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.6.0/toolkitbox-linux-arm64"
      sha256 "7ffc006c617597dea51433e23dcf45e0b77be0b77bd3d18ce4a793393222f62c"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.6.0/toolkitbox-linux-amd64"
      sha256 "19c608738d9d4d2158577ebc79cf1f5e96260b1e214edfcb08387b0901d8c95b"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
