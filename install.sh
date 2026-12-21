#!/usr/bin/env bash
# miro installer — downloads the latest release binary and installs it.
# Usage:
#   bash <(curl -fsSL https://raw.githubusercontent.com/mojtabajafarzadeh/miro/main/install.sh)
# Environment overrides:
#   MIRO_INSTALL_DIR   install destination (default: ~/.local/bin)
#   MIRO_VERSION       release tag to install (default: latest)
set -euo pipefail

REPO="mojtabajafarzadeh/miro"
DEST="${MIRO_INSTALL_DIR:-$HOME/.local/bin}"

err() { printf 'error: %s\n' "$*" >&2; }

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$OS" in
  linux) ;;
  darwin) ;;
  *) err "unsupported operating system: $OS (supported: linux, darwin)"; exit 1 ;;
esac

ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) err "unsupported architecture: $ARCH"; exit 1 ;;
esac

ASSET="miro-${OS}-${ARCH}"
VERSION="${MIRO_VERSION:-}"
if [ -z "$VERSION" ]; then
  API="https://api.github.com/repos/${REPO}/releases/latest"
  VERSION="$(curl -fsSL "$API" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
  if [ -z "$VERSION" ]; then
    err "could not determine the latest release version"
    exit 1
  fi
fi

# The GitHub API may redirect; -L follows. For pinned versions the direct
# download URL is used so no API call is needed.
URL="https://github.com/${REPO}/releases/download/${VERSION}/${ASSET}"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

printf 'Downloading miro %s (%s)...\n' "$VERSION" "$ASSET"
curl -fsSL "$URL" -o "$TMP/miro" || { err "download failed"; exit 1; }

# Verify the binary against the release's sha256sums.txt before installing it.
# Releases v0.1.0-v0.1.7 predate sha256sums.txt: a 404 for those versions is
# warned about and skipped; every other failure still aborts the install.
SUMS_URL="https://github.com/${REPO}/releases/download/${VERSION}/sha256sums.txt"
SUMS_CODE="$(curl -sSL -w '%{http_code}' -o "$TMP/sha256sums.txt" "$SUMS_URL")" || SUMS_CODE="000"
SKIP_SUMS=""
if [ "$SUMS_CODE" = "404" ]; then
  case "$VERSION" in
    v0.1.[0-7]) SKIP_SUMS=1 ;;
  esac
fi
if [ -n "$SKIP_SUMS" ]; then
  printf 'warning: %s has no sha256sums.txt; skipping checksum verification\n' "$VERSION" >&2
elif [ "$SUMS_CODE" != "200" ]; then
  err "could not download $SUMS_URL (HTTP $SUMS_CODE)"
  exit 1
else
  EXPECTED="$(awk -v a="$ASSET" '$2 == a || $2 == "*"a { print $1; exit }' "$TMP/sha256sums.txt")"
  if [ -z "$EXPECTED" ]; then
    err "no checksum for $ASSET in sha256sums.txt"
    exit 1
  fi
  if command -v sha256sum >/dev/null 2>&1; then
    ACTUAL="$(sha256sum "$TMP/miro" | awk '{print $1}')"
  else
    ACTUAL="$(shasum -a 256 "$TMP/miro" | awk '{print $1}')"
  fi
  if [ "$EXPECTED" != "$ACTUAL" ]; then
    err "checksum mismatch for $ASSET (expected $EXPECTED, got $ACTUAL)"
    exit 1
  fi
fi
chmod +x "$TMP/miro"

mkdir -p "$DEST"
mv "$TMP/miro" "$DEST/miro"

printf '\nInstalled miro %s -> %s/miro\n' "$VERSION" "$DEST"
case ":$PATH:" in
  *":$DEST:"*) ;;
  *) printf 'Note: %s is not in your PATH. Add it:\n  export PATH="%s:$PATH"\n' "$DEST" "$DEST" ;;
esac
printf 'Run: miro\n'
