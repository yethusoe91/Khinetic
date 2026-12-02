#!/bin/sh
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
E2E="$ROOT/e2e"
CHROME="${CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/khinetic-e2e.XXXXXX")"
OUT="${E2E_OUT:-$WORK/shots}"

[ -x "$CHROME" ] || { echo "Chrome not found at $CHROME; set CHROME=/path/to/chrome" >&2; exit 1; }
command -v node >/dev/null || { echo "node is required" >&2; exit 1; }

free_port() { python3 -I -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])'; }
PORT="$(free_port)"
CDP="$(free_port)"

SERVER_PID=""
CHROME_PID=""
cleanup() {
  [ -n "$CHROME_PID" ] && kill "$CHROME_PID" 2>/dev/null || true
  [ -n "$SERVER_PID" ] && kill "$SERVER_PID" 2>/dev/null || true
  wait 2>/dev/null || true
  sleep 1
  rm -rf "$WORK/data" "$WORK/chrome" 2>/dev/null || { sleep 2; rm -rf "$WORK/data" "$WORK/chrome" 2>/dev/null || true; }
}
trap cleanup EXIT INT TERM

mkdir -p "$OUT" "$WORK/files"
python3 -I - "$WORK/files/red.png" <<'PY'
import struct, sys, zlib
def chunk(t, d): return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xffffffff)
w = h = 120
raw = b"".join(b"\x00" + b"\xdc\x26\x26" * w for _ in range(h))
open(sys.argv[1], "wb").write(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))
PY
printf 'INFO start\nERROR checkout 500\n' > "$WORK/files/app.log"

(cd "$ROOT" && go build -ldflags "-X main.version=e2e" -o "$WORK/khinetic" .)
E2E_LOG="$WORK/agent.log" PATH="$E2E/bin:$PATH" "$WORK/khinetic" -addr "127.0.0.1:$PORT" -data "$WORK/data" > "$WORK/server.log" 2>&1 &
SERVER_PID=$!
for _ in $(seq 1 50); do
  curl -fs -o /dev/null "http://127.0.0.1:$PORT/api/meta" && break
  sleep 0.1
done
curl -fs -o /dev/null "http://127.0.0.1:$PORT/api/meta" || { cat "$WORK/server.log" >&2; exit 1; }

"$CHROME" --headless=new --disable-gpu --remote-debugging-port="$CDP" --user-data-dir="$WORK/chrome" about:blank >/dev/null 2>&1 &
CHROME_PID=$!

status=0
node "$E2E/usecases.mjs" "$CDP" "http://khinetic.localhost:$PORT" "$OUT" "$WORK/files" || status=1

check() {
  got="$(curl -s -o /dev/null -w '%{http_code}' "$@")"
  [ "$got" = "$want" ] && echo "PASS  $name ($got)" || { echo "FAIL  $name: got $got, want $want"; status=1; }
}
name="DNS rebinding is refused"; want=421
check -H "Host: evil.test:$PORT" -H "Origin: http://evil.test:$PORT" "http://127.0.0.1:$PORT/api/projects"
name="cross-origin POST is refused"; want=403
check -X POST -H "Origin: http://evil.test" -H "Content-Type: application/json" -d '{"name":"x"}' "http://khinetic.localhost:$PORT/api/projects"

echo "Screenshots: $OUT"
exit $status
