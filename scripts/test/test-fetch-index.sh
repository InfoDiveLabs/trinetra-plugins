#!/usr/bin/env bash
# Usage: scripts/test/test-fetch-index.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT
export PATH=$here/bin:$PATH FAKE_LOG=$tmp/log FAKE_STATE=$tmp
fetch=$here/../fetch-index.sh

bash "$fetch" "$tmp/out"
assert_eq missing - "$(cat "$tmp/out")"

echo '{"plugins":[]}' >"$tmp/idx.json"
FAKE_INDEX=$tmp/idx.json bash "$fetch" "$tmp/out"
assert_eq found '{"plugins":[]}' "$(cat "$(cat "$tmp/out")")"

if FAKE_GH_FAIL="release download" bash "$fetch" "$tmp/out" 2>/dev/null; then
	echo "other gh errors must fail" >&2
	exit 1
fi
