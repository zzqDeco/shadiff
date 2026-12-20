# logger.go Technical Reference

## 1. File Location
- Project: shadiff
- Source file: internal/logger/logger.go
- Doc file: doc/src/internal/logger/logger.go.plan.md
- File type: Go source
- Module: shadiff

## 2. Core Responsibility
- Provides a global structured logger based on `log/slog`, with output to both stderr and a daily-rotated log file.
- Offers domain-specific convenience functions for logging capture, replay, diff, database hook, and session events with consistent prefixes and attributes.
- Changes to this file should be kept in sync with project-level documentation.

## 3. Inputs & Outputs
- Input sources: `Init(logDir, level string, daemonMode ...bool)` receives a log directory, configured log level (`debug`/`info`/`warn`/`error`), and optional daemon mode flag; convenience functions receive event names, messages, and structured attributes.
- Output results: Log entries written to stderr + a daily-rotated log file (`{logDir}/shadiff-YYYY-MM-DD.log`) in normal mode, or file-only in daemon mode. Rotation checks the current date on every write so long-running processes roll over across midnight automatically.

## 4. Key Implementation Details
- Structs/interfaces:
  - `dailyFileWriter` (unexported) -- Mutex-protected `io.Writer` that tracks `currentDate` and automatically rotates `shadiff-YYYY-MM-DD.log` across midnight on each `Write()`. Marks itself closed on `Close()` so in-flight writes cannot re-open a closed file.
- Exported functions/methods:
  - `Init(logDir, level string, daemonMode ...bool) error` -- Initializes the global logger using `dailyFileWriter`, honors the configured level (`debug`, `info`, `warn`, `error`), swaps the global `atomic.Pointer[slog.Logger]`, and updates `slog.SetDefault`.
  - `Close()` -- Clears the global logger pointer and flushes/closes the active `dailyFileWriter`. Safe to call concurrently or repeatedly.
  - `L() *slog.Logger` -- Atomically loads the global logger instance; falls back to `slog.Default()` if `Init()` has not been called or after `Close()`.
  - `CaptureEvent(event string, attrs ...any)` -- Logs with "[CAPTURE]" prefix.
  - `ReplayEvent(event string, attrs ...any)` -- Logs with "[REPLAY]" prefix.
  - `DiffEvent(event string, attrs ...any)` -- Logs with "[DIFF]" prefix.
  - `DBHookEvent(event string, dbType string, attrs ...any)` -- Logs with "[DBHOOK]" prefix and `dbType` attribute.
  - `SessionEvent(event string, sessionID string, attrs ...any)` -- Logs with "[SESSION]" prefix and `session_id` attribute.
  - `Error(msg string, err error, attrs ...any)` -- Logs at error level; safely logs `"<nil>"` when `err == nil` instead of panicking.
  - `Debug(msg string, attrs ...any)` -- Logs at debug level.
  - `Info(msg string, attrs ...any)` -- Logs at info level.
  - `Warn(msg string, attrs ...any)` -- Logs at warning level.
- Constants: None.
- Package-level variables: `instance` (`atomic.Pointer[slog.Logger]`), `logWriter` (`*dailyFileWriter`), `mu` (`sync.Mutex`), `nowFunc` (`func() time.Time` test seam).

## 5. Dependencies
- Internal: None.
- External:
  - `fmt` -- Error message formatting.
  - `io` -- `MultiWriter` for dual output.
  - `log/slog` -- Structured logging (Go 1.21+ stdlib).
  - `os` -- File operations, stderr, PID retrieval.
  - `path/filepath` -- Log directory path construction.
  - `sync`, `sync/atomic` -- Mutex for lifecycle serialization and atomic pointer for lock-free `L()`.
  - `time` -- Daily log file naming and midnight rotation.

## 6. Change Impact
- All packages that call `logger.L()`, `logger.Info()`, `logger.Error()`, or any domain event function depend on this initialization.
- Changing the log format (e.g., from `TextHandler` to `JSONHandler`) affects log parsing tools and monitoring integrations.
- Changing the file naming pattern affects log rotation and cleanup scripts.

## 7. Maintenance Notes
- `Init()` closes any previously opened `dailyFileWriter` before opening a new one, making it safe to call multiple times (e.g., on config reload or in tests).
- `Error()` handles `err == nil` safely by formatting `"<nil>"`.
- Daily rotation checks the current date on every write and opens a new `shadiff-YYYY-MM-DD.log` file across midnight. Old log files are not automatically deleted.
- The `AddSource: false` setting in the handler options suppresses source file/line information from log entries. Set to `true` during development for easier debugging.
- Domain convenience functions (`CaptureEvent`, `ReplayEvent`, etc.) use `slog.Info` level; consider parameterizing the level if finer control is needed.
