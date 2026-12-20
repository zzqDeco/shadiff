# Shadiff -- Project Technical Document

## 1. Project Positioning

| Field | Value |
|-------|-------|
| Repository | `github.com/zzqDeco/shadiff` |
| Type | CLI tool |
| Name | **Shadiff** -- Shadow Traffic Semantic Diff Tool |
| Language | Go 1.25 |
| Source files | 61 production `.go` files plus 43 test files |
| Business purpose | Validate behavioral consistency of cross-framework / cross-language API migrations through a black-box record-replay-diff workflow |

Shadiff targets the scenario where a team is migrating or rewriting an API service (e.g., from Java Spring to Go, or from monolith to microservices). Instead of writing integration tests by hand, the operator points Shadiff at the old service, records live traffic (including database side effects), replays it against the new service, and gets a semantic diff report showing exactly what behaves differently.

---

## 2. Implementation Facts

| Aspect | Detail |
|--------|--------|
| Build system | `go build` / `go install github.com/zzqDeco/shadiff@latest`, module path `github.com/zzqDeco/shadiff` |
| Go module | `go 1.25`, minimal root direct dependencies: `cobra` (CLI), `uuid` (ID generation), and `yaml.v3` (rule files); DB drivers and Testcontainers are isolated in `examples/e2e/api/go.mod` and `internal/integration/go.mod` |
| Entry point | `main.go` -> `cmd.Execute()` (Cobra root command) |
| Configuration | JSON file at `~/.shadiff/config.json`, loaded by `internal/config/Store` with deep-copy `Get()`, atomic writes, and validation via `Validate()` |
| Storage | File-system based, data directory at `~/.shadiff/sessions/` |
| Storage format | Atomic JSON writes for `session.json` and `diff-results.json`, JSONL streaming for `records.jsonl` / `replay-records.jsonl`, and `artifacts/request-bodies/` for full request-body artifacts |
| Logging | `log/slog` with automatic cross-midnight daily-rotated files at `~/.shadiff/logs/shadiff-YYYY-MM-DD.log`, dual output to stderr + file (file-only in daemon mode) |
| Version | Build-time injected via `github.com/zzqDeco/shadiff/cmd.{Version,Commit,BuildDate}` |
| Test coverage | Race-checked unit tests across all packages plus Docker-backed integration tests (`internal/integration`) and an official Docker Compose E2E demo (`examples/e2e`) |

---

## 3. Key Entry Points and Run Modes

Shadiff operates as a four-stage CLI pipeline. Each stage is a Cobra subcommand:

### `shadiff record`

Start an HTTP reverse proxy that transparently forwards traffic to the target service while capturing every request/response pair and database side effects.

```
shadiff record -t http://localhost:8080 -l :18080 -s "my-session"
```

- Flags: `--target` (required), `--listen`, `--session`, `--db-proxy`, `--duration`, `--daemon` (`-D`)
- Subcommands: `shadiff record stop -s <session>` and `shadiff record status [-s <session>]`
- Creates a new `Session` in storage with status `recording`
- Runs until Ctrl+C, stop signal, or duration timeout, then transitions to `completed`

### `shadiff replay`

Read recorded requests from a session and send them sequentially (or concurrently) to a new target service, capturing the new responses.

```
shadiff replay -s abc123 -t http://new-api:9090 -c 5
```

- Flags: `--session` (required), `--target` (required), `--concurrency`, `--delay`, `--db-proxy`
- Supports concurrent replay via worker pool
- Transforms requests (URL rewriting, header manipulation, proxy header removal)
- Session status transitions to `replayed`

### `shadiff diff`

Compare recorded vs. replayed data at the semantic level and produce a structured diff report.

```
shadiff diff -s abc123 --ignore-order
```

- Flags: `--session` (required), `--rules`, `--ignore-order`, `--ignore-headers`, `--output`, `--output-file`, `--fail-on`
- Compares: status codes, canonicalized response headers, JSON body (exact 64-bit numeric + recursive structural diff), and SQL/MongoDB/Redis side effects
- Applies rule-based filtering (ignore, value regexes, custom matchers for timestamps/UUIDs/numeric tolerance with per-rule tolerance overrides)
- Saves results atomically to `diff-results.json`

### `shadiff report`

Generate a formatted report from saved diff results.

```
shadiff report -s abc123 -f html -o report.html
```

- Flags: `--session` (required), `--format` (terminal/json/html), `--output`
- Three output formats: colored terminal, structured JSON, standalone HTML page

### `shadiff session`

Manage recording sessions (list, show, inspect, delete).

```
shadiff session list
shadiff session show abc123
shadiff session inspect abc123
shadiff session delete abc123
```

### `shadiff doctor`

Run read-only environment diagnostics (config validation, existing directory writeability, supported DB proxy types, Docker / Docker Compose availability, and optional `--e2e` port checks).

### `shadiff version`

Display version, commit hash, and build date.

---

## 4. Module Summary

