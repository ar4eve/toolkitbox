#!/bin/sh
# Install the toolkitbox prebuilt binary for macOS or Linux.
# Usage:
#   curl -fsSL https://github.com/ar4eve/toolkitbox/releases/latest/download/install.sh | sh
#   sh install.sh --version v0.2.0 --dir "$HOME/.local/bin"

set -eu

REPO="ar4eve/toolkitbox"
VERSION="latest"
INSTALL_DIR="${HOME}/.local/bin"

usage() {
  cat <<'EOF'
Install toolkitbox from GitHub Releases.

Options:
  --version <tag|latest>   Release tag to install (default: latest)
  --dir <path>             Install directory (default: ~/.local/bin)
  -h, --help               Show this help

Environment:
  TOOLKITBOX_BASE_URL      Override the release download base URL
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --version)
      [ $# -ge 2 ] || { echo "error: --version needs a value" >&2; exit 2; }
      VERSION="$2"
      shift 2
      ;;
    --version=*)
      VERSION="${1#--version=}"
      shift
      ;;
    --dir)
      [ $# -ge 2 ] || { echo "error: --dir needs a value" >&2; exit 2; }
      INSTALL_DIR="$2"
      shift 2
      ;;
    --dir=*)
      INSTALL_DIR="${1#--dir=}"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "error: unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

case "$(uname -s)" in
  Darwin) os="darwin" ;;
  Linux) os="linux" ;;
  *)
    echo "error: unsupported operating system: $(uname -s)" >&2
    echo "Supported: macOS, Linux. On Windows, download the .exe asset from GitHub Releases." >&2
    exit 1
    ;;
esac

case "$(uname -m)" in
  arm64|aarch64) arch="arm64" ;;
  x86_64|amd64) arch="amd64" ;;
  *)
    echo "error: unsupported architecture: $(uname -m)" >&2
    exit 1
    ;;
esac

if [ -n "${TOOLKITBOX_BASE_URL:-}" ]; then
  base="$TOOLKITBOX_BASE_URL"
elif [ "$VERSION" = "latest" ]; then
  base="https://github.com/${REPO}/releases/latest/download"
else
  base="https://github.com/${REPO}/releases/download/${VERSION}"
fi

asset="toolkitbox-${os}-${arch}"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/toolkitbox-install.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT INT TERM

download() {
  url="$1"
  dest="$2"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$url" -o "$dest"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$dest" "$url"
  else
    echo "error: curl or wget is required" >&2
    exit 1
  fi
}

echo "Downloading ${asset} (${VERSION})..."
download "${base}/${asset}" "${tmp}/${asset}"
checksums_ok=0
if download "${base}/checksums.txt" "${tmp}/checksums.txt" 2>/dev/null; then
  expected="$(awk -v a="$asset" '$2 == a || $2 == "*"a { print $1; exit }' "${tmp}/checksums.txt")"
  if [ -n "$expected" ]; then
    if command -v sha256sum >/dev/null 2>&1; then
      actual="$(sha256sum "${tmp}/${asset}" | awk '{print $1}')"
    elif command -v shasum >/dev/null 2>&1; then
      actual="$(shasum -a 256 "${tmp}/${asset}" | awk '{print $1}')"
    else
      actual=""
      echo "warning: no sha256 tool found; skipping checksum verification" >&2
    fi
    if [ -n "$actual" ]; then
      if [ "$actual" != "$expected" ]; then
        echo "error: checksum mismatch for ${asset}" >&2
        echo "expected: ${expected}" >&2
        echo "actual:   ${actual}" >&2
        exit 1
      fi
      checksums_ok=1
      echo "Checksum verified."
    fi
  fi
fi
if [ "$checksums_ok" -eq 0 ]; then
  echo "warning: checksums.txt was not available; proceeding without verification" >&2
fi

mkdir -p "$INSTALL_DIR"
chmod 0755 "${tmp}/${asset}"
mv -f "${tmp}/${asset}" "${INSTALL_DIR}/toolkitbox"
echo "Installed toolkitbox to ${INSTALL_DIR}/toolkitbox"

case ":${PATH}:" in
  *":${INSTALL_DIR}:"*) ;;
  *)
    echo "Note: ${INSTALL_DIR} is not on your PATH. Add it in your shell profile, for example:"
    echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
    ;;
esac

"${INSTALL_DIR}/toolkitbox" --version || true
