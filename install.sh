#!/bin/sh
set -eu

REPO="yethusoe91/Khinetic"
BIN_DIR="${KHINETIC_BIN_DIR:-$HOME/.local/bin}"
VERSION="${KHINETIC_VERSION:-latest}"

fail() { echo "khinetic install: $*" >&2; exit 1; }

[ "$(uname -s)" = "Darwin" ] || fail "Khinetic runs on macOS only."
case "$(uname -m)" in
  arm64) ARCH=arm64 ;;
  x86_64) ARCH=amd64 ;;
  *) fail "unsupported CPU: $(uname -m)" ;;
esac

if [ -n "${KHINETIC_BASE_URL:-}" ]; then
  BASE="$KHINETIC_BASE_URL"
elif [ "$VERSION" = "latest" ]; then
  BASE="https://github.com/$REPO/releases/latest/download"
else
  BASE="https://github.com/$REPO/releases/download/$VERSION"
fi
ASSET="khinetic-darwin-$ARCH.tar.gz"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
echo "Downloading $ASSET ($VERSION)…"
curl -fsSL "$BASE/$ASSET" -o "$TMP/$ASSET" || fail "download failed: $BASE/$ASSET"
curl -fsSL "$BASE/checksums.txt" -o "$TMP/checksums.txt" || fail "could not download checksums.txt"
(cd "$TMP" && grep " $ASSET\$" checksums.txt | shasum -a 256 -c - >/dev/null) || fail "checksum mismatch for $ASSET"
tar -xzf "$TMP/$ASSET" -C "$TMP"

mkdir -p "$BIN_DIR"
install -m 755 "$TMP/khinetic" "$BIN_DIR/khinetic"
xattr -d com.apple.quarantine "$BIN_DIR/khinetic" 2>/dev/null || true
echo "Installed $("$BIN_DIR/khinetic" version) to $BIN_DIR/khinetic"

"$BIN_DIR/khinetic" install "$@"

case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *) echo "Tip: add $BIN_DIR to your PATH to run \`khinetic\` from any folder:"
     echo "  echo 'export PATH=\"$BIN_DIR:\$PATH\"' >> ~/.zshrc" ;;
esac
