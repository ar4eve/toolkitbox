class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "Apache-2.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.9.0/toolkitbox-darwin-arm64"
      sha256 "a636dcb4e7649a645fb70bfe6bf4835698d95926304463b90df1c04173e7f072"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.9.0/toolkitbox-darwin-amd64"
      sha256 "2e03a02edc5d5327955b9c23ee8c049ae00f1f97de09c18bbf1d907dd145ec8f"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.9.0/toolkitbox-linux-arm64"
      sha256 "ca072ca9491c135d72c62a2e20197e3b8fa194e70ba04d7f856c9e1370aa40ac"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.9.0/toolkitbox-linux-amd64"
      sha256 "32beb295d3b58902d8ebbb686bb9d203d9eb9ab377698b7a6a54e957d278be4a"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
