#!/usr/bin/env python3
"""Build npm distribution tarballs for a toolkitbox release.

Creates a root 'toolkitbox' launcher package and six platform packages with
optionalDependencies, matching the esbuild/Biome distribution pattern.

Usage:
  python3 scripts/build_npm_packages.py VERSION DIST_DIR OUT_DIR [--no-pack]
"""
import json
import shutil
import subprocess
import sys
from pathlib import Path

PLATFORMS = {
    "darwin-arm64": ("toolkitbox-darwin-arm64", "darwin", "arm64", "toolkitbox-darwin-arm64", "toolkitbox"),
    "darwin-x64": ("toolkitbox-darwin-x64", "darwin", "x64", "toolkitbox-darwin-amd64", "toolkitbox"),
    "linux-arm64": ("toolkitbox-linux-arm64", "linux", "arm64", "toolkitbox-linux-arm64", "toolkitbox"),
    "linux-x64": ("toolkitbox-linux-x64", "linux", "x64", "toolkitbox-linux-amd64", "toolkitbox"),
    "win32-arm64": ("toolkitbox-windows-arm64", "win32", "arm64", "toolkitbox-windows-arm64.exe", "toolkitbox.exe"),
    "win32-x64": ("toolkitbox-windows-x64", "win32", "x64", "toolkitbox-windows-amd64.exe", "toolkitbox.exe"),
}

ROOT_NAME = "toolkitbox"

LAUNCHER = r"""#!/usr/bin/env node
'use strict';

const { spawnSync } = require('node:child_process');
const path = require('node:path');

const PACKAGES = {
  'darwin-arm64': 'toolkitbox-darwin-arm64',
  'darwin-x64': 'toolkitbox-darwin-x64',
  'linux-arm64': 'toolkitbox-linux-arm64',
  'linux-x64': 'toolkitbox-linux-x64',
  'win32-arm64': 'toolkitbox-windows-arm64',
  'win32-x64': 'toolkitbox-windows-x64',
};

const key = `${process.platform}-${process.arch}`;
const packageName = PACKAGES[key];
if (!packageName) {
  console.error(`toolkitbox does not support ${process.platform}/${process.arch}`);
  process.exit(1);
}

let binary;
try {
  const packageDir = path.dirname(require.resolve(`${packageName}/package.json`));
  binary = path.join(packageDir, 'bin', process.platform === 'win32' ? 'toolkitbox.exe' : 'toolkitbox');
} catch (error) {
  console.error(
    `toolkitbox could not find its ${key} binary package (${packageName}). ` +
      'Reinstall with optional dependencies enabled: npm install -g toolkitbox'
  );
  process.exit(1);
}

const result = spawnSync(binary, process.argv.slice(2), { stdio: 'inherit' });
if (result.error) {
  console.error(`toolkitbox failed to start: ${result.error.message}`);
  process.exit(1);
}
if (result.signal) {
  process.kill(process.pid, result.signal);
}
process.exit(result.status === null ? 1 : result.status);
"""


def root_package(version):
    return {
        "name": ROOT_NAME,
        "version": version,
        "description": "Local-first terminal dashboard for MCP servers, skills, and agents across AI coding tools.",
        "license": "Apache-2.0",
        "bin": {"toolkitbox": "bin/toolkitbox.js"},
        "files": ["bin/toolkitbox.js", "README.md", "LICENSE"],
        "optionalDependencies": {v[0]: version for v in PLATFORMS.values()},
        "engines": {"node": ">=18"},
        "repository": {"type": "git", "url": "git+https://github.com/ar4eve/toolkitbox.git"},
        "homepage": "https://ar4eve.github.io/toolkitbox/",
        "bugs": {"url": "https://github.com/ar4eve/toolkitbox/issues"},
        "keywords": ["ai", "agents", "mcp", "skills", "cli", "tui", "developer-tools"],
        "publishConfig": {"access": "public"},
    }


