#!/usr/bin/env python3
"""Print GitHub release notes for a version from CHANGELOG.md.

Usage: python3 scripts/release_notes.py VERSION [CHANGELOG.md]
"""
import re
import sys
from pathlib import Path

REPO = "ar4eve/toolkitbox"
SITE = "https://ar4eve.github.io/toolkitbox"
HEADING_RE = re.compile(r"^## \[([^\]]+)\](?: - (\d{4}-\d{2}-\d{2}))?\s*$")


def parse_changelog(text):
    """Return changelog sections newest-first: version, date, body."""
    lines = text.splitlines()
    headings = []
    for i, line in enumerate(lines):
        m = HEADING_RE.match(line)
        if m:
            headings.append((i, m.group(1), m.group(2) or ""))
    sections = []
    for idx, (start, version, date) in enumerate(headings):
        end = headings[idx + 1][0] if idx + 1 < len(headings) else len(lines)
        body = "\n".join(lines[start + 1:end]).strip()
        # Drop trailing link-reference definitions from the last section.
        body = re.split(r"\n\[[^\]]+\]:\s+https?://", body, maxsplit=1)[0].rstrip()
        if version.lower() == "unreleased":
            continue
        sections.append({"version": version, "date": date, "body": body})
    return sections


def release_notes_for(text, version, sbom=False):
    version = version.lstrip("v")
    sections = parse_changelog(text)
    target_idx = None
    for i, sec in enumerate(sections):
        if sec["version"] == version:
            target_idx = i
            break
    if target_idx is None:
        raise KeyError(f"CHANGELOG.md has no section for {version}")
    target = sections[target_idx]
    previous = sections[target_idx + 1]["version"] if target_idx + 1 < len(sections) else None
    body = target["body"].strip()
    footer = ["", "---", ""]
    if previous:
        footer.append(f"**Full Changelog**: https://github.com/{REPO}/compare/v{previous}...v{version}")
    else:
        footer.append(f"**Releases**: https://github.com/{REPO}/releases")
    footer.append(
        f"**Docs**: [Changelog]({SITE}/changelog.html#v{version}) · "
        f"[Updating]({SITE}/quickstart.html#updating) · "
        f"[Verifying releases]({SITE}/security.html#release-integrity)"
    )
    if sbom:
        footer.append(
            f"**SBOM**: [SPDX 2.3 JSON](https://github.com/{REPO}/releases/download/v{version}/toolkitbox.spdx.json)"
        )
    return body + "\n" + "\n".join(footer) + "\n"


def main():
    if len(sys.argv) < 2:
        raise SystemExit("usage: release_notes.py VERSION [CHANGELOG.md]")
    version = sys.argv[1].lstrip("v")
    rest = [a for a in sys.argv[2:] if a != "--sbom"]
    path = Path(rest[0]) if rest else Path("CHANGELOG.md")
    try:
        sys.stdout.write(release_notes_for(path.read_text(), version, "--sbom" in sys.argv[2:]))
    except KeyError as exc:
        raise SystemExit(str(exc))


if __name__ == "__main__":
    main()
