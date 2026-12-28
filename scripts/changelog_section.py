#!/usr/bin/env python3
"""Print the CHANGELOG section for a release version.

Usage: python3 scripts/changelog_section.py VERSION [CHANGELOG.md]
"""
import re
import sys
from pathlib import Path


def main():
    if len(sys.argv) < 2:
        raise SystemExit("usage: changelog_section.py VERSION [CHANGELOG.md]")
    version = sys.argv[1].lstrip("v")
    path = Path(sys.argv[2] if len(sys.argv) > 2 else "CHANGELOG.md")
    lines = path.read_text().splitlines()
    pattern = re.compile(rf"^## \[{re.escape(version)}\]")
    start = None
    for i, line in enumerate(lines):
        if pattern.match(line):
            start = i
            break
    if start is None:
        raise SystemExit(f"CHANGELOG.md has no section for {version}")
    end = len(lines)
    for i in range(start + 1, len(lines)):
        if re.match(r"^## \[", lines[i]):
            end = i
            break
    body = "\n".join(lines[start + 1:end]).strip()
    if not body:
        raise SystemExit(f"CHANGELOG.md section for {version} is empty")
    sys.stdout.write(body + "\n")


if __name__ == "__main__":
    main()
