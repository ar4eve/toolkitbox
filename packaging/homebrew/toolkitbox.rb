class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "Apache-2.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.8.1/toolkitbox-darwin-arm64"
      sha256 "5417addc5e2486a96cb919ea0209f65bfcfb97089a76bfa22df38c2aeb7916f4"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.8.1/toolkitbox-darwin-amd64"
      sha256 "bb66d24a52484a840709ba1f932e82123833f3d9d4f8ad9e7f226fb486be229e"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.8.1/toolkitbox-linux-arm64"
      sha256 "988ed21ed20f5ba2d5b1566010edf250836e3591b6c37606b920b363245759b3"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.8.1/toolkitbox-linux-amd64"
      sha256 "3c99e762585b99549280a9a74be470ad5f0fd105748c895bb22f55fb113a339e"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
