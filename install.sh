#!/bin/sh
# Installs or updates agentrec from the GitHub releases (Linux and macOS).
#
#   curl -fsSL https://raw.githubusercontent.com/darley-raffael/agentrec/main/install.sh | sh
#
# Environment:
#   AGENTREC_VERSION      version to install, e.g. 0.2.0 or v0.2.0 (default: latest)
#   AGENTREC_INSTALL_DIR  where to put the binary (default: $HOME/.local/bin)
set -eu

repo="darley-raffael/agentrec"
dir="${AGENTREC_INSTALL_DIR:-$HOME/.local/bin}"

fail() { echo "agentrec install: $*" >&2; exit 1; }
need() { command -v "$1" >/dev/null 2>&1 || fail "$1 is required"; }
need curl
need tar
need uname

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) fail "unsupported system $(uname -s); on Windows use install.ps1" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) fail "unsupported architecture $(uname -m)" ;;
esac

version="${AGENTREC_VERSION:-}"
if [ -z "$version" ]; then
  # the "latest" page redirects to .../releases/tag/vX.Y.Z
  url=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest") ||
    fail "cannot reach GitHub"
  version="${url##*/}"
fi
version="${version#v}"
case "$version" in
  [0-9]*.[0-9]*.[0-9]*) ;;
  *) fail "could not find the latest version (got '$version')" ;;
esac

current=""
if [ -x "$dir/agentrec" ]; then
  current=$("$dir/agentrec" version 2>/dev/null | awk '{print $2}') || current=""
fi
if [ "$current" = "$version" ]; then
  echo "agentrec $version is already installed in $dir"
  exit 0
fi

archive="agentrec_${version}_${os}_${arch}.tar.gz"
base="https://github.com/$repo/releases/download/v$version"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "Downloading agentrec $version ($os/$arch)..."
curl -fsSL -o "$tmp/$archive" "$base/$archive" || fail "download failed: $base/$archive"
curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt" || fail "download failed: $base/checksums.txt"

expected=$(awk -v f="$archive" '$2 == f {print $1}' "$tmp/checksums.txt")
[ -n "$expected" ] || fail "$archive is not listed in checksums.txt"
if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$tmp/$archive" | awk '{print $1}')
else
  actual=$(shasum -a 256 "$tmp/$archive" | awk '{print $1}')
fi
[ "$expected" = "$actual" ] || fail "checksum mismatch for $archive"

tar -xzf "$tmp/$archive" -C "$tmp" agentrec
mkdir -p "$dir"
# write next to the target and rename, so a running agentrec is not corrupted
cp "$tmp/agentrec" "$dir/.agentrec.new"
chmod 755 "$dir/.agentrec.new"
mv -f "$dir/.agentrec.new" "$dir/agentrec"

if [ -n "$current" ]; then
  echo "agentrec updated from $current to $version in $dir"
else
  echo "agentrec $version installed in $dir"
fi
case ":$PATH:" in
  *":$dir:"*) ;;
  *) echo "Note: $dir is not in your PATH; add it to your shell profile." ;;
esac
