#!/usr/bin/env bash
set -euo pipefail

version=${1:?version}
arch=${2:?arch}
dest=${3:?dest}
root=${GMSCORE_ROOT:-$PWD/gmscore}

case $arch in
  x86_64) abi=x86_64 ;;
  arm64) abi=arm64-v8a ;;
  *) echo "unknown arch $arch" >&2; exit 2 ;;
esac

gms_apk=$(find "$root/play-services-core/build/outputs/apk" -name '*.apk' -path '*vtm*default*release*' -o -name '*.apk' -path '*vtmDefault*release*' | sort | head -1)
vending_apk=$(find "$root/vending-app/build/outputs/apk" -name '*.apk' -path '*default*release*' | sort | head -1)
[[ -n $gms_apk ]] || { echo "GmsCore APK not found under $root/play-services-core/build/outputs/apk" >&2; exit 1; }
[[ -n $vending_apk ]] || { echo "vending APK not found under $root/vending-app/build/outputs/apk" >&2; exit 1; }

rm -rf "$dest" && mkdir -p "$dest"
cp "$gms_apk" "$dest/gms-$version-$arch.apk"
cp "$vending_apk" "$dest/vending-$version-$arch.apk"

sdk_root=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}
cert_sha256=f0e672af4dda73004c2493a2e5b45642935fad005731cf491049abf542e62910
apksigner=$(find "${sdk_root:-/usr/lib/android-sdk}" -name apksigner -type f 2>/dev/null | head -1 || command -v apksigner || true)
zipalign=$(find "${sdk_root:-/usr/lib/android-sdk}" -name zipalign -type f 2>/dev/null | head -1 || command -v zipalign || true)
aapt2=$(find "${sdk_root:-/usr/lib/android-sdk}" -name aapt2 -type f 2>/dev/null | head -1 || command -v aapt2 || true)

if [[ -n ${POPCAN_SIGNING_KEY_PK8_B64:-} && -n ${POPCAN_SIGNING_CERT_PEM_B64:-} ]]; then
  [[ -n $apksigner && -n $zipalign ]] || { echo "apksigner/zipalign missing for release signing" >&2; exit 1; }
  sigdir=$(mktemp -d)
  trap 'rm -rf "$sigdir"' EXIT
  printf '%s' "$POPCAN_SIGNING_KEY_PK8_B64" | base64 -d >"$sigdir/key.pk8"
  printf '%s' "$POPCAN_SIGNING_CERT_PEM_B64" | base64 -d >"$sigdir/cert.pem"
  for f in "$dest/gms-$version-$arch.apk" "$dest/vending-$version-$arch.apk"; do
    "$zipalign" -p -f 4 "$f" "$f.aligned"
    mv "$f.aligned" "$f"
    "$apksigner" sign --v2-signing-enabled true --v3-signing-enabled true --key "$sigdir/key.pk8" --cert "$sigdir/cert.pem" "$f"
  done
else
  echo "POPCAN_SIGNING_KEY_PK8_B64 and POPCAN_SIGNING_CERT_PEM_B64 must be set: unsigned packages are never released" >&2
  exit 1
fi

for f in "$dest/gms-$version-$arch.apk" "$dest/vending-$version-$arch.apk"; do
  "$apksigner" verify --print-certs "$f" | grep -x "Signer #1 certificate SHA-256 digest: $cert_sha256" >/dev/null || { echo "$f is not signed by the Popcan Services certificate" >&2; exit 1; }
  python3 - "$f" "$abi" <<'PY'
import sys, zipfile
apk, abi = sys.argv[1], sys.argv[2]
libs = [i for i in zipfile.ZipFile(apk).infolist() if i.filename.startswith("lib/") and i.filename.endswith(".so")]
for i in libs:
    assert i.filename.split("/")[1] == abi, f"{apk}: unexpected abi in {i.filename}"
    assert i.compress_type == zipfile.ZIP_STORED, f"{apk}: {i.filename} must be uncompressed"
PY
done

python3 - "$dest" "$version" "$arch" "${aapt2:-}" <<'PY'
import hashlib, json, os, re, subprocess, sys

dest, version, arch, aapt2 = sys.argv[1:5]
specs = [
    ("com.google.android.gms", f"gms-{version}-{arch}.apk"),
    ("com.android.vending", f"vending-{version}-{arch}.apk"),
]
packages = []
for pkg, fname in specs:
    path = os.path.join(dest, fname)
    with open(path, "rb") as f:
        digest = hashlib.sha256(f.read()).hexdigest()
    size = os.path.getsize(path)
    vc = 0
    vn = version
    if aapt2:
        out = subprocess.check_output([aapt2, "dump", "badging", path], text=True)
        if m := re.search(r"versionCode='([0-9]+)'", out):
            vc = int(m.group(1))
        if m := re.search(r"versionName='([^']*)'", out):
            if m.group(1):
                vn = m.group(1)
    packages.append({
        "package": pkg,
        "file": fname,
        "versionCode": vc,
        "versionName": vn,
        "size": size,
        "sha256": digest,
    })

if packages[0]["versionName"] != version or not all(p["versionCode"] for p in packages):
    sys.exit(f"package: built {packages[0]['versionName']} ({packages[0]['versionCode']}), expected {version}")

with open(os.path.join(dest, f"metadata-{arch}.json"), "w", encoding="utf-8") as f:
    json.dump({"version": version, "arch": arch, "packages": packages}, f, indent=2)
    f.write("\n")
PY

(
  cd "$dest"
  sha256sum "gms-$version-$arch.apk" "vending-$version-$arch.apk" "metadata-$arch.json" >"SHA256SUMS-$arch.txt"
)
ls -l "$dest"
