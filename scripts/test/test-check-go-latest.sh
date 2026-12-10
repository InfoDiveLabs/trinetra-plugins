#!/usr/bin/env bash
# Usage: scripts/test/test-check-go-latest.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT
cat >"$tmp/dl.json" <<'J'
[{"version":"go1.28rc1","stable":false},{"version":"go1.27.5","stable":true},{"version":"go1.27.4","stable":true},{"version":"go1.26.9","stable":true}]
J

run() {
	printf '%s\n' "$1" >"$tmp/go-version"
	GO_VERSION_FILE=$tmp/go-version bash "$here/../check-go-latest.sh" <"$tmp/dl.json" 2>/dev/null
}

rc=0
run 1.27.5 || rc=$?
assert_eq current 0 "$rc"
rc=0
run 1.27.4 || rc=$?
assert_eq stale 1 "$rc"
rc=0
echo '[]' | GO_VERSION_FILE=$tmp/go-version bash "$here/../check-go-latest.sh" 2>/dev/null || rc=$?
assert_eq empty 1 "$rc"
