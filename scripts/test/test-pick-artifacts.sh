#!/usr/bin/env bash
# Usage: scripts/test/test-pick-artifacts.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT
pick=$here/../pick-artifacts.sh

job() { printf '{"name":"%s","conclusion":"%s","started_at":"2026-01-01T09:00:00Z","completed_at":"%s","steps":[{"name":"x"}]}' "$1" "$2" "$3"; }
art() { printf '{"id":1,"name":"%s","created_at":"%s","workflow_run":{"x":1}}' "$1" "$2"; }

cat >"$tmp/jobs.json" <<J
{"total_count":3,"jobs":[$(job "build (ok)" success 2026-01-01T10:00:00Z),$(job "build (bad)" failure 2026-01-01T10:00:00Z),$(job "build (late)" success 2026-01-01T10:00:00Z),$(job "build (rerun)" success 2026-01-01T10:00:00Z)]}
{"total_count":3,"jobs":[$(job "build (other)" success 2026-01-01T10:00:00Z),$(job "plan" success 2026-01-01T09:00:00Z)]}
J
cat >"$tmp/arts.json" <<J
{"total_count":9,"artifacts":[$(art build-ok 2026-01-01T09:59:59Z),$(art build-bad 2026-01-01T09:59:00Z),$(art build-late 2026-01-01T10:00:01Z),$(art build-nojob 2026-01-01T09:00:00Z),$(art build-OK 2026-01-01T09:00:00Z),$(art "build-x;y" 2026-01-01T09:00:00Z)]}
{"total_count":9,"artifacts":[$(art build-other 2026-01-01T10:00:00Z),$(art build-dup 2026-01-01T09:00:00Z),$(art build-dup 2026-01-01T09:00:01Z),$(art build-rerun 2026-01-01T08:00:00Z),$(art build-rerun 2026-01-01T09:30:00Z)]}
J

out=$(bash "$pick" "$tmp/jobs.json" "$tmp/arts.json" 2>"$tmp/err")
assert_eq picked 'ok
other
rerun' "$(sort <<<"$out")"
for id in bad late nojob; do
	assert_eq "warn-$id" 1 "$(grep -c "^::warning::.*$id" "$tmp/err")"
done
assert_eq dup-warn 1 "$(grep -c '^::warning::.*dup' "$tmp/err")"
assert_eq rerun-nowarn 0 "$(grep -c 'rerun' "$tmp/err" || true)"
assert_eq no-raw-names 0 "$(grep -c 'x;y' "$tmp/err" || true)"

echo '{"jobs":[]}' >"$tmp/nojobs.json"
assert_eq empty '' "$(bash "$pick" "$tmp/nojobs.json" "$tmp/arts.json" 2>/dev/null)"
rc=0
bash "$pick" "$tmp/nope.json" "$tmp/arts.json" 2>/dev/null || rc=$?
assert_eq missing-fails 1 "$([ "$rc" != 0 ] && echo 1)"

jq -nc '{jobs:[range(60)|{name:("build (p"+tostring+")"),conclusion:"success",started_at:"2026-01-01T09:00:00Z",completed_at:"2026-01-01T10:00:00Z",steps:[range(30)|{name:"s"}]}]}' >"$tmp/bigjobs.json"
jq -nc '{artifacts:[range(60)|{id:.,name:("build-p"+tostring),created_at:"2026-01-01T09:30:00Z",workflow_run:{x:"y"}}]}' >"$tmp/bigarts.json"
assert_eq big 60 "$(bash "$pick" "$tmp/bigjobs.json" "$tmp/bigarts.json" 2>/dev/null | wc -l | tr -d ' ')"
