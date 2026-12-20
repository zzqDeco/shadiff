# store.go Technical Reference

## 1. File Location
- Project: shadiff
- Source file: internal/config/store.go
- Doc file: doc/src/internal/config/store.go.plan.md
- File type: Go source
- Module: shadiff

## 2. Core Responsibility
- Provides a thread-safe configuration store (`Store`) that loads, saves, and atomically updates the application configuration, persisted as `~/.shadiff/config.json`.
- Acts as the single source of truth for runtime configuration across all components.
- Changes to this file should be kept in sync with project-level documentation.

## 3. Inputs & Outputs
- Input sources: Reads configuration from `~/.shadiff/config.json` on disk; receives programmatic updates via the `Update` method.
- Output results: Provides `AppConfig` copies to consumers via `Get()`; writes updated configuration back to the JSON file via `Save()` and `Update()`.

## 4. Key Implementation Details
- Structs/interfaces:
  - `Store` -- Thread-safe config holder. Unexported fields: `path` (file path string), `config` (*AppConfig), `mu` (sync.RWMutex).
- Exported functions/methods:
  - `NewStore() (*Store, error)` -- Creates a store, ensures `~/.shadiff/` directory exists, loads config from file or falls back to `DefaultConfig()`.
  - `(s *Store) Load() error` -- Reads and unmarshals config from file. Uses `DefaultConfig()` as the base before unmarshaling to preserve defaults for missing fields.
  - `(s *Store) Save() error` -- Acquires the write lock, marshals config with indented JSON formatting, and writes atomically via temp file + `os.Rename`.
  - `(s *Store) Get() *AppConfig` -- Returns a deep copy of the current config (`cloneAppConfig`, including slices and `*Rule.Tolerance`) under the read lock.
  - `(s *Store) Update(fn func(*AppConfig)) error` -- Clones the current config, applies `fn` to the clone, writes atomically via temp file + `os.Rename`, and swaps in-memory state only if the disk write succeeds.
  - `(s *Store) DataDir() string` -- Returns the configured data directory, defaulting to `~/.shadiff` if not explicitly set.
- Constants: None.

## 5. Dependencies
- Internal: `config.go` (same package) -- uses `AppConfig` and `DefaultConfig()`.
- External:
  - `encoding/json` -- JSON marshaling/unmarshaling.
  - `os` -- File I/O, user home directory lookup.
  - `path/filepath` -- Path construction.
  - `sync` -- RWMutex for thread safety.

## 6. Change Impact
- Changes to `Store` methods affect all components that read or write configuration at runtime.
- The file path `~/.shadiff/config.json` is hardcoded in `NewStore()`; changing it affects where users store their config.
- `Get()` returns a deep copy (`cloneAppConfig`), isolating callers from mutating internal slices or `*Rule.Tolerance` pointers.
- `DataDir()` is used by the storage layer and logger to determine where data and logs are written.

## 7. Maintenance Notes
- `Load()` uses `DefaultConfig()` as the unmarshal target, so any fields missing from the JSON file will retain their default values. This provides forward-compatible config loading.
- `Get()` deep-copies all slice and pointer fields (`ExcludePaths`, `Capture.DBProxies`, `Replay.DBProxies`, `IgnoreHeaders`, `Rules` including `Paths` and `*Tolerance`); extend `cloneAppConfig` whenever new reference-typed fields are added to `AppConfig`.
- `Save()` and `Update()` use temp-file + `os.Rename` atomic writes, and `Update()` preserves previous in-memory state on disk write failure.
- `NewStoreWithPath()` initializes missing config files from defaults and surfaces parse or permission errors instead of silently ignoring them.
