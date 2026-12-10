#!/usr/bin/env bash
# Usage: scripts/desired.sh <out-dir>
# Env:   TRINETRA_REF     ref of the signing tool the registry runs with
#        TRINETRA_COMMIT  commit of that ref
# Writes <out-dir>/<id>.json (the build-info file) for every plugin id, via trinetra-plugin build-info.
# The trinetra-build release trailer is "sha256_file <out-dir>/<id>.json" from lib.sh.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
out=$1
case "$out" in /*) ;; *) out=$PWD/$out ;; esac
ref=${TRINETRA_REF:?}
commit=${TRINETRA_COMMIT:?}

# shellcheck source=lib.sh
source "$root/scripts/lib.sh"

cd "$root"
tp build-info --out "$out" --tool-ref "$ref" --tool-commit "$commit"
