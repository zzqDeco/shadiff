# filestore_path.go Technical Reference

## 1. File Location
- Project: shadiff
- Source file: internal/storage/filestore_path.go
- Doc file: doc/src/internal/storage/filestore_path.go.plan.md
- File type: Go source
- Module: shadiff/internal/storage

## 2. Core Responsibility
- Provides private path-safety helpers for `FileStore`.
- Validates session IDs, artifact record IDs, and session-relative request-body artifact refs before any filesystem operation.

## 3. Inputs & Outputs
- Input sources: session ID, record ID, and session-relative artifact ref.
- Output results: validated absolute filesystem path or a descriptive error.

## 4. Key Implementation Details
- `validatePathSegment()` rejects empty values, `.`, `..`, NUL bytes, path separators (`/` and `\`), volume prefixes, and multi-segment names.
- `sessionDir()` resolves `{baseDir}/{sessionID}` and verifies with `filepath.Rel()` that the result stays strictly inside `fs.baseDir`.
- `requestBodyArtifactPath()` validates the session ID first, rejects empty/absolute/traversal refs, and confirms the resolved path remains under the session directory.

## 5. Dependencies
- External: Go standard library only.

## 6. Change Impact
- Changes affect artifact replay safety and request-body artifact reads.

## 7. Maintenance Notes
- Add future storage path validation helpers here rather than scattering path checks across store files.

