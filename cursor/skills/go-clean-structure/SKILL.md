---
name: go-clean-structure
description: >-
  Cleans and standardizes Go/Gin project layout, file naming, and concise idiomatic
  code for mobileservergo (RTP/HLS/WebRTC streaming). Use when restructuring folders,
  renaming packages/files, cleaning Go code style, or when the user asks for clean
  architecture, standard layout, or project hygiene.
---

# Go / Gin Clean Structure (mobileservergo)

## Canonical references (prefer in this order)

1. **Official**: [Organizing a Go module](https://go.dev/doc/modules/layout) — `cmd/`, `internal/`, one package per directory.
2. **Server shape**: thin `cmd/<binary>/main.go`; all app logic under `internal/`.
3. **Community layout** (`golang-standards/project-layout`): optional dirs only (`scripts/`, `deployments/`). Do **not** invent unused `pkg/`, `api/`, `web/` noise.
4. **Gin clean samples**: handlers stay thin; wire DI in server/app bootstrap. Do **not** force domain/usecase/adapter layers onto a media pipeline unless a clear domain boundary exists.

## Target layout for this repo

```
cmd/mobileservergo/main.go          # package main only
internal/
  app/ or httpserver/               # bootstrap, Gin engine, graceful run
  config/
  auth/
  api/                              # HTTP handlers + route registration
  swagger/
  stream/                           # thin public API (export.go)
    session/                        # session orchestration implementation
    algo/                           # pure timing/hold helpers
    ai/                             # AI metadata side-path
  protocols/                        # wire codecs/transports (no Gin)
    rtp/ h264/ h265/ mpegts/ hls/ webrtc/
scripts/
```

## Hard rules

- **One package = one directory.** Files in a package share that folder; do not create one folder per file unless it is a separate package.
- **Package name = directory basename** (lowercase, no underscores). File names: short, purpose-clear (`hub.go`, `peer.go`, `sei.go`, `session.go`). Expand domain abbreviations in filenames (`gst`→`gstreamer`, `llhls`→`lowlatency_hls`, `sniff`→`ingest`); prefer `lowlatency_hls.go` over cryptic `llhls.go`.
- **Tests**: `*_test.go` beside code; external test packages only when testing public API isolation.
- **Imports**: no cycles; `protocols/*` must not import `api` or Gin.
- **Preserve behavior**: every move/rename updates imports; run `go test ./...` after each phase.
- **Smallest correct change**: no speculative Clean Architecture rewrites; no new deps; no drive-by features.
- **Ignore runtime junk**: never “organize” `hls/` segment dirs into source packages.

## Three-phase workflow (sequential)

### A — Folders
1. Map current tree vs target layout.
2. Propose moves (prefer `git mv`).
3. Apply one coherent plan; fix imports; `go test ./...`.
4. Loop up to **3** times: refine only if tests fail or layout still violates rules above. Keep the best green tree.

### B — File naming
1. Rename files/packages for human-readable purpose (English, idiomatic Go).
2. Avoid redundant prefixes (`internal/stream/stream_manager.go` → prefer role names).
3. Update all references; `go test ./...`. Loop ≤3; keep best green state.

### C — Code hygiene
1. Shorten only with safe refactors: dead code, obvious duplication, clear names, early returns.
2. Match nearby style; keep public APIs stable unless rename is required by A/B.
3. No behavior change; no silenced errors. `go test ./...` each pass. Loop ≤3.

## Supervisor gate

After A→B→C: run full `go test ./...` (and package-focused tests for touched areas). On failure, send the failing package back to the phase agent that caused it; fix cleanly; re-test.

## Anti-patterns

- Nesting Gin handlers inside `protocols/`
- Mega `utils` / `helpers` packages
- Moving entrypoint without updating Dockerfile/CI
- Rewriting working RTP/HLS/WebRTC logic “for cleanliness”
