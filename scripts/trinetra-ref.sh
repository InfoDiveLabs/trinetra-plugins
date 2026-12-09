#!/usr/bin/env bash
# Usage: gh api --paginate repos/<owner>/trinetra/releases | scripts/trinetra-ref.sh
# Env:   TRINETRA_REF_OVERRIDE  tag to use instead of the highest signed release
# Reads GitHub release JSON arrays on stdin; prints the highest published tag that has
# manifest.json, manifest.ci.sig and manifest.maint.sig.
set -euo pipefail

pattern='^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z]+\.[0-9]+)?$'

if [ -n "${TRINETRA_REF_OVERRIDE:-}" ]; then
	if ! printf '%s\n' "$TRINETRA_REF_OVERRIDE" | grep -Eq "$pattern"; then
		echo "TRINETRA_REF_OVERRIDE is not a valid Trinetra tag" >&2
		exit 1
	fi
	echo "::warning::TRINETRA_REF_OVERRIDE is set to $TRINETRA_REF_OVERRIDE" >&2
	printf '%s\n' "$TRINETRA_REF_OVERRIDE"
	exit 0
fi

best=$(jq -r '
	.[]
	| select(.draft == false)
	| select([.assets[].name] as $a
		| ["manifest.json", "manifest.ci.sig", "manifest.maint.sig"] | all(. as $n | $a | index($n)))
	| .tag_name' | grep -E "$pattern" | sed 's/-/~/' | sort -V | tail -n1 | sed 's/~/-/' || true)

if [ -z "$best" ]; then
	echo "no published, co-signed Trinetra release found" >&2
	exit 1
fi
printf '%s\n' "$best"
