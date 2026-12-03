#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
VERSION="${KHINETIC_VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
OUT=desktop/src-tauri/binaries
mkdir -p "$OUT"
build() {
  CGO_ENABLED=0 GOOS=darwin GOARCH="$1" go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$OUT/khinetic-$2" .
}
if [ "${UNIVERSAL:-}" = 1 ]; then
  build arm64 aarch64-apple-darwin
  build amd64 x86_64-apple-darwin
  lipo -create -output "$OUT/khinetic-universal-apple-darwin" "$OUT/khinetic-aarch64-apple-darwin" "$OUT/khinetic-x86_64-apple-darwin"
else
  case "$(uname -m)" in
    arm64) build arm64 aarch64-apple-darwin ;;
    *) build amd64 x86_64-apple-darwin ;;
  esac
fi
echo "server $VERSION -> $OUT"
