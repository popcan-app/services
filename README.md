# popcan-app/services

Patch-based Android services builds (`GmsCore` and companion store frontend) for `popcan-app/device`.

Instead of maintaining a long-lived full fork tree, `services` pins clean upstream `microg/GmsCore` release tags and applies seven small, auditable patches:

- **Headless defaults (`01-headless-defaults.patch`):** enables Checkin, GCM/FCM registration, SafetyNet, DroidGuard, and disables payload logging and background cell learning out of the box.
- **Popcan push policy and jitter (`02-popcan-push-policy-and-jitter.patch`):** honors `Settings.Global["popcan_gcm_mode"]` (`real`, `synthetic`, `off`), computes deterministic local FCM tokens in `synthetic` mode without network calls, and paces outbound `c2dm/register3` requests in `real` mode.
- **MCS standby handoff (`03-mcs-standby-handoff.patch`):** writes `files/popcan_mcs.json` whenever Checkin credentials or persistent message IDs update so `popcan-data` can keep dormant clone push sockets open after `profiles.stop` without keeping a Java GMS process alive.
- **Build diet and ABI packaging (`04-build-diet-and-abi.patch`):** drops unneeded Exposure Notifications / Nearby bloat by default, disables the launcher settings icon, supports per-arch ABI splits (`-PpopcanAbi=`), and stores native libraries uncompressed (`useLegacyPackaging false`).
- **Mode `off` (`05-gcm-mode-off.patch`):** `off` also stops the check-in and the push connection, and a change of the mode takes effect without a restart.
- **Quiet log (`06-quiet-log.patch`):** takes the text out of every log call while the packages are built, in microG and in its libraries.
- **Revisions (`07-revision.patch`):** version names and codes that let a fixed patch be released for the same upstream version.

## Installing in a system image

| Package | File in a release | Path in the image |
| --- | --- | --- |
| `com.google.android.gms` | `gms-<version>-<arch>.apk` | `/system/priv-app/GmsCore/GmsCore.apk` |
| `com.android.vending` | `vending-<version>-<arch>.apk` | `/system/priv-app/FakeStore/FakeStore.apk` |
| privileged permissions | [permissions/privapp-permissions-popcan-services.xml](permissions/privapp-permissions-popcan-services.xml) in this repository | `/system/etc/permissions/` |

Both packages are signed with the certificate `f0e672af4dda73004c2493a2e5b45642935fad005731cf491049abf542e62910` (SHA-256). Check it, the checksums and the build attestation before you put them into an image. Apps expect Google's certificate on both, so the image has to support a signature override.

Both must be in `priv-app`, and an image that sets `ro.control_privapp_permissions=enforce` does not boot when a privileged permission of such a package is missing from the allowlist. These are all they ask for:

| Package | Privileged permissions (`android.permission.*`) |
| --- | --- |
| `com.google.android.gms` | `CHANGE_DEVICE_IDLE_TEMP_WHITELIST`, `DUMP`, `INSTALL_LOCATION_PROVIDER`, `INTERACT_ACROSS_USERS`, `LOCATION_HARDWARE`, `MANAGE_USB`, `MODIFY_PHONE_STATE`, `NETWORK_SCAN`, `PROVIDE_DEFAULT_ENABLED_CREDENTIAL_SERVICE`, `PROVIDE_REMOTE_CREDENTIALS`, `START_ACTIVITIES_FROM_BACKGROUND`, `UPDATE_APP_OPS_STATS`, `UPDATE_DEVICE_STATS`, `WATCH_APPOPS` |
| `com.android.vending` | `DELETE_PACKAGES`, `INSTALL_PACKAGES`, `INTERACT_ACROSS_USERS` |

## What each mode sends to Google

`Settings.Global["popcan_gcm_mode"]` holds the mode for every profile of the phone; without it the mode is `real`.

| | `real` | `synthetic` | `off` |
| --- | --- | --- | --- |
| Check-in at boot, when 12 hours have passed since the last one | yes | yes | no |
| Push connection to `mtalk.google.com`, port 5228 or 443, always open | yes | yes | no |
| Registration of an app for push | yes | no, the app gets a token made on the phone that never receives anything | no, the app is told that push is not available |
| Deletion of a registration that Google gave | yes | yes | no, the app is told to try again later |

- The **check-in** (`android.clients.google.com/checkin`) sends the device profile (model, build fingerprint, serial number, screen, ABI, features, language, time zone) with a random IMEI and MAC address and a fixed network operator. When Google accounts are on the phone, it also sends their names and a token for each. Google answers with the number of the device and its security token.
- The **push connection** logs in with that number and token, and then carries messages and heartbeats.
- A **registration** (`android.clients.google.com/c2dm/register3`) sends the same number and token, and the package, certificate, version and sender id of the app.

Set the mode before the packages are enabled for the first time: without it they check in. Change it at any time: `off` closes an open connection, and `real` or `synthetic` connects again and checks in when that is due, both within seconds. A connection that is being made and registrations that wait for their turn are dropped too; a request that Google already has is not taken back. A phone that starts in `off` and stays there sends nothing on its own. Signing in to a Google account needs a check-in, so choose `real` or `synthetic` before adding one.

The mode is about push and the check-in, nothing else. What an app or the owner asks for still goes to Google in every mode: signing in and account tokens, SafetyNet and Play Integrity, licence and purchase requests of the store package. Disable both packages to stop that too.

Log lines of both packages name the class, the method, the line and the type of an error, never a message: no token, account, device number or push content. The setting `gcm_full_log` of microG has no effect. Code that microG downloads (DroidGuard), native libraries and WebView write their own lines. When an error crashes one of the packages, Android itself logs it with its message.

## Commands

```sh
mise exec -- make check
mise exec -- go run ./cmd/servicesctl verify-upstream .
```

`scripts/smoke.sh` tries a build on the real device image: [docs/SMOKE.md](docs/SMOKE.md).

## Releases

Releases are built and signed only in GitHub Actions (`.github/workflows/build.yml`). The version is the upstream version, and `-r2`, `-r3` and so on when the patches were fixed afterwards: `0.3.18.252432`, then `0.3.18.252432-r2`. Both version codes rise with each of them and with each upstream version, so Android accepts them as upgrades.

To release a fix, raise the revision of the upstream version in [revisions.toml](revisions.toml) in the same push as the patches:

```toml
[revisions]
"0.3.18.252432" = 2
```

The number goes from 2 to 9. An upstream version that is not listed has revision 1, and old lines may stay. These start the workflow:

- a push to `main` that changes `revisions.toml`, `patches/**`, `scripts/**` or `.github/workflows/build.yml`
- every Monday at 06:00 UTC, which picks up a new upstream version
- a run by hand, with an upstream tag

It builds the newest upstream version at its revision, unless that release exists. A point release such as `0.3.18.1` counts as newer than `0.3.18`. A draft that a failed run of another commit left behind is deleted and built again. It stops with an error when the patches or `scripts/build.sh` differ from what the existing release was built from and the revision is the same.
