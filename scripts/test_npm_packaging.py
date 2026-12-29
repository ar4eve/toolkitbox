#!/usr/bin/env python3
"""Unit tests for build_npm_packages.py."""
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from build_npm_packages import PLATFORMS, build_packages  # noqa: E402


class NpmPackagingTest(unittest.TestCase):
    def test_builds_platform_and_root_packages(self):
        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            dist = tmp_path / "dist"
            dist.mkdir()
            for _platform, (_name, _os, _cpu, asset, _bin) in PLATFORMS.items():
                (dist / asset).write_bytes(b"fake-binary")
            out = tmp_path / "out"
            build_packages("0.10.0", dist, out, pack=False)
            root = json.loads((out / "packages" / "toolkitbox" / "package.json").read_text())
            self.assertEqual(root["name"], "toolkitbox")
            self.assertEqual(root["version"], "0.10.0")
            self.assertEqual(root["bin"], {"toolkitbox": "bin/toolkitbox.js"})
            self.assertEqual(len(root["optionalDependencies"]), 6)
            for _platform, (name, os_name, cpu, _asset, bin_name) in PLATFORMS.items():
                pkg_dir = out / "packages" / name
                pkg = json.loads((pkg_dir / "package.json").read_text())
                self.assertEqual(pkg["os"], [os_name])
                self.assertEqual(pkg["cpu"], [cpu])
                self.assertTrue((pkg_dir / "bin" / bin_name).exists())
            launcher = (out / "packages" / "toolkitbox" / "bin" / "toolkitbox.js").read_text()
            for platform in PLATFORMS:
                self.assertIn(platform, launcher)
            self.assertIn("npm install -g toolkitbox", launcher)


if __name__ == "__main__":
    unittest.main()
