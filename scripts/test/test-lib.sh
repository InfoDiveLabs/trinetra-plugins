#!/usr/bin/env bash
# Usage: scripts/test/test-lib.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT
root=$tmp/root
td=$tmp/td
mkdir -p "$root/plugins/_template" "$root/plugins/net" "$root/plugins/nomanifest" "$td/plugins/core"
echo '{"id":"net","version":"1.2.3"}' >"$root/plugins/net/plugin.json"
echo '{}' >"$root/plugins/_template/plugin.json"
echo '{}' >"$td/plugins/core/plugin.json"
# shellcheck source=../lib.sh
if [ ! -f "$here/../lib.sh" ]; then
	echo "scripts/lib.sh is missing" >&2
	exit 1
fi
source "$here/../lib.sh"

assert_eq community net "$(community_ids)"
stage_sources
assert_eq staged-file net "$(cat "$td/.staged-community")"
test -f "$td/plugins/net/plugin.json"
echo '{"id":"net","version":"1.2.4"}' >"$root/plugins/net/plugin.json"
stage_sources
assert_eq resync 1.2.4 "$(manifest_version "$td/plugins/net/plugin.json")"
assert_eq all net$'\n'core "$(all_ids | sort -r)"
assert_eq version 1.2.4 "$(manifest_version "$root/plugins/net/plugin.json")"

mv "$root/plugins/net" "$tmp/net.gone"
stage_sources
assert_eq deleted core "$(all_ids)"
mv "$tmp/net.gone" "$root/plugins/net"
mkdir -p "$root/plugins/core"
echo '{}' >"$root/plugins/core/plugin.json"
rc=0
err=$(stage_sources 2>&1) || rc=$?
assert_eq clash-rc 1 "$rc"
assert_eq clash-msg 'core: a registry plugin may not use the id of a first-party plugin' "$err"

split_tag net-v2-v1.0.0
assert_eq id1 net-v2 "$tag_id"
assert_eq ver1 1.0.0 "$tag_version"
split_tag uptime-v0.4.1-rc.1
assert_eq id2 uptime "$tag_id"
assert_eq ver2 0.4.1-rc.1 "$tag_version"
rc=0
split_tag index || rc=$?
assert_eq bad1 1 "$rc"
rc=0
split_tag v1.0.0 || rc=$?
assert_eq bad2 1 "$rc"
