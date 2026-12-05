#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
tmp="$(mktemp -d)"
pid=''
cleanup(){ if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi; rm -rf -- "$tmp"; }
trap cleanup EXIT
export CAMERAS_TOKEN="$(openssl rand -hex 32)"
# A dedicated ephemeral listener; a bind collision fails instead of using an existing service.
port="$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1]);s.close()')"
export CAMERAS_SMOKE_URL="http://127.0.0.1:$port"
go build -o "$tmp/cli" ./cmd/gc-cameras
go build -o "$tmp/server" ./cmd/goreecloud-cameras
"$tmp/cli" -data "$tmp/media" fixture-record > "$tmp/record.json"
"$tmp/server" -listen "127.0.0.1:$port" -data "$tmp/media" -web-dir apps/web/dist > "$tmp/server.log" 2>&1 &
pid=$!
for i in {1..40}; do
 kill -0 "$pid" || { cat "$tmp/server.log"; exit 1; }
 if "$tmp/cli" -url "$CAMERAS_SMOKE_URL" status > "$tmp/status.json" 2>/dev/null; then break; fi
 sleep .2
done
python3 -c 'import json,sys;d=json.load(open(sys.argv[1]));assert d["recordings"]==1 and not d["live_ingestion"]' "$tmp/status.json"
id="$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["id"])' "$tmp/record.json")"
test "$(curl -s -o /dev/null -w '%{http_code}' "$CAMERAS_SMOKE_URL/api/v1/recordings")" = 401
printf 'header = "Authorization: Bearer %s"\n' "$CAMERAS_TOKEN" | curl --config - --fail --silent "$CAMERAS_SMOKE_URL/api/v1/media/$id" > "$tmp/playback.mp4"
python3 -c 'import json,hashlib,sys;assert hashlib.sha256(open(sys.argv[1],"rb").read()).hexdigest()==json.load(open(sys.argv[2]))["sha256"]' "$tmp/playback.mp4" "$tmp/record.json"
ffprobe -v error -show_entries format=duration -of csv=p=0 "$tmp/playback.mp4"
if [[ "${CAMERAS_BROWSER_SMOKE:-0}" == 1 ]]; then (cd apps/web && node ./scripts/smoke-browser.mjs); fi
kill -TERM "$pid"; wait "$pid"; pid=''
echo "PROCESS PASS: fixture recording, CLI status, anonymous denial, HTTP download integrity, graceful shutdown"
