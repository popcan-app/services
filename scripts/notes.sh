#!/usr/bin/env bash
set -euo pipefail

version=${1:?version}

cat <<NOTES
Popcan Services (\`$version\`).

Built from upstream [\`microg/GmsCore\` \`v$version\`](https://github.com/microg/GmsCore/releases/tag/v$version) for 64-bit \`x86_64\` and \`arm64\` with Popcan's headless patch set:
- Headless service defaults (Checkin, GCM, SafetyNet, DroidGuard enabled; payload logging and cell learning off)
- Push routing policy via \`Settings.Global["popcan_gcm_mode"]\` (\`real\`, \`synthetic\`, \`off\`) and jittered \`c2dm/register3\` pacing
- Atomic \`files/popcan_mcs.json\` credential handoff for dormant clone push standby
- Launcher alias disabled, Nearby/Exposure bloat excluded, per-ABI uncompressed native libraries

| Asset | Package |
| --- | --- |
| \`gms-$version-<arch>.apk\` | \`com.google.android.gms\` |
| \`vending-$version-<arch>.apk\` | \`com.android.vending\` |
| \`metadata-<arch>.json\` | Package metadata |
| \`SHA256SUMS-<arch>.txt\` | Checksums |
NOTES
