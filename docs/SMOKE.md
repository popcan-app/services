# Smoke test on Android

`scripts/smoke.sh` puts a build into the real device image and watches what it logs and sends. Run it after a change to a patch and before the push that releases it. CI does not run it: it needs a kernel with binder, and it checks in at Google for real. Do not run it in a loop, and never sign in with it.

```sh
mise exec -- scripts/fetch.sh v0.3.18.252432
mise exec -- scripts/build.sh arm64 2
limactl start popcan
IT_HOST=lima:popcan mise exec -- scripts/smoke.sh gmscore
```

The build needs Java 17 or 21, about 10 GB of disk and the Android SDK in `ANDROID_HOME` with platform 35 and build tools 35.0.0. Build for the architecture of the host in `IT_HOST`, with the revision from `revisions.toml`. The test takes about fifteen minutes, prints one line per check, and exits with 1 when one fails.

| | |
| --- | --- |
| `scripts/smoke.sh <checkout> prepare`, `run`, `clean` | build the images; run the checks on fresh phones; delete everything it made on the host |
| `KEEP=1` | leave the phone running afterwards |
| `IMAGE` | the device image, `ghcr.io/popcan-app/device:16` by default |
| `DEVICE_DIR` | the checkout of `popcan-app/device`, for its `scripts/boot.sh` |

The host in `IT_HOST` (`lima:<vm>` or `local`) needs Linux with `binder_linux`, Docker with buildx, `nft`, `ss`, `nsenter`, `python3` and passwordless `sudo`. Nothing goes through adb.

## What it checks

- The first release, signed again with the throwaway key, is upgraded to this build by Android, and the way back is refused.
- Both packages are privileged, and `permissions/privapp-permissions-popcan-services.xml` covers all they ask for.
- `real` checks in and connects on the first boot, after a change of the mode, and after a restart.
- `off` closes the connection, sends no packet after a restart, and never checks in on a phone without data, even when the receivers and services are forced. Packets are counted by `nft` per app, not taken from the app's word.
- `off` also stops a connection that is being made (`nft` holds the packets back) and registrations that wait for their turn.
- An app is refused in `off` and gets a token made on the phone in `synthetic`, also when new apps have to be confirmed, and can delete it.
- `synthetic` keeps the connection.
- The number of the device and its security token are nowhere in the log, in decimal or hexadecimal.

On 2026-12-17 all checks passed on arm64 for `0.3.18.252432-r2`. The first release fails the checks of the log and of `off`. The first state of these patches failed three of the checks above: the connection that was being made, the waiting registrations, and the confirmed app in `synthetic`.

## What it cannot show

Anything with an account, a push message that arrives, a registration that Google accepts, and `x86_64`.
