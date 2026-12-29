#!/usr/bin/env python3
"""Unit tests for packaging metadata generators."""
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from update_packaging import nix_flake, sri_hash, update_nix  # noqa: E402

HASHES = {
    "toolkitbox-linux-amd64": "a" * 64,
    "toolkitbox-linux-arm64": "b" * 64,
    "toolkitbox-darwin-amd64": "c" * 64,
    "toolkitbox-darwin-arm64": "d" * 64,
    "toolkitbox-windows-amd64.exe": "e" * 64,
    "toolkitbox-windows-arm64.exe": "f" * 64,
}


class PackagingGeneratorsTest(unittest.TestCase):
    def test_nix_flake_hashes_and_version(self):
        self.assertEqual(sri_hash("00" * 32), "sha256-" + "A" * 43 + "=")
        flake = nix_flake("0.10.1", HASHES)
        self.assertIn('version = "0.10.1";', flake)
        self.assertIn("aarch64-darwin", flake)
        self.assertIn("packages = forAllSystems", flake)
        self.assertIn("apps = forAllSystems", flake)
        self.assertNotIn("{{", flake)

    def test_update_functions_write_expected_paths(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "packaging").mkdir()
            update_nix(root, "0.10.1", HASHES)
            self.assertTrue((root / "flake.nix").exists())


if __name__ == "__main__":
    unittest.main()
