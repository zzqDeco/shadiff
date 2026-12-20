# db.go Technical Reference

## 1. File Location
- Project: shadiff
- Source file: internal/diff/db.go
- Doc file: doc/src/internal/diff/db.go.plan.md
- File type: Go source
- Module: shadiff/internal/diff

## 2. Core Responsibility
- Compares SQL database (MySQL/PostgreSQL) side effects between recorded and replayed traffic, detecting differences in query counts and SQL statement content.
- Changes to this file should be kept in sync with project-level documentation.

## 3. Inputs & Outputs
- Input sources: Two `[]model.SideEffect` slices (original and replay) containing captured database operations.
- Output results: `[]model.Difference` reporting query count mismatches and SQL statement differences.

## 4. Key Implementation Details
- Structs/interfaces: None (package-level functions only).
- Exported functions/methods:
  - `CompareDBSideEffects(original, replay)` -- compares SQL side effects grouped by DB type (`mysql`, `postgres`):
    1. Filters MySQL and PostgreSQL typed SQL payloads independently.
    2. When both `mysql` and `postgres` appear in a record pair, compares each DB type under `sideEffects.db.mysql` and `sideEffects.db.postgres` so queries never cross-compare across engines; when at most one SQL DB type is active, preserves `sideEffects.db` paths.
    3. Compares query counts and pairs statements by order within each group using `normalizeSQL`.
    4. Returns differences with `DiffDBQueryCount` or `DiffDBQuery` kinds.
- Unexported functions/methods:
  - `normalizeSQL(sql)` -- quote-aware normalizer that collapses whitespace and uppercases SQL keywords outside quotes while preserving exact case and whitespace inside `'...'`, `"..."`, and `` `...` `` literals (including doubled-quote and backslash escapes).
  - `filterByType(effects, dbTypes...)` -- filters side effects where `Type == SideEffectDB`, the database type matches, and `database.sql` is present.
- Key behaviors:
  - SQL normalization enables comparison that ignores formatting differences (whitespace, casing).
  - Queries are compared positionally (by index), not by content matching; reordered queries will be reported as different.
  - Only the minimum overlapping count of queries is compared element-by-element; extra queries on either side are captured only by the count difference.

## 5. Dependencies
- Internal: `shadiff/internal/dbtype`; `shadiff/internal/model` for typed side effects and differences.
- External:
  - Standard library: `fmt`, `strings`.

## 6. Change Impact
- This function is registered through `sideeffects.go`; the diff engine does not call it directly.
- Changes to `normalizeSQL` affect what SQL differences are detected vs. ignored.
- Changes to `filterByType` affect which database types are included in comparison.

## 7. Maintenance Notes
- The SQL normalization is basic (whitespace + case); it does not handle parameter placeholder differences, comments, or dialect-specific syntax.
- Consider adding support for comparing query parameters/bindings, not just the SQL text.
- Registering/unregistering the SQL comparer happens in `sideeffects.go`.
- Positional pairing may produce misleading results if query order legitimately differs between recorded and replayed runs; consider adding an unordered comparison mode.
