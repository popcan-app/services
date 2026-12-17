#!/usr/bin/env bash
set -euo pipefail

version=${1:?version}
upstream=${version%-r*}

cat <<NOTES
Popcan Services (\`$version\`).

Built from upstream [\`microg/GmsCore\` \`v$upstream\`](https://github.com/microg/GmsCore/releases/tag/v$upstream) for 64-bit \`x86_64\` and \`arm64\` with Popcan's headless patch set:
- Headless service defaults (Checkin, GCM, SafetyNet, DroidGuard enabled; cell learning off)
- No log line carries a token, an account, an id or message content
- Push routing policy via \`Settings.Global["popcan_gcm_mode"]\` (\`real\`, \`synthetic\`, \`off\`; \`off\` also stops the check-in and the push connection) and jittered \`c2dm/register3\` pacing
- Atomic \`files/popcan_mcs.json\` credential handoff for dormant clone push standby
- Launcher alias disabled, Nearby/Exposure bloat excluded, per-ABI uncompressed native libraries

| Asset | Package |
| --- | --- |
| \`gms-$version-<arch>.apk\` | \`com.google.android.gms\` |
| \`vending-$version-<arch>.apk\` | \`com.android.vending\` |
| \`metadata-<arch>.json\` | Package metadata |
| \`SHA256SUMS-<arch>.txt\` | Checksums |
NOTES
