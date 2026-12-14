#!/bin/sh
# OCBT Community installer for macOS and Linux.
#
#   curl -fsSL https://github.com/onyet/ocbt-community/releases/latest/download/install.sh | sh
#
# Environment:
#   OCBT_VERSION   version to install, for example 0.1.0 (default: latest release)
#   OCBT_PREFIX    install directory (default: /usr/local/bin when writable, else ~/.local/bin)
#   OCBT_BASE_URL  download location of the release files (for mirrors and offline tests)
set -eu

REPO="onyet/ocbt-community"

say() { printf '%s\n' "$*"; }
fail() { printf 'Gagal: %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

if have curl; then
  fetch() { curl -fsSL "$1" -o "$2"; }
elif have wget; then
  fetch() { wget -q "$1" -O "$2"; }
else
  fail "curl atau wget diperlukan"
fi

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) fail "sistem operasi $(uname -s) tidak didukung oleh skrip ini; di Windows gunakan install.ps1" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) fail "arsitektur $(uname -m) tidak didukung" ;;
esac

version="${OCBT_VERSION:-}"
version="${version#v}"
if [ -z "$version" ]; then
  base="${OCBT_BASE_URL:-https://github.com/$REPO/releases/latest/download}"
else
  base="${OCBT_BASE_URL:-https://github.com/$REPO/releases/download/v$version}"
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM

say "Mengunduh daftar checksum…"
fetch "$base/SHA256SUMS" "$tmp/SHA256SUMS" || fail "tidak dapat mengunduh $base/SHA256SUMS"
pattern="_${os}_${arch}.tar.gz"
line="$(grep "$pattern\$" "$tmp/SHA256SUMS" | head -n 1 || true)"
[ -n "$line" ] || fail "rilis ini tidak memiliki paket untuk $os/$arch"
expected="${line%% *}"
archive="${line##* }"

say "Mengunduh ${archive}…"
fetch "$base/$archive" "$tmp/$archive" || fail "tidak dapat mengunduh $archive"

if have sha256sum; then
  actual="$(sha256sum "$tmp/$archive" | cut -d ' ' -f 1)"
elif have shasum; then
  actual="$(shasum -a 256 "$tmp/$archive" | cut -d ' ' -f 1)"
else
  fail "sha256sum atau shasum diperlukan untuk memeriksa unduhan"
fi
[ "$actual" = "$expected" ] || fail "checksum tidak cocok; unduhan dibatalkan"

tar -xzf "$tmp/$archive" -C "$tmp" ocbt || fail "paket tidak berisi berkas ocbt"
chmod 755 "$tmp/ocbt"

prefix="${OCBT_PREFIX:-}"
sudo=""
if [ -z "$prefix" ]; then
  if [ -w /usr/local/bin ]; then
    prefix=/usr/local/bin
  elif [ "$(id -u)" != 0 ] && have sudo && [ -t 1 ] && [ -e /dev/tty ]; then
    prefix=/usr/local/bin
    sudo=sudo
  else
    prefix="$HOME/.local/bin"
  fi
fi
$sudo mkdir -p "$prefix"
$sudo install -m 755 "$tmp/ocbt" "$prefix/ocbt" 2>/dev/null || $sudo cp "$tmp/ocbt" "$prefix/ocbt"
# A binary downloaded by a browser carries the macOS quarantine flag; curl does not set it.
if [ "$os" = darwin ] && have xattr; then xattr -d com.apple.quarantine "$prefix/ocbt" 2>/dev/null || true; fi

say ""
say "OCBT Community terpasang di $prefix/ocbt"
"$prefix/ocbt" version || true
case ":$PATH:" in
  *":$prefix:"*) ;;
  *) say ""; say "Tambahkan $prefix ke PATH, misalnya: export PATH=\"$prefix:\$PATH\"" ;;
esac
say ""
say "Mulai dengan:  ocbt"
say "Server tanpa GUI:  ocbt serve --host 0.0.0.0 --port 8080 --data-dir /var/lib/ocbt"
