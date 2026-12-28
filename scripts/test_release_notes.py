#!/usr/bin/env python3
"""Unit tests for release note generation helpers."""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from release_notes import parse_changelog, release_notes_for  # noqa: E402

SAMPLE = """# Changelog

## [Unreleased]

## [1.2.0] - 2026-01-03

### Added

- New feature.

## [1.1.0] - 2026-01-02

### Internal

- CI fix.

## [1.0.0] - 2026-01-01

### Fixed

- First fix.

[Unreleased]: https://github.com/ar4eve/toolkitbox/compare/v1.2.0...HEAD
[1.2.0]: https://github.com/ar4eve/toolkitbox/releases/tag/v1.2.0
"""


class ReleaseNotesTest(unittest.TestCase):
    def test_parse_and_previous_version_footer(self):
        sections = parse_changelog(SAMPLE)
        self.assertEqual([s["version"] for s in sections], ["1.2.0", "1.1.0", "1.0.0"])
        notes = release_notes_for(SAMPLE, "1.2.0")
        self.assertIn("New feature.", notes)
        self.assertIn("compare/v1.1.0...v1.2.0", notes)
        self.assertIn("changelog.html#v1.2.0", notes)
        self.assertIn("security.html#release-integrity", notes)
        sbom_notes = release_notes_for(SAMPLE, "1.2.0", sbom=True)
        self.assertIn("toolkitbox.spdx.json", sbom_notes)
        self.assertNotIn("compare/v", release_notes_for(SAMPLE, "1.0.0"))

    def test_internal_category_preserved(self):
        notes = release_notes_for(SAMPLE, "1.1.0")
        self.assertIn("### Internal", notes)
        self.assertIn("CI fix.", notes)

    def test_missing_version_fails(self):
        with self.assertRaises(KeyError):
            release_notes_for(SAMPLE, "9.9.9")


if __name__ == "__main__":
    unittest.main()
