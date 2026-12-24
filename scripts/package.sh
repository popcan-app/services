#!/usr/bin/env bash
# Signs the APKs that collect.sh handed over and refuses any signer but the pinned certificate.
#   scripts/package.sh <version> <arch> <directory of unsigned APKs> <output directory>
set -euo pipefail
export LC_ALL=C

version=${1:?version}
arch=${2:?arch}
unsigned=${3:?directory of unsigned APKs}
dest=${4:?output directory}
cert_sha256=f0e672af4dda73004c2493a2e5b45642935fad005731cf491049abf542e62910
key=${POPCAN_SIGNING_KEY_PK8_B64:-}
cert=${POPCAN_SIGNING_CERT_PEM_B64:-}
unset POPCAN_SIGNING_KEY_PK8_B64 POPCAN_SIGNING_CERT_PEM_B64

case $arch in
  x86_64) abi=x86_64 ;;
  arm64) abi=arm64-v8a ;;
  *) echo "package: unknown arch $arch" >&2; exit 2 ;;
esac
if [[ -z $key || -z $cert ]]; then
  echo "package: POPCAN_SIGNING_KEY_PK8_B64 and POPCAN_SIGNING_CERT_PEM_B64 must be set: unsigned packages are never released" >&2
  exit 1
fi

gms=gms-$version-$arch.apk
vending=vending-$version-$arch.apk
[[ $(awk '{ print $2 }' "$unsigned/UNSIGNED-$arch.txt") == "$gms"$'\n'"$vending" ]] || { echo "package: UNSIGNED-$arch.txt does not list exactly $gms and $vending" >&2; exit 1; }
(cd "$unsigned" && sha256sum --check --strict "UNSIGNED-$arch.txt")

tools=$(find "${ANDROID_HOME:?}/build-tools" -name apksigner -type f | sort -V | tail -1)
[[ -n $tools ]] || { echo "package: no build-tools under $ANDROID_HOME" >&2; exit 1; }
tools=$(dirname "$tools")

umask 077
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
for f in "$gms" "$vending"; do
  python3 -I - "$unsigned/$f" "$abi" <<'PY'
import sys, zipfile
apk, abi = sys.argv[1], sys.argv[2]
libs = [i for i in zipfile.ZipFile(apk).infolist() if i.filename.startswith("lib/") and i.filename.endswith(".so")]
for i in libs:
    if i.filename.split("/")[1] != abi:
        sys.exit(f"{apk}: unexpected abi in {i.filename}")
    if i.compress_type != zipfile.ZIP_STORED:
        sys.exit(f"{apk}: {i.filename} must be uncompressed")
PY
  "$tools/zipalign" -p -f 4 "$unsigned/$f" "$work/$f"
done

mkdir "$work/key"
printf '%s' "$key" | base64 -d >"$work/key/key.pk8"
printf '%s' "$cert" | base64 -d >"$work/key/cert.pem"
for f in "$gms" "$vending"; do
  "$tools/apksigner" sign --v2-signing-enabled true --v3-signing-enabled true --v4-signing-enabled false \
    --key "$work/key/key.pk8" --cert "$work/key/cert.pem" "$work/$f"
done
rm -r "$work/key"

umask 022
mkdir -p "$dest"
for f in "$gms" "$vending"; do
  signers=$("$tools/apksigner" verify --print-certs "$work/$f")
  found=$(sed -n 's/^.*certificate SHA-256 digest: //p' <<<"$signers" | sort -u)
  [[ $found == "$cert_sha256" ]] || { echo "package: the signer of $f is ${found:-unknown}, not the Popcan Services certificate" >&2; exit 1; }
  install -m 0644 "$work/$f" "$dest/$f"
done

python3 -I - "$dest" "$version" "$arch" "$tools/aapt2" <<'PY'
import hashlib, json, os, re, subprocess, sys

dest, version, arch, aapt2 = sys.argv[1:5]
packages = []
for pkg, fname in (("com.google.android.gms", f"gms-{version}-{arch}.apk"), ("com.android.vending", f"vending-{version}-{arch}.apk")):
    path = os.path.join(dest, fname)
    with open(path, "rb") as f:
        digest = hashlib.sha256(f.read()).hexdigest()
    out = subprocess.check_output([aapt2, "dump", "badging", path], text=True)
    m = re.match(r"package: name='([^']*)' versionCode='([0-9]+)' versionName='([^']*)'", out)
    if not m or m.group(1) != pkg:
        sys.exit(f"package: {fname} is not {pkg}")
    packages.append({
        "package": pkg,
        "file": fname,
        "versionCode": int(m.group(2)),
        "versionName": m.group(3) or version,
        "size": os.path.getsize(path),
        "sha256": digest,
    })

if packages[0]["versionName"] != version or not all(p["versionCode"] for p in packages):
    sys.exit(f"package: built {packages[0]['versionName']} ({packages[0]['versionCode']}), expected {version}")

with open(os.path.join(dest, f"metadata-{arch}.json"), "w", encoding="utf-8") as f:
    json.dump({"version": version, "arch": arch, "packages": packages}, f, indent=2)
    f.write("\n")
PY

cd "$dest"
sha256sum "$gms" "$vending" "metadata-$arch.json" >"SHA256SUMS-$arch.txt"
