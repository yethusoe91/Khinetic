#!/bin/sh
set -eu
VERSION="${1:?usage: release-notes.sh v1.2.3 [changelog]}"
FILE="${2:-$(dirname "$0")/../CHANGELOG.md}"
NOTES="$(awk -v heading="## $VERSION" '
  $0 == heading { found = 1; next }
  /^## / { found = 0 }
  found && (NF || started) { started = 1; print }
' "$FILE")"
if [ -z "$NOTES" ]; then
  echo "CHANGELOG.md has no notes under \"## $VERSION\"." >&2
  exit 1
fi
printf '%s\n' "$NOTES"
