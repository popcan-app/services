# popcan-app/services

Patch-based Android services builds (`GmsCore` and companion store frontend) for `popcan-app/device`.

Instead of maintaining a long-lived full fork tree, `services` pins clean upstream `microg/GmsCore` release tags and applies four small, auditable patches:

- **Headless defaults (`01-headless-defaults.patch`):** enables Checkin, GCM/FCM registration, SafetyNet, DroidGuard, and disables payload logging and background cell learning out of the box.
- **Popcan push policy and jitter (`02-popcan-push-policy-and-jitter.patch`):** honors `Settings.Global["popcan_gcm_mode"]` (`real`, `synthetic`, `off`), computes deterministic local FCM tokens in `synthetic` mode without network calls, and paces outbound `c2dm/register3` requests in `real` mode.
- **MCS standby handoff (`03-mcs-standby-handoff.patch`):** writes `files/popcan_mcs.json` whenever Checkin credentials or persistent message IDs update so `popcan-data` can keep dormant clone push sockets open after `profiles.stop` without keeping a Java GMS process alive.
- **Build diet and ABI packaging (`04-build-diet-and-abi.patch`):** drops unneeded Exposure Notifications / Nearby bloat by default, disables the launcher settings icon, supports per-arch ABI splits (`-PpopcanAbi=`), and stores native libraries uncompressed (`useLegacyPackaging false`).

## Commands

```sh
mise exec -- make check
mise exec -- go run ./cmd/servicesctl verify-upstream .
```

Releases are built and signed only in GitHub Actions (`.github/workflows/build.yml`).
