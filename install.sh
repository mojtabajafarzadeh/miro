#!/bin/sh
# miro installer — downloads the latest release binary and installs it.
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/mojtabajafarzadeh/miro/main/install.sh | sh
# Environment overrides:
#   MIRO_INSTALL_DIR   install destination (default: /usr/local/bin when possible, else ~/.local/bin)
#   MIRO_VERSION       release tag to install (default: latest)
set -eu

REPO="mojtabajafarzadeh/miro"

err() { printf 'error: %s\n' "$*" >&2; }
warn() { printf 'warning: %s\n' "$*" >&2; }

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
cleanup() { rm -rf "$TMP"; }
trap cleanup 0
trap 'cleanup; exit 1' HUP INT TERM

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

# Pick the destination before the final install. Nothing below uses sudo until
# the downloaded binary is verified.
USE_SUDO=0
if [ -n "${MIRO_INSTALL_DIR:-}" ]; then
  DEST="$MIRO_INSTALL_DIR"
elif [ "$(id -u)" = "0" ]; then
  DEST="/usr/local/bin"
elif command -v sudo >/dev/null 2>&1; then
  DEST="/usr/local/bin"
  USE_SUDO=1
else
  DEST="$HOME/.local/bin"
fi

INSTALLED=0
if [ "$USE_SUDO" = 1 ]; then
  printf 'Installing to %s requires sudo; you may be prompted for your password.\n' "$DEST"
  if sudo mkdir -p "$DEST" && sudo install -m 0755 "$TMP/miro" "$DEST/miro"; then
    INSTALLED=1
  else
    warn "sudo install failed; falling back to $HOME/.local/bin"
    DEST="$HOME/.local/bin"
    if mkdir -p "$DEST" && install -m 0755 "$TMP/miro" "$DEST/miro"; then
      INSTALLED=1
    fi
  fi
else
  if mkdir -p "$DEST" && install -m 0755 "$TMP/miro" "$DEST/miro"; then
    INSTALLED=1
  fi
fi
if [ "$INSTALLED" != 1 ]; then
  err "could not install miro to $DEST"
  exit 1
fi

printf '\nInstalled miro %s -> %s/miro\n' "$VERSION" "$DEST"

# An old ~/.local/bin/miro can shadow a new install elsewhere. Remove it only
# after a successful install, and only when it is a regular file that runs as
# miro; otherwise warn. Never touch it if the install failed.
OLD="$HOME/.local/bin/miro"
if [ "$DEST" != "$HOME/.local/bin" ]; then
  if [ -e "$OLD" ] || [ -L "$OLD" ]; then
    if [ -f "$OLD" ] && [ ! -L "$OLD" ] && "$OLD" -h 2>/dev/null | grep -q miro; then
      if rm -f "$OLD"; then
        printf 'Removed old copy %s\n' "$OLD"
      else
        warn "$OLD still exists and may shadow $DEST/miro; remove it manually"
      fi
    else
      warn "$OLD still exists and may shadow $DEST/miro; remove it manually"
    fi
  fi
fi

# For ~/.local/bin, make PATH work in a new terminal without a manual step.
if [ "$DEST" = "$HOME/.local/bin" ]; then
  case ":$PATH:" in
    *":$DEST:"*) ;;
    *)
      shell_name="${SHELL:-sh}"
      case "${shell_name##*/}" in
        bash) rc="$HOME/.bashrc"; line='export PATH="$HOME/.local/bin:$PATH"' ;;
        zsh) rc="$HOME/.zshrc"; line='export PATH="$HOME/.local/bin:$PATH"' ;;
        fish) rc="$HOME/.config/fish/config.fish"; line='fish_add_path "$HOME/.local/bin"' ;;
        *) rc="$HOME/.profile"; line='export PATH="$HOME/.local/bin:$PATH"' ;;
      esac
      rc_dir="${rc%/*}"
      if [ "$rc_dir" != "$rc" ]; then
        mkdir -p "$rc_dir" || warn "could not create $rc_dir"
      fi
      if [ -f "$rc" ] && grep -Fqx "$line" "$rc"; then
        printf 'PATH entry already present in %s\n' "$rc"
      else
        if [ -f "$rc" ] && [ -s "$rc" ] && [ -n "$(tail -c 1 "$rc" 2>/dev/null)" ]; then
          printf '\n' >> "$rc"
        fi
        if printf '%s\n' "$line" >> "$rc"; then
          printf 'Added %s to PATH in %s\n' "$DEST" "$rc"
        else
          warn "could not add $DEST to PATH in $rc"
        fi
      fi
      printf 'open a new terminal to use miro.\n'
      ;;
  esac
fi
printf 'Run: miro\n'
