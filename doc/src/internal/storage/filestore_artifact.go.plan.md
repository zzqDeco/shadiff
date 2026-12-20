# filestore_artifact.go Technical Reference

## 1. File Location
- Project: shadiff
- Source file: internal/storage/filestore_artifact.go
- Doc file: doc/src/internal/storage/filestore_artifact.go.plan.md
- File type: Go source
- Module: shadiff/internal/storage

## 2. Core Responsibility
- Implements request-body artifact read/write support for `FileStore`.
- Stores full request bodies outside JSONL while preserving session-relative references.

## 3. Inputs & Outputs
- Input sources: session ID, record ID, request-body `io.Reader`, and session-relative artifact refs.
- Output results: files under `artifacts/request-bodies/` and opened `io.ReadCloser` handles.

## 4. Key Implementation Details
- `SaveRequestBodyArtifact()` resolves and validates `sessionID` under `fs.mu.RLock()` plus `recordID` via `validatePathSegment()`, then streams `io.Copy` outside the store write lock into a temp file under `artifacts/request-bodies/` and commits `artifacts/request-bodies/<recordID>.bin` atomically via `os.Rename`, returning a slash-normalized session-relative path.
- `OpenRequestBodyArtifact()` validates both `sessionID` and refs through `requestBodyArtifactPath()` before opening files under `fs.mu.RLock()`.

## 5. Dependencies
- External: Go standard library only.

## 6. Change Impact
- Changes affect large request-body capture and replay reconstruction.

## 7. Maintenance Notes
- Keep path validation in the shared path helper so artifact reads cannot escape the session directory.

