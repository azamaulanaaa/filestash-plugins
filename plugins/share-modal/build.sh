#!/usr/bin/env bash
# Pack the share-modal runtime plugin and check its contents.
set -euo pipefail

readonly UPSTREAM_SHA="283d75bad7b799ab6233a32a0d5d038c5d2ed3cd"
readonly UPSTREAM_URL="https://github.com/mickael-kerjean/filestash/archive/${UPSTREAM_SHA}.tar.gz"

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
output="${1:-${script_dir}/share-modal.zip}"
cache_dir="${2:-${TMPDIR:-/tmp}/filestash-share-modal-${UPSTREAM_SHA}}"
upstream_dir="${cache_dir}/source"
archive="${cache_dir}/source.tar.gz"
modal_source="${upstream_dir}/public/assets/pages/filespage/modal_share.js"
manifest="${script_dir}/manifest.json"
patch_file="${script_dir}/index.diff"

for tool in curl git tar; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "error: ${tool} is not on PATH. Install ${tool} first." >&2
    exit 1
  fi
done

python_cmd=()
for candidate in python3 python; do
  if command -v "$candidate" >/dev/null 2>&1 && "$candidate" -c 'import sys' >/dev/null 2>&1; then
    python_cmd=("$candidate")
    break
  fi
done
if ((${#python_cmd[@]} == 0)) && command -v mise >/dev/null 2>&1; then
  python_cmd=(mise x python@3.12.16 -- python3)
fi
if ((${#python_cmd[@]} == 0)); then
  echo "error: python3 is not on PATH. Install python3 first." >&2
  exit 1
fi

if [[ ! -f "$manifest" ]]; then
  echo "error: manifest.json does not exist in ${script_dir}." >&2
  exit 1
fi

if [[ ! -f "$patch_file" ]]; then
  echo "error: index.diff does not exist in ${script_dir}." >&2
  exit 1
fi

mkdir -p -- "$cache_dir"

if [[ ! -f "$archive" ]]; then
  echo "download the upstream tree at ${UPSTREAM_SHA}"
  curl -fsSL --retry 2 --max-time 180 -o "$archive" "$UPSTREAM_URL"
fi

if [[ ! -f "$modal_source" ]]; then
  mkdir -p -- "$upstream_dir"
  tar xzf "$archive" -C "$upstream_dir" --strip-components=1 --no-same-owner
fi

echo "check the patch against the upstream tree"
if ! (cd "$upstream_dir" && git apply --check --verbose "$patch_file"); then
  echo "error: the patch does not apply to the upstream tree." >&2
  exit 1
fi

"${python_cmd[@]}" - "$manifest" "$patch_file" "$output" <<'PY'
import json
import sys
import zipfile
from pathlib import Path

manifest_path = Path(sys.argv[1])
patch_path = Path(sys.argv[2])
output_path = Path(sys.argv[3])


def fail(message):
    print("error: " + message, file=sys.stderr)
    raise SystemExit(1)


try:
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
except (OSError, ValueError) as err:
    fail("manifest.json is not valid JSON: " + str(err))

modules = manifest.get("modules")
if not isinstance(modules, list) or len(modules) != 1:
    fail("manifest.json must declare one module.")

module = modules[0]
if module.get("type") != "patch":
    fail("the module type must be patch.")

entrypoint = module.get("entrypoint")
if not isinstance(entrypoint, str) or not entrypoint:
    fail("the module entrypoint must be a name.")

names = ["manifest.json", entrypoint]
if len(set(names)) != len(names):
    fail("the entrypoint must not be manifest.json.")

payload = {
    "manifest.json": manifest_path.read_bytes(),
    entrypoint: patch_path.read_bytes(),
}

with zipfile.ZipFile(output_path, "w", zipfile.ZIP_DEFLATED) as archive:
    for name in names:
        archive.writestr(name, payload[name])

with zipfile.ZipFile(output_path) as archive:
    actual = archive.namelist()
    if set(actual) != set(names) or len(actual) != len(names):
        fail("ZIP entries do not match the manifest.")
    for name in names:
        if archive.read(name) != payload[name]:
            fail("ZIP entry content does not match the source: " + name + ".")

print("packed " + str(output_path))
PY

echo "built ${output}"
