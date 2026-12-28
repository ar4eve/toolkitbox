#!/usr/bin/env python3
"""Validate an SPDX 2.x JSON SBOM file.

Usage: python3 scripts/validate_sbom.py FILE [--require-package NAME] [--json]
"""
import json
import sys


def validate_sbom(data, require_package=None):
    """Return a list of validation errors for an SPDX JSON document."""
    errors = []
    if not isinstance(data, dict):
        return ["SBOM root must be a JSON object"]
    version = str(data.get("spdxVersion", ""))
    if not version.startswith("SPDX-2."):
        errors.append("spdxVersion must be SPDX-2.x")
    if data.get("dataLicense") != "CC0-1.0":
        errors.append("dataLicense must be CC0-1.0")
    if data.get("SPDXID") != "SPDXRef-DOCUMENT":
        errors.append("SPDXID must be SPDXRef-DOCUMENT")
    if not data.get("name"):
        errors.append("name is required")
    if not data.get("documentNamespace"):
        errors.append("documentNamespace is required")
    creation = data.get("creationInfo")
    if not isinstance(creation, dict) or not creation.get("created"):
        errors.append("creationInfo.created is required")
    packages = data.get("packages")
    if not isinstance(packages, list) or not packages:
        errors.append("packages must be a non-empty list")
    else:
        names = set()
        for i, pkg in enumerate(packages):
            if not isinstance(pkg, dict) or not pkg.get("name") or not pkg.get("SPDXID"):
                errors.append(f"package[{i}] requires name and SPDXID")
                continue
            names.add(pkg["name"])
        if require_package and require_package not in names:
            errors.append(f"required package {require_package!r} missing")
    relationships = data.get("relationships")
    if not isinstance(relationships, list) or not relationships:
        errors.append("relationships must be a non-empty list")
    else:
        describes = any(
            r.get("relationshipType") == "DESCRIBES" for r in relationships if isinstance(r, dict)
        )
        if not describes:
            errors.append("relationships must include a DESCRIBES entry")
    return errors


def main():
    args = sys.argv[1:]
    json_out = "--json" in args
    args = [a for a in args if a != "--json"]
    require = None
    if "--require-package" in args:
        i = args.index("--require-package")
        if i + 1 >= len(args):
            print("usage: validate_sbom.py FILE [--require-package NAME] [--json]", file=sys.stderr)
            return 2
        require = args[i + 1]
        del args[i:i + 2]
    if len(args) != 1:
        print("usage: validate_sbom.py FILE [--require-package NAME] [--json]", file=sys.stderr)
        return 2
    path = args[0]
    try:
        data = json.load(open(path))
    except Exception as exc:
        print(f"validate_sbom: {path}: {exc}", file=sys.stderr)
        return 1
    errors = validate_sbom(data, require)
    if errors:
        if json_out:
            print(json.dumps({"valid": False, "errors": errors}))
        else:
            for err in errors:
                print(f"validate_sbom: {err}", file=sys.stderr)
        return 1
    packages = len(data.get("packages", []))
    if json_out:
        print(json.dumps({"valid": True, "spdxVersion": data.get("spdxVersion"), "packages": packages}))
    else:
        print(f"OK: {data.get('spdxVersion')} JSON SBOM with {packages} packages")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
