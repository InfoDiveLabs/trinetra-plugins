#!/usr/bin/env bash
# Usage: scripts/test/test-draft-plan.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT
plan=$here/../draft-plan.sh
source "$here/../lib.sh"
fx=$here/fixtures
h1=$(printf 'a%.0s' {1..64})

want() {
	local dir=$tmp/want-$1
	shift
	mkdir -p "$dir"
	local spec id v
	for spec in "$@"; do
		id=${spec%@*}
		v=${spec#*@}
		jq -nS --arg id "$id" --arg v "$v" --arg s "$h1" \
			'{schema:1,id:$id,version:$v,origin:"trinetra",trinetra_ref:"r",trinetra_commit:"c",go:"go1",source_sha256:$s}' >"$dir/$id.json"
	done
	echo "$dir"
}

run() {
	local dir=$1 name=$2 f=$tmp/rel-$2.json build
	build=x
	[ ! -f "$dir/net.json" ] || build=$(sha256_file "$dir/net.json")
	sed "s/@BUILD@/$build/" "$fx/releases-$name.json" >"$f"
	bash "$plan" "$dir" "$f"
}

d=$(want one net@1.0.0)
assert_eq create 'create net-v1.0.0 net 1.0.0' "$(run "$d" create)"
assert_eq keep 'keep net-v1.0.0 net 1.0.0' "$(run "$d" keep)"
assert_eq replace 'prune core-v2.0.0 core 2.0.0
replace net-v1.0.0 net 1.0.0' "$(run "$d" replace)"
assert_eq signed 'signed net-v1.0.0 net 1.0.0
signed old-v0.1.0 old 0.1.0' "$(run "$d" signed)"
assert_eq published 'published net-v1.0.0 net 1.0.0' "$(run "$d" published)"
assert_eq legacy 'legacy net-v1.0.0 net 1.0.0' "$(run "$d" legacy)"
assert_eq conflict 'conflict net-v1.0.0 net 1.0.0' "$(run "$d" conflict)"
assert_eq prune 'prune net-v0.9.0 net 0.9.0
create net-v1.0.0 net 1.0.0
prune net-v2-v0.9.0 net-v2 0.9.0' "$(run "$d" prune)"
assert_eq crlf 'keep net-v1.0.0 net 1.0.0' "$(run "$d" crlf)"
assert_eq lastwins 'legacy core-v2.0.0 core 2.0.0
published net-v1.0.0 net 1.0.0' "$(run "$(want lw net@1.0.0 core@2.0.0)" lastwins)"

d2=$(want two a@1.0.0 b@1.0.0)
assert_eq split "$(run "$d2" split-b)" "$(run "$d2" split-a)"
assert_eq split-plan 'legacy a-v1.0.0 a 1.0.0
replace b-v1.0.0 b 1.0.0' "$(run "$d2" split-a)"

d3=$(want v2 net-v2@1.0.0)
assert_eq net-v2 'prune net-v2-v0.9.0 net-v2 0.9.0
create net-v2-v1.0.0 net-v2 1.0.0' "$(bash "$plan" "$d3" <(jq -c '[.[]|select(.tag_name=="net-v2-v0.9.0")]' "$fx/releases-prune.json"))"

d4=$(want mig a@1.1.0 b@1.1.0 c@1.1.0)
out=$(bash "$plan" "$d4" "$fx/releases-migration.json")
assert_eq mig-legacy 11 "$(grep -c '^legacy ' <<<"$out")"
assert_eq mig-create 3 "$(grep -c '^create ' <<<"$out")"

assert_eq bad-build 'replace core-v1.0.0 core 1.0.0
replace net-v1.0.0 net 1.0.0' "$(run "$(want bb net@1.0.0 core@1.0.0)" bad-build)"
assert_eq bad-source 'conflict net-v1.0.0 net 1.0.0' "$(run "$d" bad-source)"
assert_eq bad-last 'conflict net-v1.0.0 net 1.0.0' "$(run "$d" bad-last)"
for n in no-assets null-assets; do
	rc=0
	err=$(bash "$plan" "$d" "$fx/releases-$n.json" 2>&1 >/dev/null) || rc=$?
	assert_eq "$n-rc" 1 "$rc"
	assert_eq "$n-msg" 'draft-plan: cannot read releases (missing or non-array assets?)' "$(tail -n 1 <<<"$err")"
done

before=$(find "$tmp" -type f | sort | xargs shasum | shasum)
bash "$plan" "$d" "$fx/releases-keep.json" >/dev/null
assert_eq no-writes "$before" "$(find "$tmp" -type f | sort | xargs shasum | shasum)"

d5=$tmp/want-s2
mkdir -p "$d5"
for i in {0..13}; do
	jq -nS --arg id "leg$i" --arg s "$h1" '{schema:2,id:$id,version:"1.0.0",source_sha256:$s}' >"$d5/leg$i.json"
done
jq -nS --arg s "$h1" '{schema:2,id:"pub",version:"1.0.0",source_sha256:$s}' >"$d5/pub.json"
jq -nS --arg s "$h1" '{schema:2,id:"conf",version:"1.0.0",source_sha256:$s}' >"$d5/conf.json"
jq -nS --arg s "$h1" '{schema:2,id:"dr",version:"1.0.0",source_sha256:$s}' >"$d5/dr.json"
out=$(bash "$plan" "$d5" "$fx/releases-schema2.json")
assert_eq s2-legacy 14 "$(grep -c '^legacy ' <<<"$out")"
assert_eq s2-published 'published pub-v1.0.0 pub 1.0.0' "$(grep '^published ' <<<"$out")"
assert_eq s2-conflict 'conflict conf-v1.0.0 conf 1.0.0' "$(grep '^conflict ' <<<"$out")"
assert_eq s2-replace 'replace dr-v1.0.0 dr 1.0.0' "$(grep '^replace ' <<<"$out")"
assert_eq s2-create 0 "$(grep -c '^create ' <<<"$out" || true)"
