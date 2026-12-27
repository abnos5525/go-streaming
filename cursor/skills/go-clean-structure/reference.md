# Reference — standards distilled

## Official Go (go.dev)

| Rule | Practice |
|------|----------|
| Server binary | `cmd/<name>/main.go` thin entry |
| Private code | `internal/...` |
| Package boundary | directory = package |
| Multi-file package | OK; same `package` clause |

## Gin / HTTP

| Layer | Owns |
|-------|------|
| `httpserver` / `app` | Gin engine, middleware, listen, shutdown |
| `api` | route groups, request/response DTOs, call into `stream`/`auth` |
| `auth` | tokens / external auth clients |
| `config` | env/flags only |

## Media server (this codebase)

| Package | Owns |
|---------|------|
| `stream` | start/stop session, sniff, remux orchestration, LL-HLS/WebRTC glue |
| `stream/algo` | pure algorithms (hold, playlist lag) |
| `stream/ai` | AI/meta side channel |
| `protocols/*` | RTP, H.264/H.265 NAL/SEI, MPEG-TS, HLS hub, WebRTC hub/peers |

## Naming

- Files: `noun.go` or `noun_verb.go` only when needed (`webrtc_signal.go`).
- Exported types: `Hub`, `Peer`, `Stream` — not `StreamManagerService`.
- Tests mirror file: `hub_test.go`.

## Validation commands

```bash
go test ./...
go vet ./...
```
