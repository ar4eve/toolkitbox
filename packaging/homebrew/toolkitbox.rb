class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.1/toolkitbox-darwin-arm64"
      sha256 "1ef9509451019c77f13562ab426cfd02929ff69e2a9375fc3dbfc6af90fa1d98"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.1/toolkitbox-darwin-amd64"
      sha256 "99634a9fdda44ac82f949cd94495649a9ed7a6738eb92bd2ffa14c1c8e58b07d"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.1/toolkitbox-linux-arm64"
      sha256 "f4ad2f352877b745ffa8c17454eeaab21ff94348d55c5ce24e61e9792ea56e40"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.2.1/toolkitbox-linux-amd64"
      sha256 "fc74ea87dad14dc4858903b7da42698782d50c105ef5fef920ab686b9212f53d"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
