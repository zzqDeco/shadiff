# mongo.go Technical Reference

## 1. File Location
- Project: shadiff
- Source file: internal/diff/mongo.go
- Doc file: doc/src/internal/diff/mongo.go.plan.md
- File type: Go source
- Module: shadiff/internal/diff

## 2. Core Responsibility
- Compares MongoDB side effects between recorded and replayed traffic, detecting differences in operation counts, collection names, operation types, and database names.
- Changes to this file should be kept in sync with project-level documentation.

## 3. Inputs & Outputs
- Input sources: Two `[]model.SideEffect` slices (original and replay) containing captured MongoDB operations.
- Output results: `[]model.Difference` reporting operation count mismatches and per-operation field differences.

## 4. Key Implementation Details
- Structs/interfaces: None (package-level functions only).
- Exported functions/methods:
  - `CompareMongoSideEffects(original, replay)` -- compares MongoDB side effects:
    1. Filters both slices to include only `database.type == "mongo"` effects with a non-nil `database.mongo` payload.
    2. Compares operation counts.
    3. Pairs operations by order (index) and compares:
       - `Collection` and `Operation` -- error severity if different.
       - `Database` -- warning severity if different.
       - `Filter`, `Update`, and `Documents` -- recursively compared structurally via `JSONDiffer.compareValues` (`DiffMongoOp`, error severity).
       - `DocCount` -- error severity when `Documents` is absent on both sides and counts differ.
- Unexported functions/methods:
  - `filterMongoEffects(effects)` -- filters side effects where `Type == SideEffectDB`, database type is `mongo`, and the MongoDB payload is present.
- Key behaviors:
  - Database name differences are treated as warnings (lower severity than collection/operation differences) since database routing may legitimately differ between environments.
  - Operations are compared positionally by index, same as the SQL comparator in `db.go`.
  - All differences use the `DiffMongoOp` kind constant.

## 5. Dependencies
- Internal: `shadiff/internal/dbtype`, `shadiff/internal/model`
- External:
  - Standard library: `fmt`.

## 6. Change Impact
- `sideeffects.go` registers this comparer for engine-side record/replay comparison.
- Changes to the comparison fields or severity levels affect how MongoDB operation differences are reported and whether they cause match failures.

## 7. Maintenance Notes
- Consider comparing MongoDB query filters and update documents for deeper semantic analysis.
- The positional pairing assumption may not hold if MongoDB operations are non-deterministically ordered; consider an unordered comparison mode or grouping by collection+operation.
- The separation between `db.go` (SQL), `mongo.go` (MongoDB), and `redis.go` (Redis) keeps database-specific comparison concerns isolated.
- `engine.go` reaches this comparer through `CompareSideEffects`.
