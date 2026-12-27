---
name: flow-xray
description: >-
  Fast end-to-end flow analysis and fault triage for mobileservergo (Go/Gin,
  RTP/H264, LL-HLS, WebRTC, SEI, AI metadata, REST). Use when debugging
  streams, freezes, missing meta/SEI/AI, start/stop failures, HLS/WebRTC play
  issues, or when the user asks to analyze flow, find bugs, triage, or xray
  the project.
---

# Flow X-Ray

Senior media-pipeline triage for this repo. Minimum tokens, maximum signal.
Load [flow-map.md](flow-map.md) only when the symptom needs a path you have not already traced.

## When invoked

1. Classify the symptom into one lane (below).
2. Trace **only that lane** with targeted Grep/Read — never dump whole packages.
3. Prove with the smallest command/test that confirms or falsifies.
4. Report: **root cause → evidence (`path:line`) → fix** (or "upstream / not us").

## Lanes (pick one first)

| Symptom | Lane | Enter at |
|---|---|---|
| start/stop/meta wrong | control | `internal/api/stream.go` → `internal/stream/stream.go` |
| no video / not ready | ingest | `stream.Start` → `sniff.go` (udp/rtp) or `gst.go` (rtsp) |
| missing AI / wrong AI | ai-meta | `sniff.go` sources → `ai.Parse` → `pushAI` → `Meta.AI` |
| missing SEI | sei | `h264.ParseSEI` ← NAL type 6 in `sniff.go` → `session.sei` → `Meta.SEI` |
| HLS stall/404 | llhls | `llhls.go` + `protocols/hls` → `GET /hls/:id/:file` |
| WebRTC black/freeze | webrtc | `webrtc_signal.go` → `protocols/webrtc/hub.go` (IDR/PLI/`KickKey`) |
| overlay/mp4 desync | overlay | `algo/hold.go` → `overlay.go` / `mp4.go` |

## Hard invariants (break = bug)

- Control API is REST on `:8085` (`stream.Start/Stop/Status/ByID`).
- AI is schema-free: `ai.Frame` is raw JSON; new nested fields must appear in `/stream/meta` without code changes.
- SEI comes from **H264 NAL type 6**, not from AI JSON. Zero SEI on the wire ⇒ upstream, not a server parse bug.
- WebRTC freeze on Windows Chrome: check PLI→`KickKey`, jitterBufferTarget, IDR cache/arm — not random restarts.
- Stream routes have **no auth** (only `GET /` uses `auth.Auth()`).

## Fast evidence kit

```bash
go test ./internal/stream/... ./internal/api/ ./internal/protocols/...
curl -s localhost:8085/stream/meta | jq .
```

Boot logs: HTTP `8085`.

## Output format (always)

```
Verdict: <one line>
Lane: <lane>
Evidence:
- path:line — fact
Root cause: <one line>
Next: <smallest fix OR "not us / upstream">
```

No preambles. No full-file pastes. Prefer `path:line` cites.

## Analysis order (do not skip)

1. **Reproduce boundary** — which URL/id/output_type (6=HLS, 7=WebRTC)?
2. **Session exists?** — `ByID` / `Status` ready, error, tracks, rtp count.
3. **Packets?** — rtp>0 and tracks non-empty ⇒ ingest alive.
4. **Branch** — AI/SEI/playout per lane table.
5. **Falsify upstream** before rewriting parsers (especially SEI/AI absence).

## Anti-patterns

- Do not invent AI struct fields; walk/passthrough JSON only.
- Do not "fix" missing SEI by copying AI into `sei`.
- Do not broad-refactor while triaging; smallest proof first.
