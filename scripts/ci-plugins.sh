#!/usr/bin/env bash
# Build the compiled plugins against the Filestash baseline.
set -euo pipefail

readonly UPSTREAM_SHA="283d75bad7b799ab6233a32a0d5d038c5d2ed3cd"
readonly UPSTREAM_URL="https://github.com/mickael-kerjean/filestash/archive/${UPSTREAM_SHA}.tar.gz"

for tool in curl git go tar; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "error: ${tool} is not on PATH. Install ${tool} first." >&2
    exit 1
  fi
done

cd "$(git rev-parse --show-toplevel)"

# The check compiles the plugin code, not the Filestash C libraries. Disable
# cgo so the run needs no Brotli or SQLite development headers.
export CGO_ENABLED=0

cache_root="${FILESTASH_PLUGIN_CACHE:-${TMPDIR:-/tmp}/filestash-plugins-${UPSTREAM_SHA}}"
source_dir="${cache_root}/source"
archive="${cache_root}/source.tar.gz"

mkdir -p -- "$cache_root"

if [[ ! -f "$archive" ]]; then
  echo "download the Filestash source at ${UPSTREAM_SHA}"
  curl -fsSL --retry 2 --max-time 180 -o "$archive" "$UPSTREAM_URL"
fi

if [[ ! -f "${source_dir}/go.mod" ]]; then
  rm -rf -- "$source_dir"
  mkdir -p -- "$source_dir"
  tar xzf "$archive" -C "$source_dir" --strip-components=1 --no-same-owner
fi

copy_plugin() {
  local source="$1"
  local target="$2"
  local destination="${source_dir}/${target}"

  rm -rf -- "$destination"
  mkdir -p -- "$destination"
  cp -R "${source}/." "$destination/"
}

copy_plugin plugins/oidc server/plugin/plg_authentication_oidc/oidc
copy_plugin plugins/s3 server/plugin/plg_backend_s3_stream
copy_plugin plugins/share server/plugin/plg_share_proper

echo "run go generate in server/pkg/env"
(cd "${source_dir}/server/pkg/env" && go generate)

packages=(
  ./server/plugin/plg_authentication_oidc/oidc
  ./server/plugin/plg_backend_s3_stream
  ./server/plugin/plg_share_proper
)

for package in "${packages[@]}"; do
  echo "build ${package}"
  (cd "$source_dir" && go build -tags fts5 "$package")
  echo "vet ${package}"
  (cd "$source_dir" && go vet -tags fts5 "$package")
done

echo "plugin build passed: oidc, s3, share"
