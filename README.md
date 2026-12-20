# Shadiff - Shadow Traffic Semantic Comparison Tool

[中文文档](README_CN.md)

[![CI](https://github.com/zzqDeco/shadiff/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/zzqDeco/shadiff/actions/workflows/ci.yml)

## About

Shadiff is a shadow traffic semantic comparison tool for cross-framework / cross-language API migration validation. It uses a **record-replay-diff** three-stage pipeline: transparently captures the old API's complete behavior (inputs, outputs, database side effects) via reverse proxy, then replays the same inputs against the new API and performs semantic-level comparison of both sides' behavior.

## Features

- **HTTP Reverse Proxy Recording** — Transparent traffic capture via `httputil.ReverseProxy`, records full request/response pairs with timing
- **Database Protocol Proxying** — TCP-level black-box capture for MySQL (COM_QUERY), PostgreSQL (Simple/Extended Query), MongoDB (OP_MSG Wire Protocol), and Redis (RESP commands)
- **Concurrent Replay Engine** — Worker pool-based replay with configurable concurrency, request transformation (host/header substitution)
- **Semantic JSON Diff** — Recursive structural comparison with path tracking (e.g., `body.data.items[0].name`)
- **Configurable Rule System** — Ignore timestamps, UUIDs, numeric tolerance, array ordering via YAML rules
- **Multi-format Reporting** — Terminal (colored), JSON, and HTML reports with summary statistics
- **Session Management** — Full session lifecycle with JSONL streaming storage

## Tech Stack

| Technology | Version | Purpose |
|------------|---------|---------|
| Go | 1.25 | Primary language |
| Cobra | v1.8 | CLI framework |
| slog | stdlib | Structured logging with daily rotation |
| JSONL | - | Streaming record storage |

## Project Structure

```
shadiff/
├── main.go                            # CLI entry point
├── go.mod                             # Go 1.25 root module (github.com/zzqDeco/shadiff; minimal deps)
├── AGENTS.md                          # Agent & contributor workflow guide
├── CLAUDE.md                          # Developer guide
├── cmd/                               # CLI commands
│   ├── root.go                        # Cobra root, global flags
│   ├── runtime.go                     # Config/flag precedence & runtime init
│   ├── dbproxy.go                     # DB proxy spec parsing & hook group helpers
│   ├── record.go                      # shadiff record
│   ├── record_stop.go                 # shadiff record stop
│   ├── record_status.go               # shadiff record status
│   ├── replay.go                      # shadiff replay
│   ├── diff.go                        # shadiff diff
│   ├── report.go                      # shadiff report
│   ├── session.go                     # shadiff session (list/show/inspect/delete)
│   ├── doctor.go                      # shadiff doctor
│   └── version.go                     # shadiff version
├── internal/
│   ├── dbtype/                        # Supported DB proxy type registry
│   ├── diagnostics/                   # Read-only doctor diagnostic service
│   ├── sessioninspect/                # Session artifact & side-effect inspection service
│   ├── model/                         # Core data models
│   │   ├── session.go                 # Recording session
│   │   ├── record.go                  # Single behavior record (request+response+side effects)
│   │   ├── request.go                 # HTTP request/response models
│   │   ├── sideeffect.go              # Side effect model (DB operations, external calls)
│   │   └── diff.go                    # Diff result model
│   ├── config/                        # Configuration management
│   │   ├── config.go                  # Config type definitions + DefaultConfig()
│   │   ├── store.go                   # Deep-copy, atomic JSON file store (~/.shadiff/config.json)
│   │   └── validate.go                # Startup config validation
│   ├── capture/                       # Traffic capture layer
│   │   ├── proxy.go                   # HTTP reverse proxy (with Flush/Hijack/Unwrap)
│   │   ├── recorder.go                # Unified recorder, request-scoped attribution & persistence
│   │   └── dbhook/                    # Database protocol proxies
│   │       ├── hook.go                # DBHook interface + Group fan-in/flush
│   │       ├── tcp_proxy.go           # Shared transparent TCP proxy lifecycle
│   │       ├── mysql.go               # MySQL protocol proxy (COM_QUERY parsing)
│   │       ├── postgres.go            # PostgreSQL protocol proxy (SSLRequest + Simple/Extended Query)
│   │       ├── mongo.go               # MongoDB protocol proxy (OP_MSG + lightweight BSON)
│   │       └── redis.go               # Redis protocol proxy (RESP command parsing)
│   ├── storage/                       # Storage layer
│   │   ├── store.go                   # SessionStore/RecordStore/DiffStore interfaces
│   │   ├── filestore.go               # FileStore constructor & shared atomic write helper
│   │   ├── filestore_session.go       # Session CRUD & pruning
│   │   ├── filestore_record.go        # Streaming JSONL read/write/count & atomic replay replace
│   │   ├── filestore_artifact.go      # Lock-free atomic request-body artifact storage
│   │   ├── filestore_diff.go          # Atomic diff result persistence
│   │   └── filestore_path.go          # Session & artifact path-safety validation
│   ├── replay/                        # Replay engine
│   │   ├── engine.go                  # Replay orchestrator with context cancellation
│   │   ├── worker.go                  # Concurrent worker pool (redirects disabled)
│   │   └── transform.go               # Request transformation (base-path join + header rewrite)
│   ├── diff/                          # Semantic diff engine
│   │   ├── engine.go                  # Diff orchestrator, pairs records by sequence
│   │   ├── sideeffects.go             # Side-effect comparer registry
│   │   ├── json.go                    # Exact 64-bit numeric + recursive structural JSON diff
│   │   ├── db.go                      # SQL database diff (quote-aware normalization, per-DB-type)
│   │   ├── mongo.go                   # MongoDB structural operation diff
│   │   ├── redis.go                   # Redis command diff (lifecycle noise filtering)
│   │   ├── rules.go                   # Diff rules + built-in matchers + validation
│   │   └── rule_loader.go             # JSON/YAML rule file loader
│   ├── reporter/                      # Report generation
│   │   ├── reporter.go                # Reporter interface + factory
│   │   ├── terminal.go                # Colored terminal output (supports NO_COLOR)
│   │   ├── json.go                    # JSON format
│   │   ├── html.go                    # HTML report (pre-parsed embedded template)
│   │   └── summary.go                 # Grouped HTTP/SQL/MongoDB/Redis difference summary
│   ├── daemon/                        # Daemon process management
│   │   ├── pidfile.go                 # PID file read/write/check
│   │   ├── process_unix.go            # Unix process detach + signals
│   │   └── process_windows.go         # Windows process detach + signals
│   ├── logger/                        # Structured logging
│   │   └── logger.go                  # slog + cross-midnight daily rotation
│   └── integration/                   # Isolated Go submodule for Docker DB integration tests
│       ├── go.mod
│       └── db_sideeffects_test.go
├── examples/e2e/                      # Official reproducible Docker Compose E2E demo
│   ├── api/                           # Isolated Go submodule for demo API services
│   │   ├── go.mod
│   │   ├── main.go
│   │   └── Dockerfile
│   ├── assert/main.go                 # Zero-third-party-dep E2E assertion & summary helper
│   ├── docker-compose.yml
│   └── run.sh
├── plan/                              # Development roadmap
└── logs/                              # Runtime logs (gitignored)
```

## Getting Started

### Prerequisites

- **Go** >= 1.25

### Installation

```bash
go install github.com/zzqDeco/shadiff@latest
```

Or build from source:

```bash
git clone https://github.com/zzqDeco/shadiff.git
cd shadiff
go build -o shadiff .
```

## Development Branch Flow

- **Trunk-Based Development**: `main` is the only ongoing development branch.
- Develop in focused, short-lived `feat/*`, `fix/*`, `refactor/*`, `docs/*`, `test/*`, or `chore/*` branches created from `main`, open a pull request targeting `main`, and squash-merge after CI checks pass.
- **Immutable Releases**: Cut releases by pushing a new `release/vMAJOR.MINOR.PATCH` branch from the exact verified `main` commit (`git push origin main:refs/heads/release/vX.Y.Z`). Published `release/v*` branches and their tags are permanent archives — never delete, force-push, or append commits to them. Any fix must land on `main` and cut a new version.
- **GitHub Rulesets**: Repository-level rulesets protect `refs/heads/main` (PR required, `Test and build` and `DB side-effect integration` required status checks, squash/rebase merge only, no deletion/force-push), `refs/heads/release/v*` (no update/force-push/deletion after creation), and `refs/tags/v*` (no rewrite/deletion after creation).

GitHub Actions run `go vet ./...`, `go test -race -count=1 ./...`, and `go build -o shadiff .` on pushes and pull requests for `main`. Pushing a new `release/vMAJOR.MINOR.PATCH` branch from `main` validates immutability and source alignment, runs CI verification, builds Linux, macOS, and Windows archives for amd64 and arm64, verifies archive contents and version metadata, publishes SHA-256 checksums, creates the permanent tag, and publishes the GitHub Release.

Release assets can be checked locally after building `dist/`:

```bash
bash scripts/verify-release-assets.sh dist v0.8.0
```

Docker-backed database integration tests live in the isolated `internal/integration` Go submodule so the root `go.mod` stays free of database drivers and Testcontainers:

```bash
(cd internal/integration && go test -v -tags integration . -count=1 -timeout=20m)
```

The official E2E demo also has a manual GitHub Actions workflow named `E2E`. It runs the Docker Compose demo on demand and uploads the `.work` artifacts plus summary JSON for inspection.

### Official E2E Demo

Run the reproducible Docker Compose demo to exercise the real CLI across `record -> replay -> diff -> report` with HTTP, MySQL, PostgreSQL, MongoDB, and Redis side effects:

```bash
./examples/e2e/run.sh --assert
./examples/e2e/run.sh --assert --summary
./examples/e2e/run.sh --assert --binary /path/to/shadiff --summary-file /tmp/shadiff-e2e-summary.json
```

The demo writes isolated artifacts under `examples/e2e/.work/<run-id>/`, including `diff.json`, `report.html`, and optional summary JSON. See `examples/e2e/README.md` for ports, expected differences, release-binary validation, and troubleshooting.

`--assert`, `--summary`, and `--summary-file` use the Go-based helper in `examples/e2e/assert`; no `jq` dependency is required.

## Usage

### Environment Diagnostics

Run read-only diagnostics before integration tests, E2E demo runs, or release-binary acceptance:

```bash
shadiff doctor
shadiff doctor --format json
shadiff doctor --strict --e2e
```

`doctor` checks config validity, data/log directory visibility, supported DB proxy types, Docker / Docker Compose availability, and optional official E2E port availability. Missing optional tooling is reported as a warning; errors fail the command, and `--strict` also fails on warnings.

### 1. Record Traffic

Start a reverse proxy to capture traffic from the old API:

```bash
# Basic HTTP recording
shadiff record -t http://old-api:8080 -l :18080 -s "migration-v1"

# With MySQL protocol proxy
shadiff record -t http://old-api:8080 -l :18080 \
  --db-proxy mysql://:13306->:3306 -s "mysql-migration"

# Run as background daemon
shadiff record -D -t http://old-api:8080 -l :18080 -s "bg-session"

# With MongoDB protocol proxy
shadiff record -t http://old-api:8080 -l :18080 \
  --db-proxy mongo://:27018->:27017 -s "mongo-migration"

# With Redis protocol proxy
shadiff record -t http://old-api:8080 -l :18080 \
  --db-proxy redis://:16379->:6379 -s "redis-migration"

# Multiple database proxies
shadiff record -t http://old-api:8080 -l :18080 \
  --db-proxy mysql://:13306->:3306 \
  --db-proxy mongo://:27018->:27017 \
  --db-proxy redis://:16379->:6379 -s "full-migration"
```

Point your traffic to `localhost:18080` instead of the old API. All requests, responses, and database operations are recorded.
When recording uses DB proxies, Shadiff flushes hook-delivered side effects before each request scope closes so late-delivered in-window effects are less likely to be lost.

#### Daemon Mode

Run recording in the background and manage it with `stop` and `status`:

```bash
# Start daemon
shadiff record -D -t http://localhost:8080 -l :18080 -s "long-run"

# Check status
shadiff record status
shadiff record status -s "long-run"

# Stop daemon
shadiff record stop -s "long-run"
```

### 2. Replay Traffic

Replay recorded traffic against the new API:

```bash
shadiff replay -s "migration-v1" -t http://new-api:9090 -c 5
shadiff replay -s "migration-v1" -t http://new-api:9090 \
  --db-proxy mysql://:13307->:3306
```

When replay uses `--db-proxy`, DB side effects are captured into `replay-records.jsonl` and replay must stay serial (`--concurrency 1`).
If `--db-proxy` is omitted, replay falls back to `replay.dbProxies` from the config file.
Replay also flushes DB-hook telemetry before each request window is finalized so semantic diff sees in-window SQL, Mongo, and Redis side effects more reliably.

### 3. Compare Results

Run semantic diff on recorded vs replayed behavior:

```bash
# Basic diff
shadiff diff -s "migration-v1"

# With custom rules (ignore timestamps, UUIDs)
shadiff diff -s "migration-v1" -r rules.yaml --ignore-order

# JSON output for scripts/CI
shadiff diff -s "migration-v1" -o json

# Write CI JSON to a file
shadiff diff -s "migration-v1" -o json --output-file diff.json

# Fail CI when unignored differences are found
shadiff diff -s "migration-v1" --fail-on diff
```

`--fail-on` accepts `none` (default), `diff`, or `error`. Use `diff` to fail on any unignored difference, or `error` to fail only when unignored error-severity differences exist.

### 4. Generate Report

```bash
# Terminal output (default)
shadiff report -s "migration-v1"

# HTML report
shadiff report -s "migration-v1" -f html -o report.html

# JSON report
shadiff report -s "migration-v1" -f json -o report.json
```

Terminal, JSON, and HTML reports include a difference summary grouped by HTTP, SQL, MongoDB, Redis, and unknown side-effect categories.

### 5. Manage Sessions

```bash
shadiff session list
shadiff session show <session-id>
shadiff session inspect <session-id>
shadiff session inspect <session-id> --format json
shadiff session delete <session-id>
```

`session inspect` shows record/replay/diff artifact status, counts, storage paths, and database side-effect counts by type.

## Configuration

App configuration is stored at `~/.shadiff/config.json`:

Precedence:

```text
CLI flag > config.json > built-in defaults
```

If the config file does not exist, Shadiff creates it automatically on first run. You can also point to another file with `--config /path/to/config.json`.

| Block | Description |
|-------|-------------|
| `capture` | `listenAddr`, `maxBodySize`, `excludePaths`, `dbProxies` |
| `replay` | `concurrency`, `timeout`, `retryCount`, `delayMs`, `dbProxies` |
| `diff` | `ignoreHeaders`, `ignoreOrder`, `maxDiffs`, `rules`, `rulesFile` |
| `storage` | `dataDir`, `maxSessions` |
| `log` | `level`, `logDir` |

Example:

```json
{
  "capture": {
    "listenAddr": ":18080",
    "maxBodySize": 1048576,
    "excludePaths": ["/healthz"],
    "dbProxies": [
      {
        "type": "mysql",
        "listenAddr": ":13306",
        "targetAddr": "127.0.0.1:3306"
      }
    ]
  },
  "replay": {
    "concurrency": 5,
    "timeout": "30s",
    "retryCount": 1,
    "delayMs": 100,
    "dbProxies": [
      {
        "type": "mysql",
        "listenAddr": ":13307",
        "targetAddr": "127.0.0.1:3306"
      }
    ]
  },
  "diff": {
    "ignoreOrder": true,
    "maxDiffs": 500,
    "rulesFile": "rules.yaml"
  },
  "storage": {
    "dataDir": "D:/shadiff-data",
    "maxSessions": 100
  },
  "log": {
    "level": "info",
    "logDir": "D:/shadiff-data/logs"
  }
}
```

Notes:

- `capture.maxBodySize` truncates the inline recorded request/response body preview but keeps the original `bodyLen`.
- When a request body is truncated inline, Shadiff stores the full request body under the session directory and replay uses that artifact automatically.
- `capture.excludePaths` skips recording matching HTTP paths while still proxying them.
- `capture.dbProxies` uses the same format as `--db-proxy`.
- `diff.rulesFile` accepts JSON, YAML, or YML rule files.
- `storage.maxSessions` prunes the oldest non-recording sessions before creating a new one.

## Data Storage

All persistent data is stored under `~/.shadiff/`:

```
~/.shadiff/
├── config.json                        # Global configuration
├── logs/                              # Log files
└── sessions/
    └── {session-id}/
        ├── session.json               # Session metadata
        ├── records.jsonl              # Recorded behavior (JSONL streaming)
        ├── replay-records.jsonl       # Replay results
        ├── diff-results.json          # Diff results
        ├── artifacts/
        │   └── request-bodies/        # Full request-body artifacts used for faithful replay
        ├── pidfile                    # Daemon PID file (daemon mode only)
        └── daemon.log                 # Daemon stdout/stderr log (daemon mode only)
```

## DB Proxy Format

`--db-proxy` format: `<type>://<listen_addr>-><target_addr>`

Supported types: `mysql`, `postgres`, `mongo`, `redis`. Can be specified multiple times.

## Side-effect Storage Note

Starting with `v0.4.0`, the current and only database side-effect storage contract uses typed JSON payloads such as `database.sql`, `database.mongo`, and `database.redis`. Sessions recorded by `v0.3.x` and earlier used flat fields and are not migrated or supported by current diff/report flows.

## Documentation

- **Dev Guide**: `CLAUDE.md` — Architecture overview + engineering conventions
- **Roadmap**: `plan/` — Development phases and progress
