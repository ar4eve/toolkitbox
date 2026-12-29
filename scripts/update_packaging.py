#!/usr/bin/env python3
"""Update release packaging manifests from a release checksums.txt.

Updates Homebrew, Scoop, WinGet, AUR, and Nix flake packaging metadata.

Usage: python3 scripts/update_packaging.py VERSION checksums.txt [ROOT]
"""
import base64
import json
import re
import sys
from pathlib import Path

WINGET_VERSION = "1.28.0"
WINGET_PACKAGE = "Ar4eve.Toolkitbox"


def load_checksums(path):
    hashes = {}
    for line in Path(path).read_text().splitlines():
        parts = line.strip().split()
        if len(parts) >= 2:
            name = parts[1].lstrip("*")
            hashes[name] = parts[0]
    return hashes


def require_hash(hashes, asset):
    value = hashes.get(asset)
    if not value:
        raise SystemExit(f"missing checksum for {asset}")
    return value


def update_formula(path, version, hashes):
    text = Path(path).read_text()
    text = re.sub(r"/releases/download/v[^/]+/", f"/releases/download/v{version}/", text)
    lines = text.splitlines()
    asset = None
    changed = []
    for i, line in enumerate(lines):
        m = re.search(r"/releases/download/v[^/]+/(toolkitbox-[A-Za-z0-9._-]+)", line)
        if m:
            asset = m.group(1)
            continue
        if asset and re.search(r'^\s*sha256 "[0-9a-f]{64}"', line):
            h = require_hash(hashes, asset)
            lines[i] = re.sub(r'"[-0-9a-f]{64}"', f'"{h}"', line)
            changed.append((asset, h))
            asset = None
    if not changed:
        raise SystemExit(f"no formula assets found in {path}")
    Path(path).write_text("\n".join(lines) + "\n")


def update_scoop(path, version, hashes):
    data = json.loads(Path(path).read_text())
    data["version"] = version
    mapping = {"64bit": "toolkitbox-windows-amd64.exe", "arm64": "toolkitbox-windows-arm64.exe"}
    for arch, asset in mapping.items():
        entry = data["architecture"][arch]
        entry["url"] = re.sub(r"/releases/download/v[^/]+/", f"/releases/download/v{version}/", entry["url"])
        entry["hash"] = require_hash(hashes, asset)
        if "autoupdate" in data:
            au = data["autoupdate"]["architecture"][arch]
            au["url"] = re.sub(r"/releases/download/v[^/]+/", f"/releases/download/v{version}/", au["url"])
    Path(path).write_text(json.dumps(data, indent=2) + "\n")


def winget_version_yaml(version):
    return f'''# yaml-language-server: $schema=https://aka.ms/winget-manifest.version.{WINGET_VERSION}.schema.json
PackageIdentifier: {WINGET_PACKAGE}
PackageVersion: {version}
DefaultLocale: en-US
ManifestType: version
ManifestVersion: {WINGET_VERSION}
'''


def winget_locale_yaml(version):
    return f'''# yaml-language-server: $schema=https://aka.ms/winget-manifest.defaultLocale.{WINGET_VERSION}.schema.json
PackageIdentifier: {WINGET_PACKAGE}
PackageVersion: {version}
PackageLocale: en-US
Publisher: Ar4eve
PublisherUrl: https://github.com/ar4eve
PublisherSupportUrl: https://github.com/ar4eve/toolkitbox/issues
PrivacyUrl: https://ar4eve.github.io/toolkitbox/privacy.html
Author: Ambar Agrawal
PackageName: Toolkitbox
PackageUrl: https://ar4eve.github.io/toolkitbox/
License: Apache-2.0
LicenseUrl: https://github.com/ar4eve/toolkitbox/blob/main/LICENSE
Copyright: Copyright 2026 Ambar Agrawal
ShortDescription: Terminal dashboard for managing MCP servers, skills, and agents across AI coding tools.
Description: Toolkitbox is a local-first terminal dashboard for MCP servers, skills, and agents across AI coding tools. It scans local configs, previews changes, backs up writes, and reports drift and secrets without telemetry.
Moniker: toolkitbox
Tags:
  - ai
  - agents
  - mcp
  - skills
  - cli
  - tui
  - developer-tools
ReleaseNotesUrl: https://github.com/ar4eve/toolkitbox/releases/tag/v{version}
ManifestType: defaultLocale
ManifestVersion: {WINGET_VERSION}
'''


