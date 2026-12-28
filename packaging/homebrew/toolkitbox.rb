class Toolkitbox < Formula
  desc "Terminal dashboard for MCP servers, skills, and agents across 26 AI coding tools"
  homepage "https://github.com/ar4eve/toolkitbox"
  license "Apache-2.0"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.7.0/toolkitbox-darwin-arm64"
      sha256 "c870bdcc6046a15e5bfc216112bc3211da5050ac5ce7346b034d31e1cbd9da0c"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.7.0/toolkitbox-darwin-amd64"
      sha256 "43aa97e302974e84ad95d213ac01e644fd8970d161fe84b3f993db1bb7ab42eb"
    end
  end

  on_linux do
    if Hardware::CPU.arm? && Hardware::CPU.is_64_bit?
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.7.0/toolkitbox-linux-arm64"
      sha256 "90fa068f6461c0592abbff4304be420fd405116de4bb5a4e694e536b81f6838f"
    else
      url "https://github.com/ar4eve/toolkitbox/releases/download/v0.7.0/toolkitbox-linux-amd64"
      sha256 "1da022ab864a943e2fb3c8ba6004b6834ea567b85af6bad029f84cbc5731fde5"
    end
  end

  def install
    bin.install Dir["toolkitbox-*"].first => "toolkitbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/toolkitbox --version")
  end
end
