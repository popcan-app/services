# Plan

1. Maintain thin, rebasable patches against latest upstream `microg/GmsCore` `v0.3.*` tags rather than vendor-locking a full fork tree.
2. Verify every patch cleanly against upstream (`servicesctl verify-upstream`) in CI (`make check`) and before releases.
3. Build signed `x86_64` and `arm64` APKs (`gms-<version>-<arch>.apk`, `vending-<version>-<arch>.apk`) with uncompressed native libraries (`ZIP_STORED`), provenance attestations, and `cosign` signatures in GitHub Actions.
4. Keep `popcan-app/device` decoupled from upstream microG internals by reading only `files/popcan_mcs.json` for dormant clone MCS standby and configuring push policy via `Settings.Global["popcan_gcm_mode"]`.
5. Try every change of a patch on the device image with [SMOKE.md](SMOKE.md) and raise the revision in `revisions.toml` before the push.
