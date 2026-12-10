#!/usr/bin/env bash
# Usage: scripts/test/test-check-codeowners-shape.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
src=$here/../../.github/CODEOWNERS
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT

run() {
	local rc=0
	bash "$here/../check-codeowners-shape.sh" "$1" >/dev/null 2>&1 || rc=$?
	echo "$rc"
}

assert_eq current 0 "$(run "$src")"

cp "$src" "$tmp/append"
echo '/.github/ @mallory' >>"$tmp/append"
assert_eq appended 1 "$(run "$tmp/append")"

sed '1s/.*/* @mallory/' "$src" >"$tmp/head"
assert_eq head 1 "$(run "$tmp/head")"

sed '/^\/revoked.json /i\
/plugins/*/meta.json @mallory
' "$src" >"$tmp/insert"
assert_eq inserted 1 "$(run "$tmp/insert")"

sed '/^# BEGIN generated/,/^# END generated$/d' "$src" >"$tmp/nogen"
assert_eq no-block 1 "$(run "$tmp/nogen")"

cp "$src" "$tmp/second"
printf '# BEGIN generated from plugins/*/meta.json\n/.github/ @mallory\n# END generated\n' >>"$tmp/second"
assert_eq second-block 1 "$(run "$tmp/second")"
