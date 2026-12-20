# Shadiff Development Plan Index

## Status Legend

| Mark | Meaning |
|------|---------|
| Pending | Not yet started |
| In Progress | Currently being implemented |
| Completed | Done and verified |

## Active Plan Documents

| Document | Description | Status |
|----------|-------------|--------|
| `plan/capture-stream-request-bodies.plan.md` | Stream request body capture and avoid eager buffering for skipped or large requests | Completed |
| `plan/request-body-artifacts.plan.md` | Persist full request-body artifacts so replay can reconstruct large or partially-consumed requests faithfully | Completed |
| `plan/dbhook-flush-barriers.plan.md` | Add explicit DB-hook flush barriers so capture/replay attribution does not lose late-delivered side effects | Completed |
| `plan/dbhook-flush-drain-race.plan.md` | Fix DB hook group flush drain synchronization so forwarded side effects reach the shared sink before flush returns | Completed |
| `plan/replay-db-sideeffects.plan.md` | Close the DB side-effect replay and diff loop for MySQL, PostgreSQL, and MongoDB | Completed |
| `plan/request-scoped-sideeffect-attribution.plan.md` | Replace next-record side-effect attachment with request-scoped attribution | Completed |
| `plan/diff-ci-output.plan.md` | Make `shadiff diff` produce stable machine-readable output and CI-friendly exit codes | Completed |
| `plan/ci-release-automation.plan.md` | Add GitHub Actions CI checks and cross-platform release asset automation | Completed |
| `plan/v0.1.1-stability.plan.md` | Harden release automation and add Docker-backed DB side-effect integration coverage | Completed |
| `plan/v0.2.0-e2e-usability.plan.md` | Add an official reproducible E2E demo across HTTP and DB side effects | Completed |
| `plan/redis-sideeffects.plan.md` | Add Redis DB proxy capture, replay attribution, semantic diff, integration tests, and E2E demo coverage | Completed |
| `plan/sideeffect-architecture-refactor.plan.md` | Refactor side-effect payloads, DB type registry, diff comparer dispatch, and DB hook TCP lifecycle | Completed |
| `plan/v0.4-sideeffect-regression.plan.md` | Harden v0.4 typed side-effect JSON, diff registry, reporter output, and E2E assertions | Completed |
| `plan/v0.5.0-usability.plan.md` | Add doctor diagnostics, E2E acceptance summaries, session inspection, report summaries, and a manual E2E workflow | Completed |
| `plan/v0.5-release-hardening.plan.md` | Block v0.5.0 release until CLI service extraction, DB hook lifecycle tests, storage split, E2E helper, and command test split are complete | Completed |
| `plan/trunk-based-branching-alignment.plan.md` | Align branch management and release automation to trunk-based `main` development and immutable `release/vX.Y.Z` branches | Completed |
| `plan/p0-lifecycle-and-flush.plan.md` | Fix DB proxy Stop hang, replay flush window timing, record bind error handling, and Windows daemon stop signal | Completed |
| `plan/p0-storage-safety-and-jsonl.plan.md` | Enforce FileStore session/record path safety, remove 10MB JSONL scanner line cap, and bound replay response body capture | Completed |
| `plan/v0.6-replay-fidelity-and-parallel-flush.plan.md` | Parallelize DB-hook flushes, atomically replace replay records, disable replay redirects, add context cancellation, and normalize base-path joining | Completed |
| `plan/v0.6-diff-precision-and-rules.plan.md` | Preserve 64-bit JSON number precision, fix rule wildcards/patterns/validation, canonicalize headers, and prioritize unignored errors in diff truncation | Completed |
| `plan/v0.6-cli-output-and-reporter-consistency.plan.md` | Keep CLI stdout clean, stop mutating global flag vars, unify reporters with NO_COLOR/query/message fixes, keep utility commands read-only, and validate DB proxy specs | Completed |
| `plan/v0.7-dbhook-sql-protocols-and-diff.plan.md` | Handle Postgres SSLRequest/TLS passthrough, filter MySQL handshake packets by seqID, quote-aware SQL normalization, and per-DB-type SQL diffing | Completed |
| `plan/v0.7-dbhook-mongo-redis-and-diff.plan.md` | Extend lightweight in-house Mongo OP_MSG/BSON parsing and structural diff, harden Redis framing/noise filtering, and tighten residual side-effect handling | Completed |
| `plan/v0.7-capture-streaming-and-concurrency-guard.plan.md` | Add Flush/Hijack/Unwrap streaming support to capture proxy and track/warn on ambiguous concurrent DB side-effect attribution | Completed |
| `plan/v0.8-runtime-logger-config-storage-hardening.plan.md` | Harden logger daily rotation/concurrency, config deep-copy/atomic updates/validation, storage atomic writes/streaming count, and CLI daemon flag/update error handling | Completed |
| `plan/v0.8-module-path-and-dependency-split.plan.md` | Rename module to `github.com/zzqDeco/shadiff`, split `examples/e2e/api` and `internal/integration` submodules, and polish diagnostics/session inspection | Completed |
| `plan/v0.8-docs-sync-and-rulesets.plan.md` | Sync project-level docs and READMEs to `github.com/zzqDeco/shadiff` architecture and enable platform-level GitHub Rulesets for `main` and `release/v*` | Completed |

## Phase History

| Phase | Description | Status |
|-------|-------------|--------|
| Phase 1 | Foundation (model/config/logger/storage/CLI) | Completed |
| Phase 2 | Core Record & Replay (capture/replay) | Completed |
| Phase 3 | Diff Engine (diff) | Completed |
| Phase 4 | Reporting & DB Hooks (reporter/dbhook) | Completed |
| Phase 5 | Config Runtime Integration | Completed |
| Phase 6 | Test Hardening | Completed |
