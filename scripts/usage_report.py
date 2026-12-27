#!/usr/bin/env python3
"""Privacy-friendly, aggregate usage report for toolkitbox.

Data sources:
- GitHub Releases API: per-asset download counts (cumulative HTTP downloads;
  includes Homebrew, Scoop, install.sh, and direct downloads together)
- GitHub repository traffic API: 14-day views/clones/referrers (requires push)
- Homebrew Tap/bucket GitHub traffic (tap clones are noisy, not installs)
- Go module proxy versions (pkg.go.dev shows download stats once indexed)
- Homebrew official analytics (third-party taps are not published there)

No app telemetry is collected. Snapshots store only aggregate counts.
Usage:
  python3 scripts/usage_report.py
  python3 scripts/usage_report.py --json
  python3 scripts/usage_report.py --save ~/development/projects/notes/toolkitbox/metrics
"""

import argparse
import collections
import datetime as dt
import json
import os
import subprocess
import sys
import urllib.error
import urllib.request

REPO = "ar4eve/toolkitbox"
HOMEBREW_TAP = "ar4eve/homebrew-toolkitbox"
SCOOP_BUCKET = "ar4eve/scoop-toolkitbox"


def gh(*args):
    try:
        out = subprocess.check_output(["gh", *args], text=True, stderr=subprocess.STDOUT)
        return json.loads(out)
    except (subprocess.CalledProcessError, FileNotFoundError, json.JSONDecodeError) as exc:
        return {"_error": str(exc).strip()}


def gh_jq(path, jq):
    return gh("api", path, "--jq", jq)


def classify_asset(name):
    if "darwin-arm64" in name:
        return "macOS arm64 binary"
    if "darwin-amd64" in name:
        return "macOS Intel binary"
    if "linux-arm64" in name:
        return "Linux arm64 binary"
    if "linux-amd64" in name:
        return "Linux amd64 binary"
    if "windows-amd64" in name:
        return "Windows amd64 binary"
    if "windows-arm64" in name:
        return "Windows arm64 binary"
    if name.endswith(".deb"):
        return "Debian .deb"
    if name.endswith(".rpm"):
        return "RPM package"
    if name == "install.sh":
        return "install.sh"
    if name == "checksums.txt":
        return "checksums.txt"
    return "other"


def http_json(url):
    try:
        req = urllib.request.Request(url, headers={"User-Agent": "toolkitbox-usage-report"})
        with urllib.request.urlopen(req, timeout=15) as resp:
            return resp.status, json.loads(resp.read().decode("utf-8", "replace"))
    except urllib.error.HTTPError as exc:
        return exc.code, None
    except Exception:
        return 0, None


def build_report():
    now = dt.datetime.now(dt.timezone.utc).replace(microsecond=0).isoformat()
    releases_raw = gh("api", f"repos/{REPO}/releases", "--paginate")
    if isinstance(releases_raw, dict) and "_error" in releases_raw:
        raise SystemExit(f"GitHub API failed: {releases_raw['_error']}")
    releases = []
    assets_total = collections.Counter()
    kinds = collections.Counter()
    total = 0
    for rel in releases_raw:
        tag = rel.get("tag_name", "")
        assets = []
        rtotal = 0
        for a in rel.get("assets", []):
            count = int(a.get("download_count") or 0)
            rtotal += count
            total += count
            name = a.get("name", "")
            assets_total[name] += count
            kinds[classify_asset(name)] += count
            assets.append({"name": name, "downloads": count})
        releases.append({"tag": tag, "published_at": rel.get("published_at"), "downloads": rtotal,
                         "assets": sorted(assets, key=lambda x: x["name"])})

    repo = gh_jq(f"repos/{REPO}", "{stargazers_count,forks_count,subscribers_count,open_issues_count}")
    traffic = {}
    for label, path in [("repo", f"repos/{REPO}"), ("homebrew_tap", f"repos/{HOMEBREW_TAP}"),
                        ("scoop_bucket", f"repos/{SCOOP_BUCKET}")]:
        views = gh_jq(path + "/traffic/views", "{count,uniques}")
        clones = gh_jq(path + "/traffic/clones", "{count,uniques}")
        traffic[label] = {"views_14d": views, "clones_14d": clones}
    traffic["repo"]["referrers_14d"] = gh_jq(f"repos/{REPO}/traffic/popular/referrers", ".[0:5]")
    traffic["repo"]["top_paths_14d"] = gh_jq(f"repos/{REPO}/traffic/popular/paths", ".[0:5]")

    status, _ = http_json("https://formulae.brew.sh/api/analytics/install/toolkitbox.json")
    homebrew_note = ("third-party tap installs are not published in formulae.brew.sh analytics"
                     if status == 404 else "check formulae.brew.sh for tap analytics")
    try:
        req = urllib.request.Request("https://proxy.golang.org/github.com/ar4eve/toolkitbox/@v/list",
                                     headers={"User-Agent": "toolkitbox-usage-report"})
        with urllib.request.urlopen(req, timeout=15) as resp:
            go_versions = sorted(resp.read().decode("utf-8", "replace").split())
    except Exception:
        go_versions = []
    pkg_status, _ = http_json(f"https://pkg.go.dev/github.com/ar4eve/toolkitbox@v{go_versions[-1].lstrip('v') if go_versions else '0'}")
    go_note = ("pkg.go.dev page is not indexed yet; download stats appear there once indexed"
               if pkg_status == 404 else "see pkg.go.dev module stats for proxy download counts")

    return {
        "generated_at": now,
        "repo": REPO,
        "release_downloads_total": total,
        "downloads_by_kind": dict(kinds),
        "top_assets": assets_total.most_common(20),
        "releases": sorted(releases, key=lambda r: r["tag"]),
        "github": repo if not (isinstance(repo, dict) and "_error" in repo) else {"_error": repo.get("_error")},
        "traffic": traffic,
        "homebrew_analytics": homebrew_note,
        "go_proxy_versions": go_versions,
        "go_download_stats": go_note,
        "notes": [
            "Download counts are cumulative HTTP fetches per release asset, not unique users.",
            "Homebrew, Scoop, install.sh, and direct downloads all fetch the same GitHub release assets, so they cannot be separated from asset counts alone.",
            "GitHub traffic is a 14-day rolling window; save snapshots to keep history.",
            "GitHub Pages does not provide pageview analytics; this project currently adds no site analytics.",
        ],
    }


