# Decisions

## 1. Thin patch set over full microG fork (2026-12-14)

Keeping four minimal unified-diff patches against upstream `microg/GmsCore` release tags rather than a permanent fork branch eliminates merge churn across upstream releases while giving full control over headless defaults, per-profile push policy (`popcan_gcm_mode`), MCS credential handoff (`popcan_mcs.json`), and per-ABI uncompressed packaging.

## 2. Out-of-process MCS standby via `popcan_mcs.json` (2026-12-14)

Rather than merging a multi-tenant rewrite across `microG`'s ContentProviders and SQLite databases (which have wide surface area and high upstream rebase cost), each clone profile runs standard `com.google.android.gms` when active (getting its own `GSF Android ID` and `popcan-net` proxy route natively) and exports `(androidId, securityToken, lastPersistentId)` atomically to `files/popcan_mcs.json` so `popcan-data` can hold dormant MCS sockets at minimal RAM while clones are stopped.

## 3. Repository layout mirroring `popcan-app/browser` (2026-12-14)

Uses `Apache-2.0` licensing matching upstream `microG`, `cmd/servicesctl` + `internal/recipe` (`SEC-2` bounded validators and fuzz targets), and pinned GitHub Actions workflows with build provenance and keyless `cosign` signing.

## 4. A signing key of its own (2026-12-17)

The packages are signed with a key that exists only for this repository (certificate SHA-256 `f0e672af4dda73004c2493a2e5b45642935fad005731cf491049abf542e62910`), not with the key of `popcan-app/browser`, and `popcan-app/store` has a third one. Android lets packages with the same certificate update under one identity and share signature permissions, and every repository that holds a key can sign for all its packages. With one key each, a leak in one build reaches only what that repository releases. The cost is three backups and one pinned digest per repository in `device`. `scripts/package.sh` refuses an APK whose signer is not this certificate, so a swapped secret cannot release an update no phone would accept.

## 5. Log calls lose their text at build time (2026-12-17)

microG wrote the number of the device and its security token to logcat: `McsOutputStream` and `McsInputStream` log every message in full, `CheckinClient` the whole check-in with account names and tokens, `SendReceiver` and `ProvisionService` all extras of an intent. There are about 3200 log calls in the modules we build, 2300 of them `Log.d`. Patching the bad ones by hand would miss some, conflict with every upstream release, and not cover the next one that is added.

`06-quiet-log.patch` rewrites the bytecode of both applications and their libraries instead. A warning or an error keeps the class, the method, the line, the type of the exception and its stack, without messages, because exceptions of microG carry answers of the server. Everything below a warning goes. Constant messages go too: telling them apart is not worth the code when the line number says the same.

`servicesctl check-apk` reads the finished packages and fails the build when a call is left, for example after a change of the Android Gradle plugin or a new way to log. It finds hundreds of such calls in the release `0.3.18.252432`. Out of its sight are reflection, native code, WebView, and what DroidGuard downloads.

The alternative for a debug build, honouring `gcm_full_log`, was rejected: a setting that writes tokens to a log which the panel and agents can read will be left on one day.

## 6. `off` stops the check-in and the push connection (2026-12-17)

Extends 1. `off` stopped only the registration of apps, while microG checked in at boot and kept a connection to port 5228. Now the check-in, the connection, the reconnect alarm and the deletion of a registration look at the mode, also when they are forced. Signing in to a Google account needs a check-in, so it does not work in `off`; `synthetic` stays the mode for a phone with an account and without push.

A content-triggered job watches the setting. An observer in the process would miss a change while Android has frozen or stopped it, and then `real` would do nothing until the next restart.

`synthetic` still checks in and keeps the connection, as before. Tokens made on the phone (`popcan:`) are now deleted on the phone in every mode, Google never knew them.

## 7. A revision for a second release of one upstream version (2026-12-17)

The release `0.3.18.252432` has the version code `252432037`, and upstream's scheme gives `252432038` to its next minor version, so there was no room for a fix. The codes are now

- `com.google.android.gms`: `<gms version> * 1000 + <minor> * 20 + <revision>`, for example `252432362`
- `com.android.vending`: `80000000 + <vending version> * 100 + <minor> * 20 + <revision>`, for example `84022962`

with a revision from 1 to 19. They are above both published codes and rise with the revision and with every upstream version, because neither the gms version nor the minor version ever goes down. The part below 1000 carries no meaning for apps: microG itself cuts it off where it states its version. A package of upstream's own for the same version has a lower code, which is of no use to anybody: its certificate is another one.

The revision stands in `revisions.toml` and not in the number of releases or commits, so that the same commit always builds the same version and a release is a decision. The workflow compares the patches with the tag of the existing release and refuses a change without a new revision; before, it skipped the build in silence.

## 8. The smoke test is run by hand (2026-12-17)

`scripts/smoke.sh` needs a kernel with binder and checks in at Google for real, so CI does not run it. It signs with a throwaway key, and signs the first release again with the same key to try the upgrade.
