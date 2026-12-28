#!/usr/bin/env python3
"""Generate docs/changelog.html and the homepage latest-release block.

Usage:
  python3 scripts/generate_changelog_page.py
  python3 scripts/generate_changelog_page.py --check
"""
import html
import re
import sys
from pathlib import Path

from release_notes import REPO, SITE, parse_changelog

ROOT = Path(__file__).resolve().parent.parent
DOCS = ROOT / "docs"
CSS_VERSION = "20261228-changelog"

# Reuse the site chrome so generated pages match the hand-maintained docs.
PAGE_HEAD = f"""<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <script>document.documentElement.dataset.theme = new URLSearchParams(location.search).get('theme') === 'light' ? 'light' : 'dark';</script>
  <title>Changelog · Toolkitbox</title>
  <meta name="description" content="Release notes and versioned changes for toolkitbox, generated from CHANGELOG.md.">
  <link rel="canonical" href="{SITE}/changelog.html">
  <link rel="icon" href="favicon.svg" type="image/svg+xml">
  <link rel="stylesheet" href="assets/site.css?v={CSS_VERSION}">
  <meta name="theme-color" content="#0b0f14">
</head>
<body>
  <a class="skip" href="#main">Skip to content</a>
  <header>
    <div class="wrap nav">
      <a class="brand" href="index.html" aria-label="Toolkitbox home">
        <img src="assets/favicon.svg" alt="" width="24" height="24">
        <span>toolkitbox</span>
      </a>
      <button class="menu-btn" id="menu-toggle" type="button" aria-expanded="false" aria-controls="nav-links">Menu</button>
      <nav class="nav-links" id="nav-links" aria-label="Main navigation">
        <a href="index.html#demo">Demo</a><a href="index.html#install">Install</a><a href="index.html#how">Why toolkitbox</a><a href="index.html#features">Features</a><a href="index.html#agents">Works with</a><a href="guides.html">Docs</a><button class="theme-toggle" id="site-theme-toggle" type="button" aria-label="Switch to light theme">Light</button><a class="nav-pill" href="https://github.com/{REPO}">GitHub</a>
      </nav>
    </div>
  </header>
  <div class="wrap docs-layout">
    <aside class="docs-side" aria-label="Documentation navigation">
      <h2>Documentation</h2>
      <nav class="docs-nav">
        <a href="guides.html">Docs home</a><a href="quickstart.html">Quickstart</a><a href="changelog.html" aria-current="page">Changelog</a><a href="security.html">Safety and privacy</a><a href="catalog.html">Catalog and gateways</a><a href="faq.html">FAQ</a><a href="privacy.html">Privacy policy</a>
        <div class="docs-ext">
          <a href="https://github.com/{REPO}#readme">README</a>
          <a href="https://github.com/{REPO}/blob/main/CHANGELOG.md">CHANGELOG.md</a>
          <a href="https://github.com/{REPO}/releases">Releases</a>
          <a href="https://github.com/{REPO}/blob/main/docs/ai-assistant.md">AI design</a>
        </div>
      </nav>
    </aside>

    <main id="main" class="docs-main">

<p class="eyebrow">Releases</p>
<h1>Changelog</h1>
<p class="lead">Every toolkitbox release, generated from <a href="https://github.com/{REPO}/blob/main/CHANGELOG.md">CHANGELOG.md</a>. Download binaries, Linux packages, checksums, and the install script from <a href="https://github.com/{REPO}/releases">GitHub Releases</a>.</p>
"""

PAGE_FOOT = """    </main>
  </div>
  <footer>
    <div class="wrap">
      <div class="footer-top">
        <div>Apache License 2.0 · Copyright 2026 Ambar Agrawal</div>
        <div class="footer-links">
          <a href="index.html">Home</a>
          <a href="guides.html">Docs</a>
          <a href="quickstart.html">Quickstart</a>
          <a href="changelog.html">Changelog</a>
          <a href="security.html">Safety</a>
          <a href="privacy.html">Privacy</a>
          <a href="https://github.com/{repo}">GitHub</a>
          <a href="https://github.com/{repo}/releases">Releases</a>
          <a href="https://github.com/sponsors/ar4eve">Sponsor</a>
        </div>
      </div>
      <div class="footer-bottom">toolkitbox v{version} · local-first · no analytics, cookies, or local storage on this site</div>
    </div>
  </footer>
  <script src="assets/site.js?v=20261227-theme" defer></script>
</body>
</html>
"""


def inline_md(text):
    text = html.escape(text)
    text = re.sub(r"`([^`]+)`", r"<code>\1</code>", text)
    text = re.sub(r"\*\*([^*]+)\*\*", r"<strong>\1</strong>", text)
    text = re.sub(r"\[([^\]]+)\]\((https?://[^)]+)\)", r'<a href="\2">\1</a>', text)
    return text


