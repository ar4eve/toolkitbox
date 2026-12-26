#!/usr/bin/env python3
"""Update Homebrew and Scoop manifests from a release checksums.txt.

Usage: python3 scripts/update_packaging.py VERSION checksums.txt
"""
import json
import re
import sys
from pathlib import Path


def load_checksums(path):
    hashes = {}
    for line in Path(path).read_text().splitlines():
        parts = line.strip().split()
        if len(parts) >= 2:
            name = parts[1].lstrip("*")
            hashes[name] = parts[0]
    return hashes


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
            h = hashes.get(asset)
            if not h:
                raise SystemExit(f"missing checksum for {asset}")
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
        if asset not in hashes:
            raise SystemExit(f"missing checksum for {asset}")
        entry["hash"] = hashes[asset]
        if "autoupdate" in data:
            au = data["autoupdate"]["architecture"][arch]
            au["url"] = re.sub(r"/releases/download/v[^/]+/", f"/releases/download/v{version}/", au["url"])
    Path(path).write_text(json.dumps(data, indent=2) + "\n")


def main():
    if len(sys.argv) != 3:
        raise SystemExit("usage: update_packaging.py VERSION checksums.txt")
    version = sys.argv[1].lstrip("v")
    hashes = load_checksums(sys.argv[2])
    update_formula("packaging/homebrew/toolkitbox.rb", version, hashes)
    update_scoop("packaging/scoop/toolkitbox.json", version, hashes)
    print(f"updated homebrew and scoop manifests for {version}")


if __name__ == "__main__":
    main()
