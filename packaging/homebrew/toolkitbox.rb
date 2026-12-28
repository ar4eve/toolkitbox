class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "Apache-2.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.9.1/toolkitbox-darwin-arm64"
      sha256 "7ace10b84fcf9780365424ebe27f273a37637d7520b7acb222e3f2302f36267a"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.9.1/toolkitbox-darwin-amd64"
      sha256 "f0eb27d862ceafe4b1ba5d69901087eab5da3c53b37632ce641327ec4e63df2f"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.9.1/toolkitbox-linux-arm64"
      sha256 "73cebe7dc28db67832cd4d18213c31377459f91dc305e9b1f762484afd0a5c0f"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.9.1/toolkitbox-linux-amd64"
      sha256 "b13693f724bc3414565b279df03480a0fcbb62446ae4a7b5ec4f2996b42584e6"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
