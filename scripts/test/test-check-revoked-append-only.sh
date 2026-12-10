#!/usr/bin/env bash
# Usage: scripts/test/test-check-revoked-append-only.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT

run() {
	printf '%s\n' "$1" >"$tmp/base.json"
	printf '%s\n' "$2" >"$tmp/head.json"
	local rc=0
	bash "$here/../check-revoked-append-only.sh" "$tmp/base.json" "$tmp/head.json" >/dev/null 2>&1 || rc=$?
	echo "$rc"
}

a='{"id":"foo","version":"1.0.0"}'
b='{"id":"bar","version":"2.0.0"}'
c='{"id":"baz","version":"0.1.0"}'

assert_eq empty 0 "$(run '[]' '[]')"
assert_eq append 0 "$(run "[$a,$b]" "[$a,$b,$c]")"
assert_eq removal 1 "$(run "[$a,$b]" "[$a]")"
assert_eq reorder 0 "$(run "[$a,$b]" "[$b,$a]")"
assert_eq edited 1 "$(run "[$a]" '[{"id":"foo","version":"1.0.1"}]')"
assert_eq not-array 1 "$(run '[]' '{}')"
assert_eq bad-json 1 "$(run '[]' '[')"
