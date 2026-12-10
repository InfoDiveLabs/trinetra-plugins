#!/usr/bin/env bash
# Usage: scripts/test/test-desired.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT
export FAKE_LOG=$tmp/log
: >"$FAKE_LOG"
export TRINETRA_PLUGIN_BIN=$here/bin/trinetra-plugin
export TRINETRA_REF=v0.7.0 TRINETRA_COMMIT=$(printf 'a%.0s' {1..40})

bash "$here/../desired.sh" "$tmp/out"
assert_eq args "tp build-info --out $tmp/out --tool-ref v0.7.0 --tool-commit $TRINETRA_COMMIT" "$(cat "$FAKE_LOG")"
assert_eq writes-nothing '' "$(ls -A "$tmp" | grep -v '^log$' || true)"

rc=0
(unset TRINETRA_REF; bash "$here/../desired.sh" "$tmp/out" 2>/dev/null) || rc=$?
assert_eq noref-rc 1 "$rc"
FAKE_TP_RC=3 bash "$here/../desired.sh" "$tmp/out" || rc=$?
assert_eq tp-fail-rc 3 "$rc"
