#!/usr/bin/env bash
# Usage: scripts/test/run.sh
# Runs every scripts/test/test-*.sh; prints ok or FAIL per file, exits non-zero if any failed.
# Tests use assert_eq <name> <want> <got>, exported from here.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)

assert_eq() {
	if [ "$2" != "$3" ]; then
		printf 'assert_eq %s: want [%s] got [%s]\n' "$1" "$2" "$3" >&2
		return 1
	fi
}
export -f assert_eq

failed=0
for t in "$here"/test-*.sh; do
	name=$(basename "$t")
	if bash "$t"; then
		echo "ok $name"
	else
		echo "FAIL $name"
		failed=1
	fi
done
exit "$failed"
