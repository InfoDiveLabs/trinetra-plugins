#!/usr/bin/env bash
# Usage: scripts/test/test-trinetra-ref.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
ref="$here/../trinetra-ref.sh"
fix="$here/fixtures/trinetra-releases.json"

if ! command -v assert_eq >/dev/null; then
	assert_eq() { [ "$2" = "$3" ] || { printf 'assert_eq %s: want [%s] got [%s]\n' "$1" "$2" "$3" >&2; return 1; }; }
fi

if [ "$(printf 'v1~b\nv1\n' | sort -V | head -n1)" != "v1~b" ]; then
	echo "SKIP test-trinetra-ref.sh: sort -V is not GNU-compatible here; CI covers it" >&2
	exit 0
fi

signed='{"tag_name":"v0.7.0","draft":false,"assets":[{"name":"manifest.json"},{"name":"manifest.ci.sig"},{"name":"manifest.maint.sig"}]}'

assert_eq full v0.7.0-beta.10 "$(bash "$ref" <"$fix")"
assert_eq stable-wins v0.7.0 "$(jq --argjson s "$signed" '. + [$s]' "$fix" | bash "$ref")"
assert_eq two-arrays v0.7.0-beta.10 "$({ jq '.[:3]' "$fix"; jq '.[3:]' "$fix"; } | bash "$ref")"

err=$(TRINETRA_REF_OVERRIDE=v0.6.0 bash "$ref" 2>&1 >/dev/null <"$fix")
out=$(TRINETRA_REF_OVERRIDE=v0.6.0 bash "$ref" 2>/dev/null <"$fix")
assert_eq override v0.6.0 "$out"
assert_eq override-warning '::warning::TRINETRA_REF_OVERRIDE is set to v0.6.0' "$err"

rc=0
TRINETRA_REF_OVERRIDE='v1;x' bash "$ref" <"$fix" >/dev/null 2>&1 || rc=$?
assert_eq override-bad 1 "$rc"

rc=0
echo '[]' | bash "$ref" >/dev/null 2>&1 || rc=$?
assert_eq empty 1 "$rc"
