class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "Apache-2.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.5.0/toolkitbox-darwin-arm64"
      sha256 "75397cb206df5871110c709f6bd85f4a20c643a2a7eb39fc286bcf13c15a45df"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.5.0/toolkitbox-darwin-amd64"
      sha256 "eb72781808795e92a0d6cf3302c4f8c31e424cbb7d8e5903bb54df1220b7bbcb"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.5.0/toolkitbox-linux-arm64"
      sha256 "fae82f5f4b5458876a793b463f5907dcf92ae029bc6aa7a58f1077aa118de139"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.5.0/toolkitbox-linux-amd64"
      sha256 "e3be32089c557ba39e3fd62362ca3af83ede6697ef9936777b9a47b23550cfd0"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
