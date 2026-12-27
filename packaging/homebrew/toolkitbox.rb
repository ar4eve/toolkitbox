class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "Apache-2.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.4.0/toolkitbox-darwin-arm64"
      sha256 "3fe99be8e7bce5f2cf8e5492c4e35c15c8e964153d6ea1ba9e82ed316c279a8e"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.4.0/toolkitbox-darwin-amd64"
      sha256 "a1c27b56005a101a14dd5d1065347d6872f1a565992c7c98fff7217bfe4edf93"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.4.0/toolkitbox-linux-arm64"
      sha256 "5173285387b27fd27680b8179590373988cd4ffa95b61a6cfb6fdea2e99dc5ec"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.4.0/toolkitbox-linux-amd64"
      sha256 "ba8e8201683afd9b3b0f219602384416890ce13a6c3a6f748a2b81cc603a266c"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
