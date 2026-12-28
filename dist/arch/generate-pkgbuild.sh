#!/usr/bin/env bash

set -euo pipefail

if [ $# -lt 1 ]; then
  echo "Usage: $0 <version> [--out <dir>] [--bin]"
  echo "  version — e.g. v0.4.0"
  echo "  --out   — write files to directory instead of stdout"
  echo "  --bin   — the ytmgo-bin package: ship the released binary"
  exit 1
fi

VERSION="${1#v}"
TAG="v$VERSION"
OUT_DIR=""
BIN=0

shift
while [ $# -gt 0 ]; do
  case "$1" in
    --out) OUT_DIR="$2"; shift 2 ;;
    --bin) BIN=1; shift ;;
    *) echo "Unknown arg: $1"; exit 1 ;;
  esac
done

DEPENDS=(mpv yt-dlp ffmpeg cava)
MAKEDEPENDS=("go>=1.25")

TARBALL="https://github.com/anas1412/ytmgo/archive/$TAG.tar.gz"

if [ "$BIN" = 1 ]; then
  REL="https://github.com/anas1412/ytmgo/releases/download/$TAG"
  RAW="https://raw.githubusercontent.com/anas1412/ytmgo/$TAG"

  sidecar() {
    curl -fsSL "$REL/$1.sha256" | cut -d' ' -f1
  }
  hash_of() {
    curl -fsSL "$1" | sha256sum | cut -d' ' -f1
  }

  echo "Fetching checksums for $TAG …" >&2
  SHA_X86="$(sidecar ytmgo_Linux_x86_64.tar.gz)"
  SHA_ARM="$(sidecar ytmgo_Linux_arm64.tar.gz)"
  SHA_ICON="$(hash_of "$RAW/ytmgo-icon.png")"
  SHA_LICENSE="$(hash_of "$RAW/LICENSE")"
  EMPTY="$(printf '' | sha256sum | cut -d' ' -f1)"
  for pair in "x86_64:$SHA_X86" "arm64:$SHA_ARM" "icon:$SHA_ICON" "license:$SHA_LICENSE"; do
    v="${pair#*:}"
    if [ -z "$v" ] || [ "$v" = "$EMPTY" ]; then
      echo "error: no checksum for ${pair%%:*} — is the release for $TAG published?" >&2
      exit 1
    fi
  done
  echo "  x86_64 $SHA_X86" >&2
  echo "  arm64  $SHA_ARM" >&2

  read -r -d '' PKGBUILD << PKGBUILD_BIN_EOF || true
# Maintainer: Anas <anas1412@github>

pkgname=ytmgo-bin
pkgver=$VERSION
pkgrel=1
pkgdesc="A terminal-based YouTube Music client — search, download, queue, and play music from the keyboard (binary release)"
arch=('x86_64' 'aarch64')
url="https://github.com/anas1412/ytmgo"
license=('MIT')
depends=($(printf "'%s' " "${DEPENDS[@]}" | sed 's/ $//'))
provides=('ytmgo')
conflicts=('ytmgo')
options=('!strip' '!debug')
source=("\$pkgname-\$pkgver-icon.png::$RAW/ytmgo-icon.png"
        "\$pkgname-\$pkgver-LICENSE::$RAW/LICENSE")
source_x86_64=("\$pkgname-\$pkgver-x86_64.tar.gz::\$url/releases/download/v\$pkgver/ytmgo_Linux_x86_64.tar.gz")
source_aarch64=("\$pkgname-\$pkgver-aarch64.tar.gz::\$url/releases/download/v\$pkgver/ytmgo_Linux_arm64.tar.gz")
sha256sums=('$SHA_ICON'
            '$SHA_LICENSE')
sha256sums_x86_64=('$SHA_X86')
sha256sums_aarch64=('$SHA_ARM')

check() {
  cd "\$srcdir"
  ./ytmgo --version 2>&1 | grep -q "v\$pkgver"
}

package() {
  cd "\$srcdir"
  install -Dm755 ytmgo "\$pkgdir/usr/bin/ytmgo"
  install -Dm644 "\$pkgname-\$pkgver-icon.png" "\$pkgdir/usr/share/icons/hicolor/256x256/apps/ytmgo.png"
  install -Dm644 "\$pkgname-\$pkgver-LICENSE" "\$pkgdir/usr/share/licenses/\$pkgname/LICENSE"
  install -Dm644 /dev/stdin "\$pkgdir/usr/share/applications/ytmgo.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=ytmgo
Comment=YouTube Music from the Terminal
Exec=ytmgo
Icon=ytmgo
Terminal=true
Categories=AudioVideo;Audio;Music;Player;
Keywords=music;youtube;player;terminal;tui;audio;
StartupNotify=false
EOF
}
PKGBUILD_BIN_EOF

  read -r -d '' SRCINFO << SRCINFO_BIN_EOF || true
