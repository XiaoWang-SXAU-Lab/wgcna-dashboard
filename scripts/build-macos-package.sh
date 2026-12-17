#!/bin/bash
# Assemble a self-contained rsWGCNA.app and DMG on macOS.
#
# The app directory must contain the three sidecars produced by build-macos.sh:
#   rsWGCNA rs-wgcna-worker regutrace
#
# Required environment:
#   WGCNA_PACK_SOURCE   directory containing the license-clean plant-pfam-jaspar-v1 pack
#   WGCNA_TOOL_SOURCE   directory produced by prepare-macos-regutrace-tools.sh
# Optional:
#   WGCNA_R_FRAMEWORK   path to R.framework to embed
#   WGCNA_PACK_NAMES    space-separated pack directory names
#   WGCNA_APP_VERSION   defaults to 0.6.0
#   WGCNA_OUTPUT_DIR    defaults to the app directory's parent
set -euo pipefail
[[ "$(uname -s)" == Darwin ]] || { echo 'Run this script on macOS.' >&2; exit 1; }

app_dir="${1:-}"
[[ -n "$app_dir" && -d "$app_dir" ]] || {
  echo "usage: $0 <directory with rsWGCNA, rs-wgcna-worker, regutrace>" >&2
  exit 2
}
app_dir="$(cd "$app_dir" && pwd -P)"
for binary in rsWGCNA rs-wgcna-worker regutrace; do
  [[ -x "$app_dir/$binary" ]] || { echo "missing executable: $app_dir/$binary" >&2; exit 1; }
done
: "${WGCNA_PACK_SOURCE:?set WGCNA_PACK_SOURCE to the reference-pack source directory}"
: "${WGCNA_TOOL_SOURCE:?set WGCNA_TOOL_SOURCE to the prepared macOS tools directory}"
pack_source="$(cd "$WGCNA_PACK_SOURCE" && pwd -P)"
tool_source="$(cd "$WGCNA_TOOL_SOURCE" && pwd -P)"
version="${WGCNA_APP_VERSION:-0.6.0}"
output_dir="${WGCNA_OUTPUT_DIR:-$(dirname "$app_dir")}"
mkdir -p "$output_dir"
output_dir="$(cd "$output_dir" && pwd -P)"

dashboard="$(cd "$(dirname "$0")/.." && pwd -P)"
stamp="$(date +%Y%m%d-%H%M%S)"
# Stable, user-facing names (no date/version suffix): the app that lands in
# /Applications is always "rsWGCNA.app" and the disk image is "rsWGCNA.dmg".
# Work happens in a hidden staging directory; only on success do we replace
# the previous stable names.
build_root="$output_dir/.rsWGCNA-package-$stamp"
bundle="$build_root/rsWGCNA.app"
resources="$bundle/Contents/Resources"
macos="$bundle/Contents/MacOS"
mkdir -p "$macos" "$resources"
cleanup_package_stage() {
  if [[ -d "$build_root" ]]; then rm -rf "$build_root"; fi
}
trap cleanup_package_stage EXIT

cp "$app_dir/rsWGCNA" "$app_dir/rs-wgcna-worker" "$app_dir/regutrace" "$macos/"
chmod 755 "$macos/rsWGCNA" "$macos/rs-wgcna-worker" "$macos/regutrace"
cp "$dashboard/packaging/Info.plist" "$bundle/Contents/Info.plist"
cp "$dashboard/packaging/icon.icns" "$resources/icon.icns"
plutil -replace CFBundleVersion -string "$version" "$bundle/Contents/Info.plist"
plutil -replace CFBundleShortVersionString -string "$version" "$bundle/Contents/Info.plist"

read -r -a pack_names <<< "${WGCNA_PACK_NAMES:-plant-pfam-jaspar-v1}"
python3 "$dashboard/scripts/bundle-regutrace-assets-macos.py" \
  --output "$resources" \
  --pack-source "$pack_source" \
  --tool-source "$tool_source" \
  --pack-names "${pack_names[@]}"

if [[ -n "${WGCNA_R_FRAMEWORK:-}" ]]; then
  [[ -d "$WGCNA_R_FRAMEWORK" ]] || { echo "R.framework not found: $WGCNA_R_FRAMEWORK" >&2; exit 1; }
  mkdir -p "$bundle/Contents/Frameworks"
  framework="$bundle/Contents/Frameworks/R.framework"
  # Relocate R_HOME into the bundle and drop framework-root symlinks, which
  # codesign cannot seal. Versions/Current/Resources/bin/Rscript is kept.
  python3 "$dashboard/scripts/relocate-r-framework-macos.py" "$WGCNA_R_FRAMEWORK" "$framework"
  codesign --force --deep -s - "$framework"
fi

# Sign sidecars and bundled tools before sealing the bundle. Ad-hoc signing is
# sufficient for local distribution; replace '-' with a Developer ID for a
# notarized public release.
for executable in \
  "$macos/rs-wgcna-worker" \
  "$macos/regutrace" \
  "$resources/tools/hmmsearch" \
  "$resources/tools/blastp"; do
  codesign --force -s - "$executable"
done
codesign --force --deep -s - "$bundle"

# codesign rewrites the signed Mach-O tool executables, so the SHA-256 values
# recorded by the bundler no longer match the files on disk. The Go server
# verifies these exact bytes (VerifyBundledTools) and refuses reference-pack
# jobs on mismatch, so refresh the manifest hashes from the signed files.
python3 - "$resources/tools" <<'PY'
import hashlib
import json
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
manifest_path = root / "manifest.json"
manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
for name, entry in manifest.get("tools", {}).items():
    path = root / entry["file"]
    if not path.is_file():
        raise SystemExit(f"signed tool missing: {path}")
    entry["sha256"] = hashlib.sha256(path.read_bytes()).hexdigest()
