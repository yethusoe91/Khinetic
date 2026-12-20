#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
TAG="${KHINETIC_VERSION:-$(git describe --tags --abbrev=0 2>/dev/null || echo v0.0.0)}"
APP_VERSION="${TAG#v}"
if [ -z "${KHINETIC_VERSION:-}" ]; then
  BUILD="$(git describe --tags --always --dirty 2>/dev/null || echo dev)"
  if [ "$BUILD" != "$TAG" ]; then
    export KHINETIC_LOCAL_BUILD="$BUILD"
    echo "Local build $BUILD: it won't replace itself with a release."
  fi
fi
KEY="$HOME/.tauri/khinetic-updater.key"
if [ -z "${TAURI_SIGNING_PRIVATE_KEY:-}" ] && [ -f "$KEY" ]; then
  TAURI_SIGNING_PRIVATE_KEY="$(cat "$KEY")"
  export TAURI_SIGNING_PRIVATE_KEY
  if [ -f "$KEY.password" ]; then
    TAURI_SIGNING_PRIVATE_KEY_PASSWORD="$(cat "$KEY.password")"
    export TAURI_SIGNING_PRIVATE_KEY_PASSWORD
  fi
fi
if [ -n "${TAURI_SIGNING_PRIVATE_KEY:-}" ]; then
  CONFIG="{\"version\":\"$APP_VERSION\"}"
else
  echo "No updater key; building without update artifacts."
  CONFIG="{\"version\":\"$APP_VERSION\",\"bundle\":{\"createUpdaterArtifacts\":false}}"
fi
exec npx tauri build --config "$CONFIG" "$@"
