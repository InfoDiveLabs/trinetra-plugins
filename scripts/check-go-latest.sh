#!/usr/bin/env bash
# Usage: curl -fsSL 'https://go.dev/dl/?mode=json' | scripts/check-go-latest.sh
# Fails when .go-version is not the newest stable Go release.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
file=${GO_VERSION_FILE:-$root/.go-version}

latest=$(jq -r '[.[] | select(.stable) | .version | ltrimstr("go")] | map(select(test("^[0-9]+\\.[0-9]+\\.[0-9]+$"))) | sort_by(split(".") | map(tonumber)) | last // empty')
if [ -z "$latest" ]; then
	echo "no stable Go release in the feed" >&2
	exit 1
fi
have=$(tr -d '[:space:]' <"$file")
if [ "$have" != "$latest" ]; then
	echo ".go-version is $have; newest stable Go is $latest" >&2
	exit 1
fi
echo "go $have is current"