def platform_package(version, platform, cpu, description):
    return {
        "name": PLATFORMS[platform][0],
        "version": version,
        "description": description,
        "license": "Apache-2.0",
        "os": [PLATFORMS[platform][1]],
        "cpu": [PLATFORMS[platform][2]],
        "files": ["bin", "README.md", "LICENSE"],
        "repository": {"type": "git", "url": "git+https://github.com/ar4eve/toolkitbox.git"},
        "homepage": "https://ar4eve.github.io/toolkitbox/",
    }


def build_packages(version, dist_dir, out_dir, pack=True):
    version = version.lstrip("v")
    dist = Path(dist_dir)
    out = Path(out_dir)
    if out.exists():
        shutil.rmtree(out)
    out.mkdir(parents=True, exist_ok=True)
    root_files = Path(__file__).resolve().parent.parent
    license_src = root_files / "LICENSE"
    created = []
    for platform, (pkg_name, _os, _cpu, asset, bin_name) in PLATFORMS.items():
        pkg_dir = out / "packages" / pkg_name
        (pkg_dir / "bin").mkdir(parents=True)
        src = dist / asset
        if not src.exists():
            raise FileNotFoundError(f"missing release binary for {platform}: {src}")
        dest = pkg_dir / "bin" / bin_name
        shutil.copy2(src, dest)
        dest.chmod(0o755)
        desc = f"Prebuilt toolkitbox binary for {platform}"
        (pkg_dir / "package.json").write_text(json.dumps(platform_package(version, platform, _cpu, desc), indent=2) + "\n")
        (pkg_dir / "README.md").write_text(
            f"Prebuilt toolkitbox binary package for {platform}.\n\n"
            f"Install the `toolkitbox` package instead of using this package directly.\n"
        )
        if license_src.exists():
            shutil.copy2(license_src, pkg_dir / "LICENSE")
        created.append((pkg_name, pkg_dir))

    root_dir = out / "packages" / ROOT_NAME
    (root_dir / "bin").mkdir(parents=True)
    launcher = root_dir / "bin" / "toolkitbox.js"
    launcher.write_text(LAUNCHER)
    launcher.chmod(0o755)
    (root_dir / "package.json").write_text(json.dumps(root_package(version), indent=2) + "\n")
    (root_dir / "README.md").write_text(
        "# toolkitbox\n\n"
        "Local-first terminal dashboard for MCP servers, skills, and agents across AI coding tools.\n\n"
        "```bash\nnpm install -g toolkitbox\n# or\nnpx toolkitbox\n```\n\n"
        "Docs: https://ar4eve.github.io/toolkitbox/\n"
    )
    if license_src.exists():
        shutil.copy2(license_src, root_dir / "LICENSE")
    created.append((ROOT_NAME, root_dir))

    if not pack:
        return created
    npm = shutil.which("npm")
    if not npm:
        raise SystemExit("npm is required to pack npm packages")
    tarballs = []
    for name, pkg_dir in created:
        subprocess.run(
            [npm, "pack", "--pack-destination", str(out), "--silent"],
            cwd=pkg_dir,
            check=True,
        )
        tar = out / f"{name}-{version}.tgz"
        if not tar.exists():
            raise SystemExit(f"npm pack did not create {tar}")
        tarballs.append(tar)
    (out / "tarballs.json").write_text(
        json.dumps([{"name": n, "tarball": str(out / f"{n}-{version}.tgz")} for n, _ in created], indent=2) + "\n"
    )
    return created


def main():
    args = [a for a in sys.argv[1:] if a != "--no-pack"]
    pack = "--no-pack" not in sys.argv[1:]
    if len(args) != 3:
        raise SystemExit("usage: build_npm_packages.py VERSION DIST_DIR OUT_DIR [--no-pack]")
    version, dist_dir, out_dir = args
    created = build_packages(version, dist_dir, out_dir, pack=pack)
    print(f"built {len(created)} npm packages for {version.lstrip('v')} in {out_dir}")


if __name__ == "__main__":
    main()
