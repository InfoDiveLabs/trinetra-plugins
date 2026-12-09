#!/usr/bin/env bash
# Usage: scripts/fetch-index.sh <out-file>
# Env:   GH_TOKEN, GH_REPO
# Downloads the index release's index.json to a fresh directory and prints its path, or prints "-" if the index release does not exist.
# Any other gh failure exits 1.
set -euo pipefail

out=${1:?usage: fetch-index.sh <out-file>}
dir=$(mktemp -d)
err=$(mktemp)
trap 'rm -f "$err"' EXIT
if gh release download index -p index.json -D "$dir" 2>"$err"; then
	echo "$dir/index.json" >"$out"
elif [ "$(cat "$err")" = "release not found" ]; then
	echo "-" >"$out"
else
	cat "$err" >&2
	exit 1
fi