def find_previous(save_dir):
    if not os.path.isdir(save_dir):
        return None
    files = sorted(f for f in os.listdir(save_dir) if f.startswith("usage-") and f.endswith(".json"))
    if not files:
        return None
    with open(os.path.join(save_dir, files[-1]), encoding="utf-8") as fh:
        return json.load(fh)


def print_report(rep, previous=None):
    print(f"toolkitbox usage report · {rep['generated_at']}")
    print(f"GitHub: https://github.com/{rep['repo']}")
    print()
    print(f"Release asset downloads (all versions): {rep['release_downloads_total']}")
    for kind, count in sorted(rep["downloads_by_kind"].items(), key=lambda x: (-x[1], x[0])):
        delta = ""
        if previous:
            delta = f"  (+{rep['downloads_by_kind'].get(kind, 0) - previous.get('downloads_by_kind', {}).get(kind, 0)})"
        print(f"  {kind:<24} {count:>5}{delta}")
    print()
    print("Per release:")
    for rel in rep["releases"]:
        print(f"  {rel['tag']:<8} {rel['downloads']:>5} downloads  ({rel['published_at'] or 'unpublished'})")
    print()
    g = rep["github"]
    if "_error" not in g:
        print(f"GitHub repo: stars {g.get('stargazers_count', 0)} · forks {g.get('forks_count', 0)} "
              f"· watchers {g.get('subscribers_count', 0)} · open issues {g.get('open_issues_count', 0)}")
    tr = rep["traffic"]
    for label, title in [("repo", "repo"), ("homebrew_tap", "Homebrew tap"), ("scoop_bucket", "Scoop bucket")]:
        v = tr.get(label, {}).get("views_14d", {})
        c = tr.get(label, {}).get("clones_14d", {})
        if isinstance(v, dict) and isinstance(c, dict):
            print(f"  {title:<14} 14d views: {v.get('count', '?')} ({v.get('uniques', '?')} unique) · "
                  f"clones: {c.get('count', '?')} ({c.get('uniques', '?')} unique)")
    print(f"  Homebrew analytics: {rep['homebrew_analytics']}")
    print(f"  Go module versions: {', '.join(rep['go_proxy_versions']) or 'none'}")
    print(f"  Go download stats: {rep['go_download_stats']}")
    if previous:
        d = rep["release_downloads_total"] - previous.get("release_downloads_total", 0)
        print(f"\nSince previous snapshot ({previous.get('generated_at')}): {d:+d} release asset downloads")
    print()
    print("Notes:")
    for n in rep["notes"]:
        print(f"  - {n}")


def main():
    ap = argparse.ArgumentParser(description="Aggregate toolkitbox usage/download report (no telemetry)")
    ap.add_argument("--json", action="store_true", help="print JSON")
    ap.add_argument("--save", metavar="DIR", help="store an aggregate snapshot JSON in DIR for trend history")
    args = ap.parse_args()
    rep = build_report()
    previous = find_previous(args.save) if args.save else None
    if args.save:
        os.makedirs(args.save, exist_ok=True)
        stamp = dt.datetime.now(dt.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
        path = os.path.join(args.save, f"usage-{stamp}.json")
        with open(path, "w", encoding="utf-8") as fh:
            json.dump(rep, fh, indent=2)
            fh.write("\n")
        print(f"Saved snapshot: {path}", file=sys.stderr)
    if args.json:
        print(json.dumps(rep, indent=2))
    else:
        print_report(rep, previous)


if __name__ == "__main__":
    main()
