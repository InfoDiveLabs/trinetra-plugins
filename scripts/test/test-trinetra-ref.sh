#!/usr/bin/env bash
# Usage: scripts/test/test-trinetra-ref.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
ref="$here/../trinetra-ref.sh"
fix="$here/fixtures/trinetra-releases.json"

if [ "$(printf 'v1~b\nv1\n' | LC_ALL=C sort -V | head -n1)" != "v1~b" ]; then
	if [ -n "${CI:-}" ]; then
		echo "test-trinetra-ref.sh: sort -V is not GNU-compatible" >&2
		exit 1
	fi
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

rc=0
out=$(TRINETRA_REF_OVERRIDE=$'v1;$(id)\nv0.6.0' bash "$ref" 2>/dev/null <"$fix") || rc=$?
assert_eq override-newline-rc 1 "$rc"
assert_eq override-newline-out "" "$out"

mk() { printf '[{"tag_name":"%s","draft":false,"assets":[{"name":"manifest.json"},{"name":"manifest.ci.sig"},{"name":"manifest.maint.sig"}]}]' "$1"; }
for bad in v0.07.0 v0.9.0-rc1; do
	rc=0
	err=$(jq --argjson s "$(mk "$bad")" '. + $s' "$fix" | bash "$ref" 2>&1 >/dev/null) || rc=$?
	assert_eq "signed-$bad-rc" 1 "$rc"
	assert_eq "signed-$bad-msg" "::error::release $bad is signed but its tag is not in the form vX.Y.Z or vX.Y.Z-word.N; set TRINETRA_REF_OVERRIDE or fix the tag" "$err"
done

nl=$(jq -n '[{"tag_name":"v9.9.9\nv0.1.0","draft":false,"assets":[{"name":"manifest.json"},{"name":"manifest.ci.sig"},{"name":"manifest.maint.sig"}]}]')
assert_eq newline-tag v0.7.0-beta.10 "$({ cat "$fix"; echo "$nl"; } | bash "$ref")"

rc=0
{ jq '.[:1]' "$fix"; echo '[{"tag_name":"v0.9.9","draft":false,"assets":null}]'; } | bash "$ref" >/dev/null 2>&1 || rc=$?
assert_eq jq-error 1 "$rc"
