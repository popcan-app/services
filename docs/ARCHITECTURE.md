# Architecture

`popcan-app/services` has three layers:

1. **Patch and Build Pipeline (`scripts/`, `patches/`)**
   - `scripts/resolve.sh` queries GitHub `microg/GmsCore` tags matching `v0.3.<minor>.<build>` and emits the build matrix for `x86_64` and `arm64`.
   - `scripts/fetch.sh` shallow-clones upstream at the pinned tag with submodules, commits no permanent fork history, and applies `patches/01-*.patch` through `patches/04-*.patch`.
   - `scripts/build.sh` invokes Gradle for `:play-services-core:assembleVtmDefaultRelease` and `:vending-app:assembleDefaultRelease` with `-PpopcanAbi=<abi>`.
   - `scripts/package.sh` verifies ABI libraries are uncompressed (`ZIP_STORED`), checks package names, aligns and signs (it refuses to run without the signing secrets; the workflow skips the build with a warning then), and writes `SHA256SUMS-<arch>.txt`.

2. **Go Verification Tooling (`internal/recipe`, `cmd/servicesctl`)**
   - `internal/recipe` is pure (`MOD-3`): it validates untrusted GitHub refs JSON, `build.sh` options, and unified diff headers/hunks under strict caps (`MaxMetadataBytes`, `MaxScriptBytes`, `MaxPatchBytes`).
   - `cmd/servicesctl` checks local invariants (`check-recipe`) and tests patches directly against upstream raw files (`verify-upstream`).

3. **Device Contract (`popcan-app/device`)**
   - `device` exposes `device.gcm {mode}` (`real`, `synthetic`, `off`) writing `Settings.Global["popcan_gcm_mode"]`.
   - When clone users sleep via `profiles.stop`, `popcan-data` reads `popcan_mcs.json` and maintains lightweight MCS standby sockets under the clone's `com.google.android.gms` UID, waking the clone before acking incoming pushes so upstream `McsService` delivers them normally.
