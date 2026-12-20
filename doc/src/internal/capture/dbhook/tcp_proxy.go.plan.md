# tcp_proxy.go Technical Reference

## 1. File Location
- Project: shadiff
- Source file: internal/capture/dbhook/tcp_proxy.go
- Doc file: doc/src/internal/capture/dbhook/tcp_proxy.go.plan.md
- File type: Go source
- Module: shadiff/internal/capture/dbhook

## 2. Core Responsibility
- Provides the shared transparent TCP proxy lifecycle for database hooks.
- Owns listener setup, connection tracking, server/client forwarding, flush barriers, side-effect channel emission, and shutdown coordination.

## 3. Inputs & Outputs
- Inputs: database type, listen address, target address, and a per-connection `protocolParser` factory.
- Outputs: `model.SideEffect` values emitted from parser output on a buffered channel.

## 4. Key Implementation Details
- `protocolParser` exposes `Feed([]byte) []model.SideEffect` so protocol implementations can be stream-oriented.
- `tcpProxy` implements the `DBHook` lifecycle methods used by embedded hook structs.
- Client-to-server bytes are always forwarded before parser output is emitted; malformed parser input does not block traffic.
- `Flush(ctx)` fans out per-connection barriers concurrently across all active connections with `sync.WaitGroup` and drains readable client bytes until an idle window expires, returning the first context error if any connection times out.
- `Stop()` is idempotent via `sync.Once`, marks the proxy stopped under `connsMu` so late connections abort immediately, closes all active client/server sockets to prevent deadlocks on persistent connection pools, waits for goroutines to finish, and closes the side-effect channel.
- Unidirectional teardown in `handleConn` closes the peer socket so half-open connections do not leak goroutines.
- Flush and lifecycle tests cover active connection delivery, context timeout while waiting for ack, closed-connection skipping, transparent forwarding when a parser emits no side effect, and prompt/idempotent shutdown with persistent open connections.

## 5. Dependencies
- Internal: `logger`, `model`.
- External: `context`, `io`, `net`, `sync`, `time`.

## 6. Change Impact
- Changes to lifecycle or flush semantics affect MySQL, PostgreSQL, MongoDB, and Redis hooks together.

## 7. Maintenance Notes
- Keep protocol-specific framing in parser files. This file should not know SQL, MongoDB, or Redis wire formats.
