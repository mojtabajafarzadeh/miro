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
  aarch64|arm64)
    if [ "$OS" = "linux" ]; then ARCH="arm64"; else err "no darwin/arm64 release binary available"; exit 1; fi
    ;;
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
chmod +x "$TMP/miro"

mkdir -p "$DEST"
mv "$TMP/miro" "$DEST/miro"

printf '\nInstalled miro %s -> %s/miro\n' "$VERSION" "$DEST"
case ":$PATH:" in
  *":$DEST:"*) ;;
  *) printf 'Note: %s is not in your PATH. Add it:\n  export PATH="%s:$PATH"\n' "$DEST" "$DEST" ;;
esac
printf 'Run: miro\n'
