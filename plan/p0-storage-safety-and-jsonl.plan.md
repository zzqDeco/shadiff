# P0 Storage Path Safety and JSONL Large-Line Handling Plan

## Goal

Resolve two P0 storage and replay data-integrity defects before cutting `v0.5.0`:
1. `FileStore` joined `sessionID` (and `recordID` for artifacts) directly into filesystem paths without traversal validation, risking out-of-root reads/writes/deletes.
2. `FileStore.listRecords` used `bufio.Scanner` with a hardcoded 10MB line cap, which breaks when default 10MB captured bodies expand by ~33% under JSON Base64 encoding, and `replay` read response bodies without any size cap.

## Scope

- `internal/storage/filestore_path.go`, `filestore_session.go`, `filestore_record.go`, `filestore_artifact.go`, `filestore_diff.go`, and `filestore_test.go`
- `internal/replay/engine.go`, `internal/replay/worker.go`, `cmd/replay.go`, and unit tests
- Matching `doc/src/` and `doc/` documentation

## Approach

- Centralize strict single-segment path validation (`validatePathSegment`, `sessionDir`) in `filestore_path.go` and enforce it in every `FileStore` session, record, artifact, and diff entrypoint (including `Delete` and `SaveRequestBodyArtifact` record IDs).
- Replace `bufio.Scanner` in `filestore_record.go` with streaming `bufio.NewReader.ReadBytes('\n')` so valid records exceeding 10MB after Base64 encoding are read reliably while preserving corrupted-line skipping and EOF handling without trailing newlines.
- Add optional `MaxBodySize` bounding to `replay.EngineConfig` / `replay.WorkerPool` and wire `cfg.Capture.MaxBodySize` from `cmd/replay.go` so replay response capture stays bounded and consistent with capture preview truncation while preserving full `BodyLen`.

## Tasks

- [x] Add `validatePathSegment` and `sessionDir` in `internal/storage/filestore_path.go` and enforce across all `FileStore` operations.
- [x] Replace `bufio.Scanner` with streaming `bufio.Reader` in `internal/storage/filestore_record.go`.
- [x] Bound replay response body capture via `MaxBodySize` in `internal/replay` and `cmd/replay.go`.
- [x] Add regression tests for session/record path traversal rejection, >10MB JSONL record round-trips, and bounded replay response capture.
- [x] Synchronize `doc/src/`, `doc/`, and `plan/README.md`.

## Verification

- `gofmt -l .` returns empty output
- `go vet ./...`
- `go test -race -count=1 ./...`
- GitHub Actions CI + Docker-backed Integration workflow pass on PR
