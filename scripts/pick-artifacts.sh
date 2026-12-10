#!/usr/bin/env bash
# Usage: scripts/pick-artifacts.sh <jobs.json> <artifacts.json>
# Inputs are gh api --paginate output for a run's jobs and artifacts.
# Prints the id of each build-<id> artifact whose job "build (<id>)" succeeded and which was created no later than the job completed.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
# shellcheck source=lib.sh
source "$root/scripts/lib.sh"

jobs=$1
arts=$2

jobsj=$(jq -s '[.[].jobs[]?]' "$jobs")
rows=$(jq -rs --argjson j "$jobsj" '
	[.[].artifacts[]? | {name, created_at}] as $a
	| ($j | map({key: .name, value: .}) | from_entries) as $jobs
	| $a | group_by(.name)[]
	| [.[0].name, (length | tostring), (.[0].created_at // ""),
	   ($jobs["build (" + (.[0].name | ltrimstr("build-")) + ")"] | if . == null then "-" else .conclusion // "-" end),
	   ($jobs["build (" + (.[0].name | ltrimstr("build-")) + ")"] | if . == null then "" else .completed_at // "" end)]
	| @tsv
' "$arts")

while IFS=$'\t' read -r name n created concl completed; do
	[ -n "$name" ] || continue
	id=${name#build-}
	if [ "$id" = "$name" ] || ! [[ $id =~ $id_re ]]; then
		echo "::warning::ignoring an unexpected artifact" >&2
		continue
	fi
	if [ "$n" != 1 ]; then
		echo "::warning::$id: more than one artifact; skipping" >&2
	elif [ "$concl" != success ]; then
		echo "::warning::$id: its build job did not succeed; skipping" >&2
	elif [ -z "$completed" ] || [ -z "$created" ] || [[ $created > $completed ]]; then
		echo "::warning::$id: the artifact was created after its build job finished; skipping" >&2
	else
		echo "$id"
	fi
done <<<"$rows"
