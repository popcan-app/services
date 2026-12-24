# Architecture

`popcan-app/services` has three layers:

1. **Patch and Build Pipeline (`scripts/`, `patches/`)**
   - `scripts/resolve.sh` queries GitHub `microg/GmsCore` tags matching `v0.3.<minor>.<build>` or `v0.3.<minor>.<point>.<build>` and emits the build matrix for `x86_64` and `arm64`, with the revision from `revisions.toml` in the version. `scripts/check-revision.sh` stops the workflow when a released version has changed patches.
   - `scripts/fetch.sh` shallow-clones upstream at the pinned tag with submodules, commits no permanent fork history, and applies `patches/01-*.patch` through `patches/07-*.patch`.
   - `scripts/build.sh` invokes Gradle for `:play-services-core:assembleVtmDefaultRelease` and `:vending-app:assembleDefaultRelease` with `-PpopcanAbi=<abi>` and `-PpopcanRevision=<revision>`. During the build, `quietLog` in the root `build.gradle` rewrites the bytecode of both applications and all their libraries: `Log.v`, `d`, `i` and `println` disappear, `w`, `e`, `wtf` and `printStackTrace()` go to `QuietLog` with only the place and the error, `System.out`, `System.err` and loggers of `java.util.logging` write nowhere.
   - `scripts/collect.sh` copies the unsigned packages and their checksums (`UNSIGNED-<arch>.txt`) out of the checkout.
   - `scripts/package.sh` checks those checksums and that ABI libraries are uncompressed (`ZIP_STORED`), aligns, signs, refuses any other signer or package name, and writes `metadata-<arch>.json` and `SHA256SUMS-<arch>.txt`. It refuses to run without the signing secrets. `servicesctl check-apk` reads the dex files of both packages and fails the release when any class but `QuietLog` still makes a log call.
   - `scripts/publish.sh` deletes an unfinished draft of the version, uploads everything to a new draft and publishes it.
   - `build.yml` runs these in separate jobs (Decision 9): `resolve` skips a released version, `key` stops when the signing key is not set, `build` compiles each architecture with a read-only token and no secrets, `release` signs, attests and publishes. Only `main` runs it.

2. **Go Verification Tooling (`internal/recipe`, `internal/dexlog`, `cmd/servicesctl`)**
   - `internal/recipe` is pure (`MOD-3`): it validates untrusted GitHub refs JSON, `build.sh` options, and unified diff headers/hunks under strict caps (`MaxMetadataBytes`, `MaxScriptBytes`, `MaxPatchBytes`).
   - `internal/dexlog` lists the calls in a dex file that can write content to the log.
   - `cmd/servicesctl` checks local invariants (`check-recipe`) and tests patches directly against upstream raw files (`verify-upstream`).

3. **Device Contract (`popcan-app/device`)**
   - `device` exposes `device.gcm {mode}` (`real`, `synthetic`, `off`) writing `Settings.Global["popcan_gcm_mode"]`. `PopcanGcmModeJob` watches the setting with a content-triggered job, so it works while the process of microG is gone.
   - When clone users sleep via `profiles.stop`, `popcan-data` reads `popcan_mcs.json` and maintains lightweight MCS standby sockets under the clone's `com.google.android.gms` UID, waking the clone before acking incoming pushes so upstream `McsService` delivers them normally.
