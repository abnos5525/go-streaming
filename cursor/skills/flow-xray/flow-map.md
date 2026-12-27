# Flow map (mobileservergo)

Read this only when you need path-level orientation.

## Boot

`cmd`/`main` → `httpserver.Run` (`internal/httpserver/server.go`)
- Gin `:8085` — cors, swagger, `api.Register`, recovery
- Version const in `httpserver.Version`

## Control plane

```
REST  POST /stream/start|stop  GET /stream/meta[/:id]
        └─► stream.Start / Stop / Status / ByID  (internal/stream/stream.go)
```

`output_type`: **6** → path `/hls/{id}/index.m3u8` · **7** → `/webrtc/{id}/offer`

## Ingest

`stream.Start(url, output_type)` creates `session`, picks ingest by URL scheme:
- `udp://` / `rtp://` → `sniff.go` multicast/UDP RTP
- `rtsp://` → `gst.go` GStreamer pipeline → RTP into same session

Per packet (`sniff.handlePacket`):
1. RTP parse (`protocols/rtp`)
2. H264 NAL walk — IDR/SPS/PPS feed playout; NAL6 → `h264.ParseSEI` → `setSEI`
3. AI sources (any hit → `setFrameFrom` → `pushAI`):
   - raw JSON datagram
   - RTP header extension (`ai.FromExt`)
   - RTP payload JSON
   - SEI-borne AI (`ai.FromNAL`)

## AI + SEI → meta

- AI: `ai.Frame` holds `json.RawMessage`; `MarshalJSON` returns raw; helpers `Timestamp/Boxes/HasObjects` walk maps dynamically
- Buffer: `session.pushAI` keeps samples; `latestAI()` for meta
- SEI: last parsed `[]h264.SEI` on session
- Meta lag fields: `ai_age_ms`, `ai_fps` from buffer timing

## Playout

| output_type | path | code |
|---|---|---|
| 6 LL-HLS | `GET /hls/:id/:file`, `/play/:id` | `llhls.go`, `protocols/hls` |
| 7 WebRTC | offer/viewers routes | `webrtc_signal.go`, `protocols/webrtc` (Hub, Out queues, IDR cache, `KickKey` on PLI/FIR) |
| extras | `/stream/overlay/:id`, `/mp4/:id`, `/live/:id` | `overlay.go` + `algo/hold.go`, `mp4.go` |

Hold algorithm syncs overlay boxes to video GOPs (`algo/hold.go`).

## Protocols package map

- `internal/protocols/h264` — NAL helpers, SEI parse
- `internal/protocols/rtp` — packet parse
- `internal/protocols/hls` — LL-HLS hub/segments
- `internal/protocols/webrtc` — PeerConnection hub, H264 track, RTCP PLI

## Known false alarms

- Empty `sei` with rtp>0 and tracks present → usually **no NAL6 upstream**
- Empty `ai` → publisher not sending JSON/ext/SEI-AI on that group/port
- Windows Chrome freeze → jitter/PLI path, not missing REST fields
- Remux (`pumpRTP`/`ingestRTP`) taps SEI/AI like sniff; GStreamer may still drop NAL6 on RTSP