| Module | Package | Responsibility | Key Types |
|--------|---------|---------------|-----------|
| **CLI** | `cmd/` | Cobra command definitions, flag parsing, runtime layering, orchestration | `rootCmd`, `recordCmd`, `replayCmd`, `diffCmd`, `reportCmd`, `sessionCmd`, `doctorCmd` |
| **Models** | `internal/model/` | Domain types shared across all modules | `Session`, `Record`, `HTTPRequest`, `HTTPResponse`, `SideEffect`, `DiffResult`, `Difference`, `DiffSummary` |
| **DB Types** | `internal/dbtype/` | Canonical supported database proxy type registry | `MySQL`, `Postgres`, `Mongo`, `Redis`, `Supported()`, `IsSupported()` |
| **Config** | `internal/config/` | Configuration schema, defaults, validation, deep-copy thread-safe store | `AppConfig`, `CaptureConfig`, `DBProxyConfig`, `ReplayConfig`, `DiffConfig`, `StorageConfig`, `LogConfig`, `Store`, `Validate()` |
| **Diagnostics** | `internal/diagnostics/` | Read-only environment checks and doctor report rendering | `Options`, `Report`, `Check`, `BuildReport()`, `PrintReport()` |
| **Capture** | `internal/capture/` | HTTP reverse proxy (with `Flush`/`Hijack`/`Unwrap`), request/response recording, side-effect attribution & ambiguity tracking | `Proxy`, `Recorder`, `responseRecorder` |
| **DB Hooks** | `internal/capture/dbhook/` | TCP-level database protocol proxies for MySQL, PostgreSQL, MongoDB, Redis | `DBHook` (interface), `Group`, `MySQLHook`, `PostgresHook`, `MongoHook`, `RedisHook`, `Config` |
| **Replay** | `internal/replay/` | Replay engine, concurrent worker pool with context cancellation, request transformation | `Engine`, `EngineConfig`, `WorkerPool`, `ReplayResult`, `TransformConfig`, `Transform()` |
| **Diff** | `internal/diff/` | Semantic comparison engine: JSON, SQL, MongoDB, Redis, rule system | `Engine`, `JSONDiffer`, `RuleSet`, `Rule`, `Matcher`, `TimestampMatcher`, `UUIDMatcher`, `NumericToleranceMatcher` |
| **Reporter** | `internal/reporter/` | Multi-format report generation with grouped side-effect summaries | `Reporter` (interface), `TerminalReporter`, `JSONReporter`, `HTMLReporter` |
| **Session Inspect** | `internal/sessioninspect/` | Session artifact, daemon file, and DB side-effect inspection | `Report`, `FileStatus`, `BuildReport()`, `PrintReport()` |
| **Storage** | `internal/storage/` | File-system storage with JSONL streaming, atomic JSON writes, and lock-free artifact streaming | `SessionStore`, `RecordStore`, `DiffStore` (interfaces), `FileStore` |
| **Daemon** | `internal/daemon/` | Cross-platform background recording process detach, PID files, and signals | `WritePID()`, `ReadPID()`, `IsRunning()`, `Detach()`, `SendStop()`, `ForceKill()` |
| **Logger** | `internal/logger/` | Structured logging with cross-midnight daily file rotation and atomic global pointer | `Init()`, `Close()`, `CaptureEvent()`, `ReplayEvent()`, `DiffEvent()`, `DBHookEvent()` |

---

## 5. Cross-Cutting Concerns

### 5.1 Logging

- Built on Go's standard `log/slog` (structured, leveled)
- Dual output: stderr (for operator visibility) + daily-rotated file (for audit)
- Domain-specific helper functions: `CaptureEvent()`, `ReplayEvent()`, `DiffEvent()`, `DBHookEvent()`, `SessionEvent()`
- Each event carries a structured `event` key plus domain-specific attributes (session ID, sequence, method, path, duration, etc.)
- Log directory: `~/.shadiff/logs/`

### 5.2 Configuration

- JSON-based config file at `~/.shadiff/config.json`
- Thread-safe `config.Store` with `Load()`, `Save()`, `Get()`, `Update(fn)` API
- Sensible defaults via `DefaultConfig()`: proxy listen on `:18080`, 10MB max body, 30s replay timeout, concurrency 1, no replay DB proxies unless configured, 1000 max diffs
- Default ignored headers: `Date`, `X-Request-Id`, `X-Trace-Id`, `Server`, `Content-Length`
- Supports per-command flag overrides (flags take precedence over config file)

### 5.3 Error Handling

- All commands return `error` from `RunE` handlers; Cobra prints and exits with code 1
- Errors are wrapped with `fmt.Errorf("context: %w", err)` for stack-traceable chains
- Storage operations skip corrupted JSONL lines with a structured warning log (`logger.Warn`) so resilience is preserved while making data loss visible
- Config, session metadata, replay record replacements, and diff results are persisted via atomic temp-file + `os.Rename` writes
- DB hook channel overflow is handled via non-blocking send with a warning log, preventing back-pressure from blocking the proxy pipeline
- Replay errors are collected per-record and summarized; they do not abort the entire replay

### 5.4 Concurrency

- `storage.FileStore` uses `sync.RWMutex` for thread-safe reads/writes
- `capture.Recorder` uses `sync.Mutex` for pending side-effect aggregation, with a background goroutine draining the side-effect channel
- `replay.WorkerPool` uses goroutine fan-out with `sync.WaitGroup` for concurrent replay
- DB hook proxies spawn per-connection goroutines with bidirectional `io.Copy` + sniffing
- Buffered channels (capacity 1000) between DB hooks and the recorder prevent tight coupling

### 5.5 Session Lifecycle

```
recording  -->  completed  -->  replayed
   (record)       (record done)    (replay done)
```

Sessions are identified by 8-character UUID short IDs and can be resolved by ID or name.

### 5.6 Extensibility Points

- `storage.SessionStore` / `RecordStore` / `DiffStore` interfaces allow alternative storage backends
- `dbhook.DBHook` interface allows additional database protocol support
- `reporter.Reporter` interface allows additional output formats
- `diff.Matcher` interface allows custom comparison logic
- `diff.Rule` system supports `ignore` and `custom` rule kinds with glob-style path matching
