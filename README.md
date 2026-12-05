# GoreeCloud Cameras

Native open-source, local-first NVR under development. **0.1.0-dev foundation: synthetic-only, loopback-only, single operator.** No live IP camera access, AI detections, continuous recording, remote service or production readiness. No existing footage is required or read.

## Try the isolated preview (Linux)

Requires Go 1.25+, Node 24, FFmpeg with libx264, and npm. Use a new private data directory; never point this preview at real footage.

    cd apps/web && npm ci && npm run build && cd ../..
    export CAMERAS_TOKEN="$(openssl rand -hex 32)"
    go run ./cmd/gc-cameras -data ./data fixture-record
    go run ./cmd/goreecloud-cameras -data ./data

Open http://127.0.0.1:8789 and enter the token from your own shell. In another terminal using the same token, run `go run ./cmd/gc-cameras status`, `cameras` or `recordings`. The fixture command creates an actual four-second synthetic MP4, not a live feed. Never expose the preview publicly or share the token. The browser holds the token only in memory. Logout clears local playback; it does not revoke the server token; restart with a new token to rotate.

## Verify

    go test -race ./...
    go vet ./...
    cd apps/web && npm ci && npm run build && cd ../..
    scripts/smoke.sh
    (cd apps/web && npx playwright install chromium)
    CAMERAS_BROWSER_SMOKE=1 scripts/smoke.sh

SQLite, live RTSP/ONVIF, continuous recording, retention, crash-orphan reconciliation, multi-user identity, production deployment and MIPS qualification are future milestones. The fixture store uses private per-recording JSON manifests and checksums. Unindexed orphan media after interrupted writes requires operator inspection; no automatic deletion. It is limited to 200 recordings and short bounded clips; only one local fixture writer is supported. No Stable or Anchor designation.

GC UI dependency: published v1.0.0 MIT artifact, upstream checksum in apps/web/vendor. Original code Apache-2.0. See NOTICE.
