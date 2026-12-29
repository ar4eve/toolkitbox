#!/usr/bin/env python3
"""Unit tests for registry packaging generators."""
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from update_packaging import (  # noqa: E402
    aur_pkgbuild,
    aur_srcinfo,
    nix_flake,
    sri_hash,
    winget_installer_yaml,
    winget_locale_yaml,
    winget_version_yaml,
)

HASHES = {
    "toolkitbox-linux-amd64": "a" * 64,
    "toolkitbox-linux-arm64": "b" * 64,
    "toolkitbox-darwin-amd64": "c" * 64,
    "toolkitbox-darwin-arm64": "d" * 64,
    "toolkitbox-windows-amd64.exe": "e" * 64,
    "toolkitbox-windows-arm64.exe": "f" * 64,
}


class RegistryPackagingTest(unittest.TestCase):
    def test_winget_manifests(self):
        locale = winget_locale_yaml("0.10.0")
        self.assertIn("PackageIdentifier: Ar4eve.Toolkitbox", locale)
        self.assertIn("PackageVersion: 0.10.0", locale)
        self.assertIn("License: Apache-2.0", locale)
        self.assertIn("ManifestType: defaultLocale", locale)
        version = winget_version_yaml("0.10.0")
        self.assertIn("ManifestType: version", version)
        installer = winget_installer_yaml("0.10.0", HASHES)
        self.assertIn("InstallerType: portable", installer)
        self.assertIn("InstallerSha256: " + "E" * 64, installer)
        self.assertIn("toolkitbox-windows-amd64.exe", installer)
        self.assertIn("Architecture: arm64", installer)

    def test_aur_package(self):
        pkgbuild = aur_pkgbuild("0.10.0", HASHES)
        self.assertIn("pkgname=toolkitbox-bin", pkgbuild)
        self.assertIn("pkgver=0.10.0", pkgbuild)
        self.assertIn("source_x86_64", pkgbuild)
        self.assertIn("toolkitbox-linux-arm64", pkgbuild)
        srcinfo = aur_srcinfo("0.10.0", HASHES)
        self.assertIn("pkgbase = toolkitbox-bin", srcinfo)
        self.assertIn("sha256sums_aarch64 = " + "b" * 64, srcinfo)

    def test_nix_flake_hashes_and_version(self):
        self.assertEqual(sri_hash("00" * 32), "sha256-" + "A" * 43 + "=")
        flake = nix_flake("0.10.0", HASHES)
        self.assertIn('version = "0.10.0";', flake)
        self.assertIn("aarch64-darwin", flake)
        self.assertIn("packages = forAllSystems", flake)
        self.assertIn("apps = forAllSystems", flake)
        self.assertNotIn("{{", flake)

    def test_update_functions_write_expected_paths(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            from update_packaging import update_aur, update_nix, update_winget

            update_aur(root, "0.10.0", HASHES)
            update_winget(root, "0.10.0", HASHES)
            update_nix(root, "0.10.0", HASHES)
            self.assertTrue((root / "packaging/aur/PKGBUILD").exists())
            self.assertTrue((root / "packaging/aur/.SRCINFO").exists())
            self.assertTrue((root / "packaging/winget/Ar4eve.Toolkitbox.yaml").exists())
            self.assertTrue((root / "flake.nix").exists())


if __name__ == "__main__":
    unittest.main()
