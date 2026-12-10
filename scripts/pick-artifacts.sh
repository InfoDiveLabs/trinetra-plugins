#!/usr/bin/env bash
# Usage: scripts/pick-artifacts.sh <jobs.json> <artifacts.json>
# Inputs are gh api --paginate output for a run's jobs and artifacts.
# Prints "<id><TAB><artifact id>" for each build-<id> artifact whose job "build (<id>)" succeeded and which was created no later than the job completed,
# when "build (<id>)" ran in the run's first attempt and job "test (<id>)" succeeded and started no earlier than "build (<id>)" completed.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
# shellcheck source=lib.sh
source "$root/scripts/lib.sh"

jobs=$1
arts=$2

pj=$(mktemp)
pa=$(mktemp)
trap 'rm -f "$pj" "$pa"' EXIT
jq -s '[.[].jobs[]? | {name, conclusion, run_attempt, started_at, completed_at}]' "$jobs" >"$pj"
jq -s '[.[].artifacts[]? | {name, id, created_at}]' "$arts" >"$pa"
rows=$(jq -r --slurpfile j "$pj" '
	($j[0] | map({key: .name, value: .}) | from_entries) as $jobs
	| . as $a
	| [.[].name] | unique[]
	| . as $n
	| $jobs["build (" + ($n | ltrimstr("build-")) + ")"] as $job
	| $jobs["test (" + ($n | ltrimstr("build-")) + ")"] as $test
	| [$n,
	   ($job.conclusion // "-"),
	   (if $job != null and $job.run_attempt == 1 then "first" else "-" end),
	   (if $test != null and $test.conclusion == "success" and ($test.started_at // "") != ""
	      and ($job.completed_at // "") != "" and $test.started_at >= $job.completed_at
	    then "ok" else "-" end),
	   (if $job == null or ($job.started_at // "") == "" or ($job.completed_at // "") == "" then []
	    else [$a[] | select(.name == $n and (.created_at // "") >= $job.started_at and (.created_at // "") <= $job.completed_at)] end
	    | (length | tostring), (.[0].id // "" | tostring))]
	| @tsv
' "$pa")

while IFS=$'\t' read -r name concl attempt tested n aid; do
	[ -n "$name" ] || continue
	id=${name#build-}
	if [ "$id" = "$name" ] || ! [[ $id =~ $id_re ]]; then
		echo "::warning::ignoring an unexpected artifact" >&2
	elif [ "$concl" != success ]; then
		echo "::warning::$id: its build job did not succeed; skipping" >&2
	elif [ "$attempt" != first ]; then
		echo "::warning::$id: its build job is not from the run's first attempt; skipping" >&2
	elif [ "$tested" != ok ]; then
		echo "::warning::$id: its test job did not succeed; skipping" >&2
	elif [ "$n" != 1 ]; then
		echo "::warning::$id: not exactly one artifact from its build job's run window; skipping" >&2
	elif ! [[ $aid =~ ^[0-9]+$ ]]; then
		echo "::warning::$id: the artifact has no numeric id; skipping" >&2
	else
		printf '%s\t%s\n' "$id" "$aid"
	fi
done <<<"$rows"
