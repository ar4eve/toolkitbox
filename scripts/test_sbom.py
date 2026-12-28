#!/usr/bin/env python3
"""Unit tests for validate_sbom.py."""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from validate_sbom import validate_sbom  # noqa: E402

GOOD = {
    "spdxVersion": "SPDX-2.3",
    "dataLicense": "CC0-1.0",
    "SPDXID": "SPDXRef-DOCUMENT",
    "name": "toolkitbox",
    "documentNamespace": "https://anchore.com/syft/dir/toolkitbox-123",
    "creationInfo": {"created": "2026-12-28T00:00:00Z", "creators": ["Tool: syft-1.58.0"]},
    "packages": [{"name": "toolkitbox", "SPDXID": "SPDXRef-Package-toolkitbox"}],
    "relationships": [{"spdxElementId": "SPDXRef-DOCUMENT", "relationshipType": "DESCRIBES", "relatedSpdxElement": "SPDXRef-Package-toolkitbox"}],
}


class ValidateSBOMTest(unittest.TestCase):
    def test_valid_and_required_package(self):
        self.assertEqual(validate_sbom(GOOD, "toolkitbox"), [])
        self.assertTrue(any("missing" in e for e in validate_sbom(GOOD, "other")))

    def test_rejects_bad_header_and_no_packages(self):
        bad = dict(GOOD, spdxVersion="SPDX-1.2", packages=[], relationships=[])
        errors = validate_sbom(bad)
        self.assertTrue(any("spdxVersion" in e for e in errors))
        self.assertTrue(any("packages" in e for e in errors))
        self.assertTrue(any("relationships" in e for e in errors))


if __name__ == "__main__":
    unittest.main()
