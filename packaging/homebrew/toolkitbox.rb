class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "Apache-2.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.8.0/toolkitbox-darwin-arm64"
      sha256 "ae219d79fef8b11ff95318dac80549c8fcfa12538ffc2cbbb94da596f9989b07"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.8.0/toolkitbox-darwin-amd64"
      sha256 "43b76b32c64b2711f8e955cb1074086194a6d7bc11830c212a47219e0417c740"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.8.0/toolkitbox-linux-arm64"
      sha256 "d9cc4b69af8a5c52d4b2a000a706649c2be51893b3127a3919a32260563829b1"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.8.0/toolkitbox-linux-amd64"
      sha256 "544030d0b02b79116c34e6c3593a796a5fcd8759c7c906aa8b551ca09f7b251f"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
