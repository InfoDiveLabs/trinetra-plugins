#!/usr/bin/env bash
# Usage: scripts/test/test-sweep-plan.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT
sweep=$here/../sweep-plan.sh

rel() { # tag draft asset...
	local tag=$1 draft=$2
	shift 2
	printf '%s\n' "$@" | jq -R . | jq -sc --arg t "$tag" --argjson d "$draft" '{tag_name:$t,draft:$d,body:"",assets:[.[]|select(.!="")|{name:.}]}'
}
arr() { jq -sc . ; }
idx='{"plugins":[{"id":"net","versions":[{"version":"1.0.0"}]}]}'
echo "$idx" >"$tmp/idx.json"

for i in 0 1 2 3 4 5 6 7 8 9 10; do
	rel "p$i-v1.0.0" true "p$i-1.0.0-build.tgz" plugin.json.maint.sig
done | arr >"$tmp/eleven.json"
out=$(bash "$sweep" "$tmp/eleven.json" "$tmp/idx.json")
assert_eq eleven 11 "$(grep -c '^publish ' <<<"$out")"
assert_eq first 'publish p0-v1.0.0 p0 1.0.0' "$(head -n 1 <<<"$out")"

{
	rel nosig-v1.0.0 true nosig-1.0.0-build.tgz
	rel nobuild-v1.0.0 true plugin.json.maint.sig
	rel net-v1.0.0 false net-1.0.0-linux-amd64.tgz
	rel buildonly-v1.0.0 false buildonly-1.0.0-build.tgz
	rel index false index.json
} | arr >"$tmp/none.json"
assert_eq none '' "$(bash "$sweep" "$tmp/none.json" "$tmp/idx.json")"

{
	rel net-v1.0.0 false net-1.0.0-linux-amd64.tgz
	rel net-v1.1.0 false net-1.1.0-linux-arm64.tgz
} | arr >"$tmp/pub.json"
assert_eq absent 'index net-v1.1.0 net 1.1.0' "$(bash "$sweep" "$tmp/pub.json" "$tmp/idx.json")"
assert_eq dash 'index net-v1.0.0 net 1.0.0
index net-v1.1.0 net 1.1.0' "$(bash "$sweep" "$tmp/pub.json" - )"

rel net-v2-v1.0.0 false net-v2-1.0.0-linux-amd64.tgz | arr >"$tmp/v2.json"
assert_eq net-v2 'index net-v2-v1.0.0 net-v2 1.0.0' "$(bash "$sweep" "$tmp/v2.json" "$tmp/idx.json")"
rel net-v2-v1.0.0 true net-v2-1.0.0-build.tgz plugin.json.maint.sig | arr >"$tmp/v2d.json"
assert_eq net-v2-draft 'publish net-v2-v1.0.0 net-v2 1.0.0' "$(bash "$sweep" "$tmp/v2d.json" "$tmp/idx.json")"

{
	rel b-v1.0.0 true b-1.0.0-build.tgz plugin.json.maint.sig | arr
	rel a-v1.0.0 false a-1.0.0-linux-amd64.tgz | arr
} >"$tmp/two.json"
assert_eq two 'index a-v1.0.0 a 1.0.0
publish b-v1.0.0 b 1.0.0' "$(bash "$sweep" "$tmp/two.json" "$tmp/idx.json")"

printf '%s\n' '[{"tag_name":"net-v1.0.0","draft":false,"body":""}]' >"$tmp/noassets.json"
for bad in '{"plugins":null}' '{}' '[]'; do
	echo "$bad" >"$tmp/badidx.json"
	rc=0
	bash "$sweep" "$tmp/pub.json" "$tmp/badidx.json" >/dev/null 2>&1 || rc=$?
	assert_eq "badidx-$bad" 1 "$rc"
done
rc=0
bash "$sweep" "$tmp/noassets.json" - >/dev/null 2>&1 || rc=$?
assert_eq noassets 1 "$rc"

before=$(find "$tmp" -type f | sort | xargs shasum | shasum)
bash "$sweep" "$tmp/pub.json" "$tmp/idx.json" >/dev/null
assert_eq no-writes "$before" "$(find "$tmp" -type f | sort | xargs shasum | shasum)"
