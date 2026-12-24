# Agent guide

Read [docs/RULES.md](docs/RULES.md) first: the rules of every popcan-app repository, synced from formula. Then [docs/PLAN.md](docs/PLAN.md) and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md). [docs/DECISIONS.md](docs/DECISIONS.md) records what was decided and why; [docs/QUESTIONS.md](docs/QUESTIONS.md) lists what the maintainer still has to decide, each with a recommended answer.

`popcan-app/services` builds patched latest-release `microg/GmsCore` and companion store APKs for 64-bit Android (`x86_64` and `arm64`) used by `popcan-app/device`. It applies thin unified diff patches on top of clean upstream release tags (`v0.3.18.252432` default) with headless defaults, push-policy routing (`popcan_gcm_mode`), MCS credential handoff (`popcan_mcs.json`), log calls without content, and uncompressed ABI packaging.

Status: repository structure, recipe checker (`servicesctl`), build scripts, hardened workflows, and upstream `v0.3.18.252432` patches are initialized and verified. Releases `0.3.18.252432` and `0.3.18.252432-r2` exist; the second passed [docs/SMOKE.md](docs/SMOKE.md) on arm64. Run `make check` before considering a change done.

## Layout

- `cmd/servicesctl`: CLI composition root checking recipe invariants locally (`check-recipe`) and against upstream `microg/GmsCore` tags (`verify-upstream`)
- `internal/recipe`: pure parsers and validators for GitHub tag metadata, Gradle build script invariants, and unified diff patches (declared `SEC-2` untrusted-input boundary)
- `internal/dexlog`: finds calls in a dex file that can write content to the log (declared `SEC-2` boundary)
- `revisions.toml`: the revision of each upstream version, raised when a patch is fixed after a release
- `permissions/`: the privileged permission allowlist an image needs
- `smoke/`, `scripts/smoke.sh`: the test on the device image
- `patches/`: ordered upstream patches (`01-*.patch` .. `07-*.patch`) applied on top of clean upstream release tags
- `scripts/`: upstream resolve, fetch, patch, Gradle build, APK packaging/signing scripts; `check-cla.sh`, `check-fast.sh`, `fuzz.sh`, and `siblings-refs.sh` are synced from formula
- `docs/`: repository documents (`SMOKE.md`, `RULES.md`, `PLAN.md`, `ARCHITECTURE.md`, `DECISIONS.md`, `QUESTIONS.md`)

Go module `github.com/popcan-app/services`.

## Commands

- `make check`: the gate (golangci-lint, go vet, go test -race, linux cross-vet, binary build, recipe validation, shell syntax, `formula check`)
- `make check-fast`: the quick loop over what changed
- `make fmt`: format this repository only
- `make fuzz`, `make network`: fuzzing and upstream `microg/GmsCore` tag `git apply --check` verification

## Rules for this repository

- A job that runs upstream code (`scripts/fetch.sh`, `scripts/build.sh`) gets no secret, no write permission and no cache; only the `release` job signs (docs/DECISIONS.md 9).
- Untrusted input (`SEC-2`): GitHub tag ref JSON, `build.sh` scripts, and unified diff patch files and `revisions.toml` parsed by `internal/recipe`, and dex files parsed by `internal/dexlog`, are treated as untrusted byte slices with bounded readers and fuzz targets (`FuzzResolveRelease`, `FuzzValidatePatchSet`, `FuzzParseRevisions`, `FuzzScan`).
- Patches in `patches/` must apply cleanly (`git apply --check`) against the pinned upstream `microg/GmsCore` tag without hunk fuzz or path traversal.
- A change under `patches/` or to `scripts/build.sh` after a release raises the revision in `revisions.toml` in the same push; the workflow refuses it otherwise.
- Nothing but `QuietLog` writes to the Android log, and it never gets a message. No exceptions, not even behind a setting.
- Packaging and runtime invariants checked by `internal/recipe` (`CheckIn.ENABLED`, `Gcm.ENABLE_GCM`, `popcan_gcm_mode`, `popcan_mcs.json`, `useLegacyPackaging false`, `popcanAbi`, `:play-services-core:assembleVtmDefaultRelease`, `:vending-app:assembleDefaultRelease`) may not be relaxed without recording a superseding decision in `docs/DECISIONS.md`.
