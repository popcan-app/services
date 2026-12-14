# Decisions

## 1. Thin patch set over full microG fork (2026-12-14)

Keeping four minimal unified-diff patches against upstream `microg/GmsCore` release tags rather than a permanent fork branch eliminates merge churn across upstream releases while giving full control over headless defaults, per-profile push policy (`popcan_gcm_mode`), MCS credential handoff (`popcan_mcs.json`), and per-ABI uncompressed packaging.

## 2. Out-of-process MCS standby via `popcan_mcs.json` (2026-12-14)

Rather than merging a multi-tenant rewrite across `microG`'s ContentProviders and SQLite databases (which have wide surface area and high upstream rebase cost), each clone profile runs standard `com.google.android.gms` when active (getting its own `GSF Android ID` and `popcan-net` proxy route natively) and exports `(androidId, securityToken, lastPersistentId)` atomically to `files/popcan_mcs.json` so `popcan-data` can hold dormant MCS sockets at minimal RAM while clones are stopped.

## 3. Repository layout mirroring `popcan-app/browser` (2026-12-14)

Uses `Apache-2.0` licensing matching upstream `microG`, `cmd/servicesctl` + `internal/recipe` (`SEC-2` bounded validators and fuzz targets), and pinned GitHub Actions workflows with build provenance and keyless `cosign` signing.
