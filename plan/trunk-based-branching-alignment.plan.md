# Trunk-Based Branching & Immutable Release Alignment Plan

## Goal

Close out the completed `v0.5-release-hardening` work and align Shadiff's branch management and release automation with the trunk-based + immutable release-branch model (`main`-only development + permanent `release/vMAJOR.MINOR.PATCH` archive branches).

## Scope

- Mark `plan/v0.5-release-hardening.plan.md` as `Completed` in `plan/README.md`.
- Update `.github/workflows/ci.yml` and `.github/workflows/integration.yml` to target `main` only and support `workflow_call` reuse.
- Update `.github/workflows/release.yml` to trigger on new immutable `release/vMAJOR.MINOR.PATCH` branches cut from the exact verified `main` commit, run CI verification, build & verify cross-platform assets, create the permanent tag, and publish the GitHub Release.
- Synchronize `AGENTS.md`, `CLAUDE.md`, `README.md`, and `README_CN.md` with the new branch and release conventions.

## Approach

- Promote remaining `dev` changes into `main`, switch GitButler target to `origin/main`, and remove deprecated `dev` and `master` branches.
- Keep `main` as the single ongoing development branch; all feature/fix/refactor/docs/test/chore PRs target `main` and are squash-merged after CI passes.
- Treat `release/vMAJOR.MINOR.PATCH` branches and their corresponding `vMAJOR.MINOR.PATCH` tags as immutable archives; any subsequent fix lands on `main` and cuts a new version.

## Tasks

- [x] Promote `dev` into `main` and remove deprecated `dev` / `master` branches.
- [x] Mark `plan/v0.5-release-hardening.plan.md` as `Completed` in `plan/README.md`.
- [x] Align `.github/workflows/ci.yml`, `.github/workflows/integration.yml`, and `.github/workflows/release.yml`.
- [x] Sync `AGENTS.md`, `CLAUDE.md`, `README.md`, and `README_CN.md`.

## Verification

- `go vet ./...`
- `go test -race ./...`
- `go build -o shadiff .`
- Confirm CI and Integration workflows pass on the PR targeting `main`.