pkgbase = ytmgo-bin
	pkgdesc = A terminal-based YouTube Music client — search, download, queue, and play music from the keyboard (binary release)
	pkgver = $VERSION
	pkgrel = 1
	url = https://github.com/anas1412/ytmgo
	arch = x86_64
	arch = aarch64
	license = MIT
$(printf '\tdepends = %s\n' "${DEPENDS[@]}")
	provides = ytmgo
	conflicts = ytmgo
	options = !strip
	options = !debug
	source = ytmgo-bin-$VERSION-icon.png::$RAW/ytmgo-icon.png
	source = ytmgo-bin-$VERSION-LICENSE::$RAW/LICENSE
	sha256sums = $SHA_ICON
	sha256sums = $SHA_LICENSE
	source_x86_64 = ytmgo-bin-$VERSION-x86_64.tar.gz::$REL/ytmgo_Linux_x86_64.tar.gz
	sha256sums_x86_64 = $SHA_X86
	source_aarch64 = ytmgo-bin-$VERSION-aarch64.tar.gz::$REL/ytmgo_Linux_arm64.tar.gz
	sha256sums_aarch64 = $SHA_ARM

pkgname = ytmgo-bin
SRCINFO_BIN_EOF

else

echo "Hashing $TARBALL …" >&2
SHA256="$(curl -fsSL "$TARBALL" | sha256sum | cut -d' ' -f1)"
if [ -z "$SHA256" ] || [ "$SHA256" = "$(printf '' | sha256sum | cut -d' ' -f1)" ]; then
  echo "error: could not hash $TARBALL — refusing to generate a package that verifies nothing" >&2
  exit 1
fi
echo "  sha256 $SHA256" >&2

read -r -d '' PKGBUILD << PKGBUILD_EOF || true
# Maintainer: Anas <anas1412@github>

pkgname=ytmgo
pkgver=$VERSION
pkgrel=1
pkgdesc="A terminal-based YouTube Music client — search, download, queue, and play music from the keyboard"
arch=('x86_64' 'aarch64')
url="https://github.com/anas1412/ytmgo"
license=('MIT')
depends=($(printf "'%s' " "${DEPENDS[@]}" | sed 's/ $//'))
makedepends=($(printf "'%s' " "${MAKEDEPENDS[@]}" | sed 's/ $//'))
source=("\$url/archive/v\$pkgver.tar.gz")
sha256sums=('$SHA256')

build() {
  cd "\$srcdir/\$pkgname-\$pkgver"
  CGO_ENABLED=0 go build \\
    -trimpath \\
    -ldflags="-s -w -X ytmgo/internal/version.Version=v\$pkgver" \\
    -o ytmgo .
}

check() {
  cd "\$srcdir/\$pkgname-\$pkgver"
  ./ytmgo --version 2>&1 | grep -q "v\$pkgver"
}

package() {
  cd "\$srcdir/\$pkgname-\$pkgver"
  install -Dm755 ytmgo "\$pkgdir/usr/bin/ytmgo"
  install -Dm644 ytmgo-icon.png "\$pkgdir/usr/share/icons/hicolor/256x256/apps/ytmgo.png"
  install -Dm644 LICENSE "\$pkgdir/usr/share/licenses/\$pkgname/LICENSE"
  install -Dm644 /dev/stdin "\$pkgdir/usr/share/applications/ytmgo.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=ytmgo
Comment=YouTube Music from the Terminal
Exec=ytmgo
Icon=ytmgo
Terminal=true
Categories=AudioVideo;Audio;Music;Player;
Keywords=music;youtube;player;terminal;tui;audio;
StartupNotify=false
EOF
}
PKGBUILD_EOF

read -r -d '' SRCINFO << SRCINFO_EOF || true
pkgbase = ytmgo
	pkgdesc = A terminal-based YouTube Music client — search, download, queue, and play music from the keyboard
	pkgver = $VERSION
	pkgrel = 1
	url = https://github.com/anas1412/ytmgo
	arch = x86_64
	arch = aarch64
	license = MIT
$(printf '\tmakedepends = %s\n' "${MAKEDEPENDS[@]}")
$(printf '\tdepends = %s\n' "${DEPENDS[@]}")
	source = https://github.com/anas1412/ytmgo/archive/v$VERSION.tar.gz
	sha256sums = $SHA256

pkgname = ytmgo
SRCINFO_EOF

fi

if [ -n "$OUT_DIR" ]; then
  mkdir -p "$OUT_DIR"
  echo "$PKGBUILD" > "$OUT_DIR/PKGBUILD"
  echo "$SRCINFO" > "$OUT_DIR/.SRCINFO"
  echo "Generated for v$VERSION:"
  echo "  $OUT_DIR/PKGBUILD"
  echo "  $OUT_DIR/.SRCINFO"
else
  echo "============================================"
  echo " PKGBUILD"
  echo "============================================"
  echo "$PKGBUILD"
  echo ""
  echo "============================================"
  echo " .SRCINFO"
  echo "============================================"
  echo "$SRCINFO"
fi
