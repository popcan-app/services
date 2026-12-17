# Decisions

## 1. Thin patch set over full microG fork (2026-12-14)

Keeping four minimal unified-diff patches against upstream `microg/GmsCore` release tags rather than a permanent fork branch eliminates merge churn across upstream releases while giving full control over headless defaults, per-profile push policy (`popcan_gcm_mode`), MCS credential handoff (`popcan_mcs.json`), and per-ABI uncompressed packaging.

## 2. Out-of-process MCS standby via `popcan_mcs.json` (2026-12-14)

Rather than merging a multi-tenant rewrite across `microG`'s ContentProviders and SQLite databases (which have wide surface area and high upstream rebase cost), each clone profile runs standard `com.google.android.gms` when active (getting its own `GSF Android ID` and `popcan-net` proxy route natively) and exports `(androidId, securityToken, lastPersistentId)` atomically to `files/popcan_mcs.json` so `popcan-data` can hold dormant MCS sockets at minimal RAM while clones are stopped.

## 3. Repository layout mirroring `popcan-app/browser` (2026-12-14)

Uses `Apache-2.0` licensing matching upstream `microG`, `cmd/servicesctl` + `internal/recipe` (`SEC-2` bounded validators and fuzz targets), and pinned GitHub Actions workflows with build provenance and keyless `cosign` signing.

## 4. A signing key of its own (2026-12-17)

The packages are signed with a key that exists only for this repository (certificate SHA-256 `f0e672af4dda73004c2493a2e5b45642935fad005731cf491049abf542e62910`), not with the key of `popcan-app/browser`, and `popcan-app/store` has a third one. Android lets packages with the same certificate update under one identity and share signature permissions, and every repository that holds a key can sign for all its packages. With one key each, a leak in one build reaches only what that repository releases. The cost is three backups and one pinned digest per repository in `device`. `scripts/package.sh` refuses an APK whose signer is not this certificate, so a swapped secret cannot release an update no phone would accept.
