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

`servicesctl check-apk` reads the finished packages and fails the build when a call is left, for example after a change of the Android Gradle plugin or a new way to log. It finds hundreds of such calls in the release `0.3.18.252432`. It looks at every file that is a dex file, whatever its name. Out of its sight are reflection, native code, WebView, and what DroidGuard downloads.

The alternative for a debug build, honouring `gcm_full_log`, was rejected: a setting that writes tokens to a log which the panel and agents can read will be left on one day.

## 6. `off` stops the check-in and the push connection (2026-12-17)

Extends 1. `off` stopped only the registration of apps, while microG checked in at boot and kept a connection to port 5228. Now the check-in, the connection, the reconnect alarm and the deletion of a registration look at the mode, also when they are forced. Signing in to a Google account needs a check-in, so it does not work in `off`; `synthetic` stays the mode for a phone with an account and without push.

A content-triggered job watches the setting. An observer in the process would miss a change while Android has frozen or stopped it, and then `real` would do nothing until the next restart.

`synthetic` still checks in and keeps the connection, as before. The mode is read again at the last moment, right before a registration is sent and after the TLS handshake of the push connection: registrations wait in a queue, and a connection can take a minute, so a check at the start let both through after a change to `off`.

Tokens made on the phone (`popcan:`) are now deleted on the phone in every mode, Google never knew them.

## 7. A revision for a second release of one upstream version (2026-12-17)

The release `0.3.18.252432` has the version code `252432037`, and upstream's scheme gives `252432038` to its next minor version, so there was no room for a fix. The codes are now

- `com.google.android.gms`: `<gms version> * 1000 + <minor> * 30 + <point> * 10 + <revision>`, for example `252432542`
- `com.android.vending`: `80000000 + <vending version> * 100 + <minor> * 30 + <point> * 10 + <revision>`, for example `84023142`

with a revision from 1 to 9. The point is the last number of an upstream point release such as `0.3.16.1` and 0 otherwise; upstream's own code takes it for the minor version and would go down. The build stops at a point above 2, upstream has had one point release so far. They are above both published codes and rise with the revision and with every upstream version, because neither the gms version nor the minor version ever goes down. The part below 1000 carries no meaning for apps: microG itself cuts it off where it states its version. A package of upstream's own for the same version has a lower code, which is of no use to anybody: its certificate is another one.

The revision stands in `revisions.toml` and not in the number of releases or commits, so that the same commit always builds the same version and a release is a decision. The workflow compares the patches with the tag of the existing release and refuses a change without a new revision; before, it skipped the build in silence. A draft that a failed run left is deleted when another commit builds the same version, or the release would mix packages from two states of the patches.

## 8. The smoke test is run by hand (2026-12-17)

`scripts/smoke.sh` needs a kernel with binder and checks in at Google for real, so CI does not run it. A small app in `smoke/probe` asks for push the way Firebase does, with a made-up sender; it exists only in the test. It signs with a throwaway key, and signs the first release again with the same key to try the upgrade.

## 9. Upstream code is built without secrets, signing is a job of its own (2026-12-24)

The build runs the Gradle scripts of microG and of all its dependencies. That job has a read-only token, no secrets and no cache, and hands over the unsigned packages with their checksums. The `release` job runs none of that code: it checks the checksums, looks for log calls with `servicesctl check-apk`, signs, attests and publishes. The signing key is only in the environment of the signing step, and `scripts/package.sh` takes it out of the environment before it starts any other program.

Both jobs that name the key use the environment `release`, so the key can move from the repository's secrets to that environment without a change here.

The Gradle cache is gone from the release build, because every job on `main` could write it. A release is rare, and downloading the dependencies again costs a few minutes.

All architectures are published by one job, so a release is either complete or a draft. This supersedes the last sentence of 7: a draft of the same version is always deleted, whichever commit started it. A run on another branch than `main` builds nothing.

A push starts the workflow only when it changes what is in the packages: `patches/`, `scripts/build.sh` or `revisions.toml`. A change to the workflow or another script used to start it too, and so released whatever upstream had tagged since. A new upstream version comes with the weekly run or a manual one.