def winget_installer_yaml(version, hashes):
    x64 = require_hash(hashes, "toolkitbox-windows-amd64.exe").upper()
    arm64 = require_hash(hashes, "toolkitbox-windows-arm64.exe").upper()
    return f'''# yaml-language-server: $schema=https://aka.ms/winget-manifest.installer.{WINGET_VERSION}.schema.json
PackageIdentifier: {WINGET_PACKAGE}
PackageVersion: {version}
InstallerType: portable
Installers:
  - Architecture: x64
    InstallerUrl: https://github.com/ar4eve/toolkitbox/releases/download/v{version}/toolkitbox-windows-amd64.exe
    InstallerSha256: {x64}
    Commands:
      - toolkitbox
  - Architecture: arm64
    InstallerUrl: https://github.com/ar4eve/toolkitbox/releases/download/v{version}/toolkitbox-windows-arm64.exe
    InstallerSha256: {arm64}
    Commands:
      - toolkitbox
ManifestType: installer
ManifestVersion: {WINGET_VERSION}
'''


def update_winget(root, version, hashes):
    out = Path(root) / "packaging" / "winget"
    out.mkdir(parents=True, exist_ok=True)
    (out / f"{WINGET_PACKAGE}.yaml").write_text(winget_version_yaml(version))
    (out / f"{WINGET_PACKAGE}.locale.en-US.yaml").write_text(winget_locale_yaml(version))
    (out / f"{WINGET_PACKAGE}.installer.yaml").write_text(winget_installer_yaml(version, hashes))


def aur_pkgbuild(version, hashes):
    x64 = require_hash(hashes, "toolkitbox-linux-amd64")
    arm64 = require_hash(hashes, "toolkitbox-linux-arm64")
    return f'''# Maintainer: Ambar Agrawal <https://github.com/ar4eve>
pkgname=toolkitbox-bin
pkgver={version}
pkgrel=1
pkgdesc="Terminal dashboard for managing MCP servers, skills, and agents across AI coding tools"
arch=('x86_64' 'aarch64')
url="https://github.com/ar4eve/toolkitbox"
license=('Apache-2.0')
provides=('toolkitbox')
conflicts=('toolkitbox')
options=('!strip')
source_x86_64=("https://github.com/ar4eve/toolkitbox/releases/download/v${{pkgver}}/toolkitbox-linux-amd64")
source_aarch64=("https://github.com/ar4eve/toolkitbox/releases/download/v${{pkgver}}/toolkitbox-linux-arm64")
sha256sums_x86_64=('{x64}')
sha256sums_aarch64=('{arm64}')

package() {{
  local bin
  case "$CARCH" in
    x86_64) bin="toolkitbox-linux-amd64" ;;
    aarch64) bin="toolkitbox-linux-arm64" ;;
  esac
  install -Dm755 "${{srcdir}}/${{bin}}" "${{pkgdir}}/usr/bin/toolkitbox"
}}
'''


def aur_srcinfo(version, hashes):
    x64 = require_hash(hashes, "toolkitbox-linux-amd64")
    arm64 = require_hash(hashes, "toolkitbox-linux-arm64")
    return f'''pkgbase = toolkitbox-bin
	pkgdesc = Terminal dashboard for managing MCP servers, skills, and agents across AI coding tools
	pkgver = {version}
	pkgrel = 1
	url = https://github.com/ar4eve/toolkitbox
	arch = x86_64
	arch = aarch64
	license = Apache-2.0
	provides = toolkitbox
	conflicts = toolkitbox
	options = !strip
	source_x86_64 = https://github.com/ar4eve/toolkitbox/releases/download/v{version}/toolkitbox-linux-amd64
	sha256sums_x86_64 = {x64}
	source_aarch64 = https://github.com/ar4eve/toolkitbox/releases/download/v{version}/toolkitbox-linux-arm64
	sha256sums_aarch64 = {arm64}

pkgname = toolkitbox-bin
'''


