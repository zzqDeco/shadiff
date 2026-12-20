# replay.go Technical Reference

## 1. File Location
- Project: shadiff
- Source file: cmd/replay.go
- Doc file: doc/src/cmd/replay.go.plan.md
- File type: Go source
- Module: shadiff (package cmd)

## 2. Core Responsibility
- Implements the `replay` subcommand, which is the second stage of the shadiff workflow.
- Reads recorded HTTP requests from a session, replays them against a target service, and stores the new responses.
- Supports configurable concurrency and inter-request delay for load control.
- Provides the shared `resolveSession()` helper used by `replay`, `diff`, and `report` commands to look up sessions by ID or name.
- Changes to this file should be kept in sync with project-level documentation.

## 3. Inputs & Outputs
- Input sources:
  - `--session` / `-s` (required): Session ID or name to replay.
  - `--target` / `-t` (required): Target service URL to replay requests against (e.g., `http://localhost:9090`).
  - `--concurrency` / `-c`: Number of concurrent replay workers (default 1).
  - `--delay`: Delay between requests as a Go duration string (e.g., `100ms`).
  - `--db-proxy`: Database proxy specifications for capturing DB side effects during replay; overrides `replay.dbProxies` from config.
  - Reads recorded request data from the file store at `~/.shadiff`.
- Output results:
  - Stores replay responses in the file store linked to the session.
  - Updates session status to `SessionReplayed` and sets the target endpoint configuration.
  - Prints a replay summary to stdout showing total, succeeded, and failed counts.

## 4. Key Implementation Details
- Structs/interfaces: None defined directly; uses `replay.Engine`, `replay.EngineConfig` from `shadiff/internal/replay`.
- Exported functions/methods: None (all functions and commands are package-private).
- Unexported functions:
  - `runReplay(cmd *cobra.Command, args []string) error` -- Main execution handler for the replay command.
  - `resolveSession(store *storage.FileStore, nameOrID string) (string, error)` -- Resolves a session by ID or name. Tries ID lookup first via `store.Get()`, falls back to name-based search via `store.List()` with a `SessionFilter`. If multiple sessions match by name, uses the latest (first in the list) and prints a warning.
- Package-level variables:
  - `replaySession string` -- Session identifier (ID or name).
  - `replayTarget string` -- Target service URL.
  - `replayConcurrency int` -- Concurrency level.
  - `replayDelay string` -- Inter-request delay.
  - `replayDBProxy []string` -- Database proxy specifications.
- Key behaviors:
  - **Session resolution**: The `resolveSession()` function provides flexible lookup -- accepts either a session UUID or a human-readable name. When multiple name matches exist, it selects the first (latest) and writes the disambiguation warning to `os.Stderr` so stdout remains clean for machine-readable output. Local resolved variables are used in `runReplay` instead of mutating global flag state.
  - **Replay DB proxies**: Resolves `--db-proxy` CLI values first, falls back to `replay.dbProxies` from config, starts DB hooks when present, and wires their grouped side-effect channel plus flush barrier into the replay engine.
  - **Serial replay enforcement**: When replay DB proxies are enabled, rejects `concurrency > 1` with a clear validation error because DB side-effect attribution is request-window based.
  - **Engine configuration**: Creates a `replay.EngineConfig` with session ID, target URL, concurrency, delay, `MaxBodySize` (from `capture.maxBodySize`), optional side-effect channel parameters, and optional DB-hook flush settings, then delegates execution to `engine.RunContext(runCtx)` backed by `signal.NotifyContext` (`os.Interrupt`, `syscall.SIGTERM`).
  - **Error counting**: Iterates over results to count entries with non-nil `Error` fields for the summary.
  - **Session update**: After replay, updates the session's status to `SessionReplayed` and records the target URL, logging errors to `logger.Error` and `os.Stderr` if loading or persisting fails.

## 5. Dependencies
- Internal:
  - `shadiff/internal/logger` -- File-based logging.
  - `shadiff/internal/model` -- `Session`, `SessionFilter`, `EndpointConfig`, `SessionReplayed` constant.
  - `shadiff/internal/replay` -- `Engine`, `EngineConfig` for replay execution.
  - `shadiff/internal/storage` -- `FileStore` for session and record storage.
- External:
  - `fmt`, `os` (standard library) -- Output and home directory.
  - `time` (standard library) -- Duration parsing.
  - `github.com/spf13/cobra` -- Command definition.

## 6. Change Impact
- `resolveSession()` is called by `cmd/diff.go` and `cmd/report.go` as well. Changes to its signature or behavior affect all three commands.
- Changes to `replay.EngineConfig` fields require corresponding updates here.
- Replay DB hook startup and shutdown rely on the shared helpers in `cmd/dbproxy.go`; changes to helper signatures or sink expectations affect this file.
- Session status transitions (`SessionReplayed`) are defined in `model`; adding new statuses or changing the workflow sequence affects this file.

## 7. Maintenance Notes
- Replay DB proxy support accepts either explicit CLI flags or `replay.dbProxies` config values. Keep CLI precedence higher than config values.
- Session metadata update failures after replay are logged via `logger.Error` and surfaced as warnings on stderr.
- The `resolveSession()` function assumes `store.List()` returns sessions ordered by creation time (latest first). Verify this assumption holds in the storage implementation.
- Concurrency default is 1 (sequential replay). When replay DB proxies are enabled, this is also the required mode.
- The replay summary counts errors by checking `r.Error != nil`. If partial errors or retries are introduced, this counting logic may need refinement.
