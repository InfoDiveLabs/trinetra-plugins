#!/usr/bin/env bash
# Usage: gh api --paginate repos/<owner>/trinetra/releases | scripts/trinetra-ref.sh
# Env:   TRINETRA_REF_OVERRIDE  tag to use instead of the highest signed release
# Reads GitHub release JSON arrays on stdin; prints the highest published tag that has
# manifest.json, manifest.ci.sig and manifest.maint.sig.
set -euo pipefail

pattern='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[A-Za-z]+\.(0|[1-9][0-9]*))?$'
looks='^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]*)?$'

if [ -n "${TRINETRA_REF_OVERRIDE:-}" ]; then
	if ! [[ $TRINETRA_REF_OVERRIDE =~ $pattern ]]; then
		echo "TRINETRA_REF_OVERRIDE is not a valid Trinetra tag" >&2
		exit 1
	fi
	echo "::warning::TRINETRA_REF_OVERRIDE is set to $TRINETRA_REF_OVERRIDE" >&2
	printf '%s\n' "$TRINETRA_REF_OVERRIDE"
	exit 0
fi

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
jq -j '
	.[]
	| select(.draft == false)
	| select([.assets[].name] as $a
		| ["manifest.json", "manifest.ci.sig", "manifest.maint.sig"] | all(. as $n | $a | index($n)))
	| select(.tag_name | type == "string" and (contains("\u0000") | not))
	| .tag_name + "\u0000"' >"$tmp" || {
	echo "could not parse the release list" >&2
	exit 1
}

good=()
while IFS= read -r -d '' tag; do
	if [[ $tag =~ $pattern ]]; then
		good+=("$tag")
	elif [[ $tag =~ $looks ]]; then
		echo "::error::release $tag is signed but its tag is not in the form vX.Y.Z or vX.Y.Z-word.N; set TRINETRA_REF_OVERRIDE or fix the tag" >&2
		exit 1
	fi
done <"$tmp"

if [ "${#good[@]}" -eq 0 ]; then
	echo "no published, co-signed Trinetra release found" >&2
	exit 1
fi
printf '%s\n' "${good[@]}" | sed 's/-/~/' | LC_ALL=C sort -V | tail -n1 | sed 's/~/-/'
