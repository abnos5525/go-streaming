# Live facts (on-demand: bugs/why/remember + any stream/protocol/`/play` edit)
# Irreversible traps also duplicated in `core.mdc` Traps — never rely on this file alone for those.

- `:8085`. Version: `internal/httpserver/server.go`. Default UDP `udp://224.2.0.1:5484` → id `e903d3fad593f281`. UDP key = `scheme://host:port` (strip `/restream/...`).
- Type 6+7 both lanes; `/play` = latest type. Overlay: `pushAI`+Hold; heartbeat/`results:[]`/GOP-empty SEI (<2.5s) do not wipe. Poll 100ms; WebRTC DC negotiated per viewer; `lag_ms=0`.
- HLS ready ≤8s IDR; WebRTC `waitRTC` ≤12s SPS+cached IDR. `stream_live` WebRTC = `HasIDR`+fresh RTP (not sticky KeySeen). SPA waits meta `stream_live` before offer; `codec not ready` → 503 + retry. `cacheIDR` also completes on FU-A E / single IDR without Marker. `/play` hls.js: `lowLatencyMode`, `enableWorker:false`, no `liveSyncDurationCount`; recover fatal + 3s stall→`startLoad`. WebRTC: `iceServers:[]`; 3s stuck `currentTime`→`frozen` re-offer. Skip mcast join on vEthernet/Hyper-V/Docker/Kerio.
- Sniff timeout must **not** Close UDP (Windows IGMP). `mapPTS`: tiny back = +1 tick. `llCh` 1024. `rtcJump90k`=1s. AI = raw-json off sniff; `skipWireNAL` drops SEI/AUD on WebRTC.
- Record-server restream often **MPEG-TS/UDP** (0x47), not RTP. `mpegts.Demux` in sniff taps H264 SEI→`Meta.SEI` (+ AI from type-4/GA94 JSON); does **not** fanout TS to WebRTC/HLS lanes (still need RTP for play).

- WebRTC playout clock = wire RTP only (`hub.Feed`). Never rewrite from SEI/AI ms (low-motion lag / motion catch-up). Overlay Hold stays on AI timestamps.
- `Jump90k`=1s (not 200ms). Smaller clamps lagged one tab vs another. Gap/outQ drop → immediate `KickKey` (don't wait on Chrome PLI).
- Chrome freeze: sniff→`rtcQ`→`drainRTC`→Feed (never skip mid-IDR). rtcQ drop→`hub.Gap`/needKey. keySync only on needKey/hold. `enqueueKey` is non-block (slow viewer must not freeze others). `drainRTC` has no per-packet global lock; `fanout` uses `mu.RLock`. Overlay/HLS heartbeat paths use `mu.RLock`. `/stream/overlay` poll refreshes `lastViewMS`. Disconnected PC teardown timeout 5s. `idleStopAfter` hardcoded disabled (no env read). WebRTC DC overlay now compact (no `Frames`) + adaptive slower gap under many streams; skip overlay build when under gap. `outQ`/`rtcQ`=8192. `videoReady` skips mu. Ver `0.0.22`.
- Do not reintroduce: skipP, WriteH264 on sniff, heartbeat wipe, ffmpeg, closing other lane on Start.
- SPA `vms.isiran.ir` separate deploy — Go fixes need `vms-mobile` ship.
- Style (2026-10-13): user wants replies always short — save tokens; no long recap.
- Skills (2026-10-10): domain `stream-analyze` first; escalate hard bugs to project `deeptrace` (muxover v0.3.0 + `dlv` in `%USERPROFILE%\go\bin`). Fix via `surgical-patch`; done via `verify-and-stop`. **Not** installed: Jev/TypeSafe (wrong job + key), DeepTracer SaaS, go2rtc/ffmpeg skills, han-as-default.
