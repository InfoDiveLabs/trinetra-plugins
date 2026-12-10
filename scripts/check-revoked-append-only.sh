#!/usr/bin/env bash
# Usage: scripts/check-revoked-append-only.sh <base-file> <head-file>
# Fails unless every entry of the base revoked.json is still in the head one.
set -euo pipefail

if [ $# -ne 2 ]; then
	echo "usage: $0 <base-file> <head-file>" >&2
	exit 2
fi

jq -en --slurpfile b "$1" --slurpfile h "$2" '
  ($b | length) == 1 and ($h | length) == 1 and ($b[0] | type) == "array" and ($h[0] | type) == "array"
  and ($h[0] as $head | all($b[0][]; . as $e | any($head[]; . == $e)))
' >/dev/null || { echo "revoked.json: entries were removed or changed, or a file is not one JSON array" >&2; exit 1; }
echo "revoked.json is append-only"
