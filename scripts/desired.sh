#!/usr/bin/env bash
# Usage: scripts/desired.sh <out-dir>
# Env:   TRINETRA_DIR     checkout of the trinetra repo (default .trinetra)
#        TRINETRA_REF     ref the checkout was taken at
#        TRINETRA_COMMIT  commit of the checkout
# Writes <out-dir>/<id>.json (the build-info file) for every plugin id.
# The trinetra-build release trailer is "sha256_file <out-dir>/<id>.json" from lib.sh.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
out=$1
td=$(cd "${TRINETRA_DIR:-$root/.trinetra}" && pwd)
mkdir -p "$out"

# shellcheck source=lib.sh
source "$root/scripts/lib.sh"
stage_sources

gover=$(go env GOVERSION)
community=" $(community_ids | tr '\n' ' ')"

for id in $(all_ids); do
	origin=trinetra
	case "$community" in *" $id "*) origin=registry ;; esac
	digest=$(trinetra-registry source-digest -dir "$td/plugins/$id" -gomod "$td/go.mod")
	jq -nS \
		--arg id "$id" \
		--arg version "$(manifest_version "$td/plugins/$id/plugin.json")" \
		--arg origin "$origin" \
		--arg ref "${TRINETRA_REF:?}" \
		--arg commit "${TRINETRA_COMMIT:?}" \
		--arg go "$gover" \
		--arg digest "$digest" \
		'{schema:1,id:$id,version:$version,origin:$origin,trinetra_ref:$ref,trinetra_commit:$commit,go:$go,source_sha256:$digest}' \
		>"$out/$id.json"
done