def render_body(body):
    lines = body.splitlines()
    out = []
    para = []
    items = []
    in_category_internal = False

    def flush_para():
        nonlocal para
        if para:
            out.append("<p>" + inline_md(" ".join(x.strip() for x in para)) + "</p>")
            para = []

    def flush_items():
        nonlocal items
        if items:
            out.append("<ul>")
            for item in items:
                out.append("  <li>" + inline_md(" ".join(x.strip() for x in item)) + "</li>")
            out.append("</ul>")
            items = []

    for raw in lines:
        line = raw.rstrip()
        stripped = line.strip()
        if stripped.startswith("### "):
            flush_para()
            flush_items()
            cat = stripped[4:].strip()
            in_category_internal = cat.lower() == "internal"
            out.append(f'<h3 class="release-cat">{html.escape(cat)}</h3>')
            continue
        if stripped.startswith("- "):
            flush_para()
            items.append([stripped[2:]])
            continue
        if items and (raw.startswith("  ") or raw.startswith("\t")) and stripped:
            items[-1].append(stripped)
            continue
        if not stripped:
            flush_para()
            flush_items()
            continue
        if items:
            flush_items()
        para.append(stripped)
    flush_para()
    flush_items()
    # Keep the variable meaningful for linters and future category-specific
    # rendering without changing output.
    _ = in_category_internal
    return "\n".join(out)


def top_bullets(body, max_bullets=3):
    bullets = []
    category = ""
    current = None

    def flush():
        nonlocal current
        if current is not None:
            bullets.append(" ".join(current))
            current = None

    for raw in body.splitlines():
        stripped = raw.strip()
        if stripped.startswith("### "):
            flush()
            category = stripped[4:].strip()
            continue
        if stripped.startswith("- "):
            flush()
            if category.lower() not in {"internal", "documentation"} and len(bullets) < max_bullets:
                current = [stripped[2:].strip()]
            continue
        if current is not None:
            if (raw.startswith("  ") or raw.startswith("\t")) and stripped:
                current.append(stripped)
            elif not stripped:
                flush()
        if len(bullets) >= max_bullets and current is None:
            break
    flush()
    return bullets[:max_bullets]


def render_changelog(sections, latest_version):
    parts = []
    for i, sec in enumerate(sections):
        version, date, body = sec["version"], sec["date"], sec["body"]
        badge = ' <span class="release-badge">Latest</span>' if i == 0 else ""
        parts.append(
            f'<section class="release" id="v{html.escape(version)}">\n'
            f'  <div class="release-head"><h2>v{html.escape(version)}</h2>'
            f' <span class="release-date">{html.escape(date)}</span>{badge}</div>\n'
            f'{render_body(body)}\n'
            f'  <p class="release-links"><a href="https://github.com/{REPO}/releases/tag/v{html.escape(version)}">GitHub release</a>'
            + (f' · <a href="changelog.html#v{html.escape(sections[i - 1]["version"])}">Newer release</a>' if i > 0 else "")
            + (" · <a href=\"changelog.html#v" + html.escape(sections[i + 1]["version"]) + "\">Previous release</a>" if i + 1 < len(sections) else "")
            + "</p>\n</section>"
        )
    body_html = "\n".join(parts)
    page = PAGE_HEAD + body_html + "\n\n" + PAGE_FOOT.format(repo=REPO, version=html.escape(latest_version))
    return page


def render_latest_block(latest):
    version = html.escape(latest["version"])
    date = html.escape(latest["date"])
    bullets = top_bullets(latest["body"])
    items = "\n".join(f"            <li>{inline_md(b)}</li>" for b in bullets)
    if items:
        summary = f'          <ul class="release-list">\n{items}\n          </ul>'
    else:
        summary = "          <p>Documentation and release-tooling updates for this release.</p>"
    return f"""<!-- LATEST-RELEASE:START -->
      <div class="support release-card">
        <div>
          <p class="release-kicker">Latest release · v{version} · {date}</p>
          <h2>What changed in v{version}</h2>
{summary}
        </div>
        <div class="cta">
          <a class="btn btn-primary" href="changelog.html#v{version}">Read release notes</a>
          <a class="btn" href="https://github.com/{REPO}/releases/tag/v{version}">Download v{version}</a>
        </div>
      </div>
<!-- LATEST-RELEASE:END -->"""


def update_index(index_html, latest):
    start = "<!-- LATEST-RELEASE:START -->"
    end = "<!-- LATEST-RELEASE:END -->"
    a = index_html.find(start)
    b = index_html.find(end)
    if a < 0 or b < 0 or b < a:
        raise SystemExit("docs/index.html is missing LATEST-RELEASE markers")
    block = render_latest_block(latest)
    return index_html[:a] + block + index_html[b + len(end):]


def main():
    check = "--check" in sys.argv[1:]
    changelog = (ROOT / "CHANGELOG.md").read_text()
    sections = [s for s in parse_changelog(changelog) if s["date"]]
    if not sections:
        raise SystemExit("CHANGELOG.md has no released versions")
    latest = sections[0]
    generated = {
        DOCS / "changelog.html": render_changelog(sections, latest["version"]),
        DOCS / "index.html": update_index((DOCS / "index.html").read_text(), latest),
    }
    stale = []
    for path, content in generated.items():
        if check:
            if not path.exists() or path.read_text() != content:
                stale.append(path.relative_to(ROOT))
        else:
            path.write_text(content)
            print(f"wrote {path.relative_to(ROOT)}")
    if check and stale:
        print("stale generated files: " + ", ".join(str(p) for p in stale), file=sys.stderr)
        print("run: python3 scripts/generate_changelog_page.py", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
