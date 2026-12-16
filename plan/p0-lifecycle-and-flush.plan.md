# P0 Lifecycle, Flush Barrier, Listen Fail-Fast, and Windows Daemon Stop Plan

## Goal

Resolve four P0 runtime lifecycle defects identified during the full-codebase audit before cutting `v0.5.0`:
1. DB hook TCP proxy `Stop()` hanging indefinitely when clients maintain persistent connection pools.
2. Replay side-effect attribution freezing `FinishedAt` before `Flush()` runs, dropping late-delivered in-window DB side effects.
3. `shadiff record` swallowing HTTP listener bind errors in a background goroutine and hanging indefinitely.
4. Windows `daemon.SendStop` calling `proc.Signal(os.Interrupt)`, which always fails on Windows.

## Scope

- `internal/capture/dbhook/tcp_proxy.go` and unit tests
- `internal/replay/engine.go`, `internal/replay/worker.go`, and unit tests
- `internal/integration/db_sideeffects_test.go` (remove artificial sleep workaround and enforce timely proxy shutdown)
- `cmd/record.go` and unit tests
- `internal/daemon/process_windows.go` (Win32 `GenerateConsoleCtrlEvent` + `gofmt`)
- Matching `doc/src/` file-level documentation

## Approach

- Guard `tcpProxy.Stop()` with `sync.Once`, mark the proxy stopped under `connsMu`, close all active client/server connections, exit `sniffClientToServer` on `p.done`, and close peer sockets on unidirectional teardown to avoid half-open goroutine leaks.
- In `replay.Engine.executeSequentialWithSideEffects`, compute the attribution window end timestamp after `e.flushSideEffects()` completes so side effects parsed during the flush barrier remain inside the request window; refresh `StartedAt` per retry attempt in `WorkerPool.replayOne` so failed retry attempts do not pollute the winning attempt's side effects.
- In `cmd/record.go`, validate `--duration` up front (including in daemon parent mode), synchronously bind `net.Listen("tcp", recordListen)` before serving, propagate unexpected `Serve` errors into the main `select`, and unregister signal handlers on exit.
- In `internal/daemon/process_windows.go`, invoke `kernel32.dll` `GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT, uint32(pid))` for the `CREATE_NEW_PROCESS_GROUP` child process and format the file with `gofmt`.

## Tasks

- [x] Fix `tcpProxy.Stop()` active-connection teardown, idempotency, and half-open cleanup with regression tests.
- [x] Fix replay flush-barrier window end timestamp and per-attempt start timestamp with regression tests.
- [x] Remove `time.Sleep(50ms)` workaround and tighten `group.Stop()` assertion in integration tests.
- [x] Make `cmd/record.go` fail fast on listen bind and invalid duration errors with regression tests.
- [x] Implement Windows `CTRL_BREAK_EVENT` stop signal in `internal/daemon/process_windows.go` and verify Windows cross-compilation.
- [x] Sync `doc/src/` docs and `plan/README.md`.

## Verification

- `gofmt -l .` returns empty output
- `go vet ./...`
- `go test -race -count=1 ./...`
- `GOOS=windows GOARCH=amd64 go vet ./... && GOOS=windows GOARCH=amd64 go build ./...`
- GitHub Actions CI + Docker-backed Integration workflow pass on PR