for rel, want in manifest.get("files", {}).items():
    path = root / rel
    if hashlib.sha256(path.read_bytes()).hexdigest() != want:
        raise SystemExit(f"signed bundle file changed after manifest: {rel}")
manifest_path.write_text(
    json.dumps(manifest, indent=2, ensure_ascii=False) + "\n", encoding="utf-8"
)
PY

python3 - "$bundle" "$app_dir" "$version" <<'PY'
import datetime
import hashlib
import json
import os
import sys

bundle, app_dir, version = sys.argv[1:4]

def sha(path):
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()

macos = os.path.join(bundle, "Contents", "MacOS")
resources = os.path.join(bundle, "Contents", "Resources")
info = {
    "platform": "macos-" + os.uname().machine,
    "built_at": datetime.datetime.now(datetime.timezone.utc).isoformat(),
    "app_version": version,
    "source": "build-macos.sh output",
    "exe_sha256": sha(os.path.join(macos, "rsWGCNA")),
    "worker_sha256": sha(os.path.join(macos, "rs-wgcna-worker")),
    "regutrace_sha256": sha(os.path.join(macos, "regutrace")),
    "tools_manifest_sha256": sha(os.path.join(resources, "tools", "manifest.json")),
    "third_party_notices_sha256": sha(os.path.join(resources, "THIRD_PARTY_NOTICES.md")),
    "exe_sha256_stage": "after first bundle seal, before build-info.json was added; the final signed hash is in the package SHA256SUMS.txt",
}
with open(os.path.join(resources, "build-info.json"), "w", encoding="utf-8") as handle:
    json.dump(info, handle, indent=2)
    handle.write("\n")
PY

# build-info.json was added after the first seal; re-sign the bundle so the
# final app container is valid.
codesign --force --deep -s - "$bundle"

# The re-seal must not invalidate the manifest hashes refreshed above. Fail
# loudly rather than ship a DMG whose bundled ReguTrace tools are rejected.
python3 - "$bundle" "$build_root" <<'PY'
import hashlib
import json
import pathlib
import sys

bundle = pathlib.Path(sys.argv[1])
outdir = pathlib.Path(sys.argv[2])
root = bundle / "Contents" / "Resources" / "tools"
manifest = json.loads((root / "manifest.json").read_text(encoding="utf-8"))
for name, entry in manifest.get("tools", {}).items():
    path = root / entry["file"]
    if hashlib.sha256(path.read_bytes()).hexdigest() != entry["sha256"]:
        raise SystemExit(f"signed tool hash does not match manifest: {name}")
for rel, want in manifest.get("files", {}).items():
    if hashlib.sha256((root / rel).read_bytes()).hexdigest() != want:
        raise SystemExit(f"signed bundle file hash does not match manifest: {rel}")

files = {
    "Contents/MacOS/rsWGCNA": bundle / "Contents" / "MacOS" / "rsWGCNA",
    "Contents/MacOS/rs-wgcna-worker": bundle / "Contents" / "MacOS" / "rs-wgcna-worker",
    "Contents/MacOS/regutrace": bundle / "Contents" / "MacOS" / "regutrace",
    "Contents/Resources/tools/hmmsearch": root / "hmmsearch",
    "Contents/Resources/tools/blastp": root / "blastp",
    "Contents/Resources/tools/manifest.json": root / "manifest.json",
    "Contents/Resources/build-info.json": bundle / "Contents" / "Resources" / "build-info.json",
}
lines = [
    hashlib.sha256(path.read_bytes()).hexdigest() + "  " + rel
    for rel, path in files.items()
]
(outdir / "rsWGCNA-signed-SHA256SUMS.txt").write_text(
    "\n".join(lines) + "\n", encoding="utf-8"
)
print("signed executable/tool hashes verified against tools/manifest.json")
PY

mkdir -p "$build_root/stage"
cp -R "$bundle" "$build_root/stage/"
ln -s /Applications "$build_root/stage/Applications"
dmg="$build_root/rsWGCNA.dmg"
hdiutil create -volname rsWGCNA -srcfolder "$build_root/stage" -ov -format UDZO "$dmg" >/dev/null
rm -rf "$build_root/stage"

printf '%s  %s\n' "$(shasum -a 256 "$dmg" | awk '{print $1}')" "$(basename "$dmg")" \
  >> "$build_root/rsWGCNA-signed-SHA256SUMS.txt"

# Replace the previous stable names only after the new DMG is complete. Build
# intermediates stay hidden in build_root and are removed by the EXIT trap.
rm -rf "$output_dir/rsWGCNA.app"
mv "$bundle" "$output_dir/rsWGCNA.app"
mv "$dmg" "$output_dir/rsWGCNA.dmg"
mv "$build_root/rsWGCNA-signed-SHA256SUMS.txt" "$output_dir/rsWGCNA-signed-SHA256SUMS.txt"
bundle="$output_dir/rsWGCNA.app"
dmg="$output_dir/rsWGCNA.dmg"

echo "macOS app: $bundle"
echo "macOS DMG: $dmg"
echo "DMG bytes: $(stat -f%z "$dmg")"
echo "DMG SHA-256: $(shasum -a 256 "$dmg" | awk '{print $1}')"
