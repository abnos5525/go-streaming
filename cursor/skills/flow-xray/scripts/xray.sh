#!/usr/bin/env bash
# Quick health + meta snapshot for mobileservergo.
# Usage: .cursor/skills/flow-xray/scripts/xray.sh [base_http]
set -euo pipefail
HTTP="${1:-http://127.0.0.1:8085}"

echo "== HTTP $HTTP =="
curl -sf -o /dev/null -w "root:%{http_code}\n" "$HTTP/" || echo "root:down"
curl -sf "$HTTP/stream/meta" | {
  if command -v jq >/dev/null; then
    jq '[.[] | {id,url,ready,error,rtp,output_type,ai:(.ai!=null),sei:((.sei//[])|length),ai_age_ms,ai_fps}]'
  else
    cat
  fi
} || echo "meta:down"

echo "== tests (stream/api) =="
cd "$(dirname "$0")/../../../.."
go test ./internal/stream/... ./internal/api/ -count=1
