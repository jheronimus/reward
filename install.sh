#!/bin/sh
# Install reward from the latest GitHub release.
# Usage: curl -fsSL https://raw.githubusercontent.com/jheronimus/reward/main/install.sh | sh
set -eu

REPO="jheronimus/reward"
PREFIX="${PREFIX:-/usr/local}"

die() { echo "error: $*" >&2; exit 1; }

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
arch="$(uname -m)"
case "$arch" in
  x86_64|amd64) arch="amd64" ;;
  arm64|aarch64) arch="arm64" ;;
  *) die "unsupported architecture: $arch" ;;
esac
case "$os" in
  darwin|linux) ;;
  *) die "unsupported OS: $os (Windows users: download the .zip from https://github.com/$REPO/releases)" ;;
esac

name="reward_${os}_${arch}"
base="https://github.com/$REPO/releases/latest/download"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "==> Downloading $name.tar.gz"
curl -fsSL "$base/$name.tar.gz" -o "$tmp/$name.tar.gz" || \
  die "release asset not found (is $os/$arch supported?)"

if curl -fsSL "$base/$name.sha256" -o "$tmp/$name.sha256" 2>/dev/null; then
  echo "==> Verifying checksum"
  (cd "$tmp" && shasum -a 256 -c "$name.sha256" 2>/dev/null || sha256sum -c "$name.sha256") || \
    die "checksum mismatch"
fi

tar -xzf "$tmp/$name.tar.gz" -C "$tmp"

bindir="$PREFIX/bin"
if [ -w "$bindir" ]; then
  install -m 0755 "$tmp/$name/reward" "$bindir/reward"
else
  echo "==> $bindir not writable, trying sudo"
  sudo install -m 0755 "$tmp/$name/reward" "$bindir/reward"
fi

echo "==> Installed to $bindir/reward"
"$bindir/reward" --help >/dev/null 2>&1 || true
cat <<EOF

reward is installed. Launch the setup editor with:

  reward /path/to/bios.bin
EOF
