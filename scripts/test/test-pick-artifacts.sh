#!/usr/bin/env bash
# Usage: scripts/test/test-pick-artifacts.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT
pick=$here/../pick-artifacts.sh

job() { printf '{"name":"%s","conclusion":"%s","run_attempt":1,"started_at":"2026-01-01T09:00:00Z","completed_at":"%s","steps":[{"name":"x"}]}' "$1" "$2" "$3"; }
tjob() { printf '{"name":"test (%s)","conclusion":"%s","started_at":"%s","completed_at":"2026-01-01T12:00:00Z"}' "$1" "$2" "${3:-2026-01-01T11:00:00Z}"; }
art() { printf '{"id":%s,"name":"%s","created_at":"%s","workflow_run":{"x":1}}' "$3" "$1" "$2"; }

cat >"$tmp/jobs.json" <<J
{"total_count":3,"jobs":[$(job "build (ok)" success 2026-01-01T10:00:00Z),$(job "build (bad)" failure 2026-01-01T10:00:00Z),$(job "build (late)" success 2026-01-01T10:00:00Z),$(job "build (rerun)" success 2026-01-01T10:00:00Z)]}
{"total_count":3,"jobs":[$(job "build (other)" success 2026-01-01T10:00:00Z),$(job "plan" success 2026-01-01T09:00:00Z),$(tjob ok success),$(tjob bad success),$(tjob late success),$(tjob other success 2026-01-01T10:00:00Z)]}
{"total_count":3,"jobs":[$(tjob rerun success)]}
J
cat >"$tmp/arts.json" <<J
{"total_count":9,"artifacts":[$(art build-ok 2026-01-01T09:59:59Z 101),$(art build-bad 2026-01-01T09:59:00Z 102),$(art build-late 2026-01-01T10:00:01Z 103),$(art build-nojob 2026-01-01T09:00:00Z 104),$(art build-OK 2026-01-01T09:00:00Z 105),$(art "build-x;y" 2026-01-01T09:00:00Z 106)]}
{"total_count":9,"artifacts":[$(art build-other 2026-01-01T10:00:00Z 107),$(art build-dup 2026-01-01T09:00:00Z 108),$(art build-dup 2026-01-01T09:00:01Z 109),$(art build-rerun 2026-01-01T08:00:00Z 110),$(art build-rerun 2026-01-01T09:30:00Z 111)]}
J

out=$(bash "$pick" "$tmp/jobs.json" "$tmp/arts.json" 2>"$tmp/err")
assert_eq picked 'ok	101
other	107
rerun	111' "$(sort <<<"$out")"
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

jq -nc '{jobs:([range(60)|{name:("build (p"+tostring+")"),conclusion:"success",run_attempt:1,started_at:"2026-01-01T09:00:00Z",completed_at:"2026-01-01T10:00:00Z",steps:[range(30)|{name:"s"}]}] + [range(60)|{name:("test (p"+tostring+")"),conclusion:"success",started_at:"2026-01-01T10:00:00Z",completed_at:"2026-01-01T11:00:00Z"}])}' >"$tmp/bigjobs.json"
jq -nc '{artifacts:[range(60)|{id:.,name:("build-p"+tostring),created_at:"2026-01-01T09:30:00Z",workflow_run:{x:"y"}}]}' >"$tmp/bigarts.json"
assert_eq big 60 "$(bash "$pick" "$tmp/bigjobs.json" "$tmp/bigarts.json" 2>/dev/null | wc -l | tr -d ' ')"

jq -nc '{artifacts:[{id:"12x",name:"build-ok",created_at:"2026-01-01T09:30:00Z"}]}' >"$tmp/badid.json"
jq -nc '{jobs:[{name:"build (ok)",conclusion:"success",run_attempt:1,started_at:"2026-01-01T09:00:00Z",completed_at:"2026-01-01T10:00:00Z"},{name:"test (ok)",conclusion:"success",started_at:"2026-01-01T10:00:00Z",completed_at:"2026-01-01T11:00:00Z"}]}' >"$tmp/okjob.json"
assert_eq badid '' "$(bash "$pick" "$tmp/okjob.json" "$tmp/badid.json" 2>/dev/null)"

bjob='{"name":"build (tst)","conclusion":"success","run_attempt":1,"started_at":"2026-01-01T09:00:00Z","completed_at":"2026-01-01T10:00:00Z"}'
jq -nc '{artifacts:[{id:7,name:"build-tst",created_at:"2026-01-01T09:30:00Z"}]}' >"$tmp/tart.json"
tcase() {
	echo "{\"jobs\":[$bjob${1:+,$1}]}" >"$tmp/tjobs.json"
	bash "$pick" "$tmp/tjobs.json" "$tmp/tart.json" 2>"$tmp/terr"
}
assert_eq test-missing '' "$(tcase '')"
assert_eq test-missing-warn 1 "$(grep -c '^::warning::tst: its test job did not succeed; skipping$' "$tmp/terr")"
for c in failure skipped cancelled null; do
	if [ "$c" = null ]; then t=$(tjob tst success | jq -c '.conclusion = null'); else t=$(tjob tst "$c"); fi
	assert_eq "test-$c" '' "$(tcase "$t")"
	assert_eq "test-$c-warn" 1 "$(grep -c '^::warning::tst: its test job did not succeed; skipping$' "$tmp/terr")"
done
assert_eq test-early '' "$(tcase "$(tjob tst success 2026-01-01T09:59:59Z)")"
assert_eq test-early-warn 1 "$(grep -c '^::warning::tst: its test job did not succeed; skipping$' "$tmp/terr")"
assert_eq test-nostart '' "$(tcase "$(tjob tst success | jq -c '.started_at = null')")"
assert_eq test-equal "tst	7" "$(tcase "$(tjob tst success 2026-01-01T10:00:00Z)")"
assert_eq test-ok "tst	7" "$(tcase "$(tjob tst success)")"
assert_eq test-ok-nowarn 0 "$(grep -c . "$tmp/terr" || true)"

for att in 2 '"1"' null; do
	bjob=$(jq -c --argjson a "$att" '.run_attempt = $a' <<<"$bjob")
	assert_eq "attempt-$att" '' "$(tcase "$(tjob tst success)")"
	assert_eq "attempt-$att-warn" 1 "$(grep -c "^::warning::tst: its build job is not from the run's first attempt; skipping$" "$tmp/terr")"
done
bjob=$(jq -c 'del(.run_attempt)' <<<"$bjob")
assert_eq attempt-missing '' "$(tcase "$(tjob tst success)")"
