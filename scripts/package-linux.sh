#!/bin/sh
# Build Linux .deb and .rpm packages for a release using nfpm.
# Usage: VERSION=0.2.1 BIN=path/to/toolkitbox-linux-amd64 ARCH=amd64 scripts/package-linux.sh
set -eu
VERSION="${VERSION:?VERSION is required}"
BIN="${BIN:?BIN is required}"
ARCH="${ARCH:?ARCH is required}"
OUT="${OUT:-dist}"
mkdir -p "$OUT"
if command -v nfpm >/dev/null 2>&1; then
  nfpm="nfpm"
else
  nfpm="go run github.com/goreleaser/nfpm/v2/cmd/nfpm@latest"
fi
cfg="$(mktemp "${TMPDIR:-/tmp}/toolkitbox-nfpm.XXXXXX.yaml")"
trap 'rm -f "$cfg"' EXIT INT TERM
sed -e "s|__VERSION__|${VERSION}|g" -e "s|__ARCH__|${ARCH}|g" -e "s|__BIN__|${BIN}|g" packaging/nfpm.yaml > "$cfg"
$nfpm package --config "$cfg" --packager deb --target "$OUT/"
$nfpm package --config "$cfg" --packager rpm --target "$OUT/"