def update_aur(root, version, hashes):
    out = Path(root) / "packaging" / "aur"
    out.mkdir(parents=True, exist_ok=True)
    (out / "PKGBUILD").write_text(aur_pkgbuild(version, hashes))
    (out / ".SRCINFO").write_text(aur_srcinfo(version, hashes))


def sri_hash(hex_hash):
    return "sha256-" + base64.b64encode(bytes.fromhex(hex_hash)).decode()


def nix_flake(version, hashes):
    urls = {
        "x86_64-linux": (f"https://github.com/ar4eve/toolkitbox/releases/download/v{version}/toolkitbox-linux-amd64", "toolkitbox-linux-amd64"),
        "aarch64-linux": (f"https://github.com/ar4eve/toolkitbox/releases/download/v{version}/toolkitbox-linux-arm64", "toolkitbox-linux-arm64"),
        "x86_64-darwin": (f"https://github.com/ar4eve/toolkitbox/releases/download/v{version}/toolkitbox-darwin-amd64", "toolkitbox-darwin-amd64"),
        "aarch64-darwin": (f"https://github.com/ar4eve/toolkitbox/releases/download/v{version}/toolkitbox-darwin-arm64", "toolkitbox-darwin-arm64"),
    }
    source_lines = []
    for system in ("x86_64-linux", "aarch64-linux", "x86_64-darwin", "aarch64-darwin"):
        url, asset = urls[system]
        source_lines.append(f'        {system} = {{ url = "{url}"; hash = "{sri_hash(require_hash(hashes, asset))}"; }};')
    return f'''{{
  description = "Toolkitbox: local-first terminal dashboard for MCP servers, skills, and agents";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = {{ self, nixpkgs }}:
    let
      systems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
      sources = {{
{chr(10).join(source_lines)}
      }};
    in {{
      packages = forAllSystems (system:
        let
          source = sources.${{system}};
          toolkitbox = nixpkgs.legacyPackages.${{system}}.stdenvNoCC.mkDerivation {{
            pname = "toolkitbox";
            version = "{version}";
            src = nixpkgs.legacyPackages.${{system}}.fetchurl {{ inherit (source) url hash; }};
            dontUnpack = true;
            installPhase = ''
              runHook preInstall
              install -Dm755 "$src" "$out/bin/toolkitbox"
              runHook postInstall
            '';
            meta = with nixpkgs.lib; {{
              description = "Terminal dashboard for managing MCP servers, skills, and agents across AI coding tools";
              homepage = "https://ar4eve.github.io/toolkitbox/";
              license = licenses.asl20;
              sourceProvenance = [ sourceTypes.binaryNativeCode ];
              mainProgram = "toolkitbox";
              platforms = platforms.unix;
            }};
          }};
        in {{
          default = toolkitbox;
          toolkitbox = toolkitbox;
        }});

      apps = forAllSystems (system: {{
        default = {{
          type = "app";
          program = "${{self.packages.${{system}}.default}}/bin/toolkitbox";
        }};
      }});
    }};
}}
'''


def update_nix(root, version, hashes):
    (Path(root) / "flake.nix").write_text(nix_flake(version, hashes))


def main():
    if len(sys.argv) not in (3, 4):
        raise SystemExit("usage: update_packaging.py VERSION checksums.txt [ROOT]")
    version = sys.argv[1].lstrip("v")
    root = Path(sys.argv[3]) if len(sys.argv) == 4 else Path(".")
    hashes = load_checksums(sys.argv[2])
    update_formula(root / "packaging/homebrew/toolkitbox.rb", version, hashes)
    update_scoop(root / "packaging/scoop/toolkitbox.json", version, hashes)
    update_winget(root, version, hashes)
    update_aur(root, version, hashes)
    update_nix(root, version, hashes)
    print(f"updated homebrew, scoop, winget, aur, and nix packaging for {version}")


if __name__ == "__main__":
    main()
