class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.3.1/toolkitbox-darwin-arm64"
      sha256 "fe7837ba05e9f0a4040db333da4d91a9ae0545338cd621b6b7eeb744526ff88c"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.3.1/toolkitbox-darwin-amd64"
      sha256 "e6fc99ab508bb29e00a0e801c9c7920c3ffef73ede9f7a35a5ec9a8009697e88"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.3.1/toolkitbox-linux-arm64"
      sha256 "52c2f96dd6f06c5e3dd393fce33ab8935d5ff4950a89788ecb5ffdd69c4c2a02"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.3.1/toolkitbox-linux-amd64"
      sha256 "6768c7c4934c252ed7f4c63eef4c626ae522d4b17d597ccbc8326d73eb15ba49"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
