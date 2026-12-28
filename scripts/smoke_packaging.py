#!/usr/bin/env python3
"""Validate Homebrew and Scoop manifests against release checksums.

Usage: python3 scripts/smoke_packaging.py VERSION checksums.txt formula.rb scoop.json
"""
import json
import re
import sys
from pathlib import Path


def load_checksums(path):
    out = {}
    for line in Path(path).read_text().splitlines():
        parts = line.strip().split()
        if len(parts) >= 2:
            out[parts[1].lstrip("*")] = parts[0]
    return out


def check_asset(asset, expected_version, hashes, source):
    if asset not in hashes:
        raise SystemExit(f"{source}: asset {asset} missing from checksums.txt")
    return hashes[asset]


def parse_formula(path):
    text = Path(path).read_text()
    if "Apache-2.0" not in text:
        raise SystemExit("formula: license line missing or not Apache-2.0")
    pattern = re.compile(
        r'url "https://github\.com/ar4eve/toolkitbox/releases/download/(v[^/]+)/([^"]+)"\s*\n\s*sha256 "([0-9a-f]{64})"'
    )
    found = pattern.findall(text)
    if not found:
        raise SystemExit("formula: no release asset + sha256 pairs found")
    return found


def parse_scoop(path):
    data = json.loads(Path(path).read_text())
    found = []
    for arch, entry in data.get("architecture", {}).items():
        url = entry.get("url", "")
        m = re.match(
            r'https://github\.com/ar4eve/toolkitbox/releases/download/(v[^/]+)/([^#"]+)(?:#.*)?$',
            url,
        )
        if not m:
            raise SystemExit(f"scoop: bad url for {arch}: {url}")
        found.append((m.group(1), m.group(2), entry.get("hash", ""), arch))
    if len(found) < 2:
        raise SystemExit("scoop: expected amd64 and arm64 entries")
    return data, found


def main():
    if len(sys.argv) != 5:
        raise SystemExit("usage: smoke_packaging.py VERSION checksums.txt formula.rb scoop.json")
    version = sys.argv[1].lstrip("v")
    tag = f"v{version}"
    hashes = load_checksums(sys.argv[2])
    formula = parse_formula(sys.argv[3])
    for url_tag, asset, digest in formula:
        if url_tag != tag:
            raise SystemExit(f"formula: expected {tag}, got {url_tag}")
        expected = check_asset(asset, version, hashes, "formula")
        if digest != expected:
            raise SystemExit(f"formula: sha256 mismatch for {asset}: {digest} != {expected}")
    scoop, entries = parse_scoop(sys.argv[4])
    if scoop.get("version") != version:
        raise SystemExit(f"scoop: expected version {version}, got {scoop.get('version')}")
    for url_tag, asset, digest, arch in entries:
        if url_tag != tag:
            raise SystemExit(f"scoop {arch}: expected {tag}, got {url_tag}")
        expected = check_asset(asset, version, hashes, f"scoop {arch}")
        if digest != expected:
            raise SystemExit(f"scoop {arch}: sha256 mismatch for {asset}: {digest} != {expected}")
    for item in scoop.get("autoupdate", {}).get("architecture", {}).values():
        if tag not in item.get("url", ""):
            raise SystemExit(f"scoop autoupdate url does not reference {tag}: {item}")
    print(f"OK: {len(formula)} Homebrew asset(s) and {len(entries)} Scoop asset(s) match {tag} checksums")


if __name__ == "__main__":
    main()
