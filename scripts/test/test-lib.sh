#!/usr/bin/env bash
# Usage: scripts/test/test-lib.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT
root=$tmp/root
mkdir -p "$root/plugins/_template" "$root/plugins/net" "$root/plugins/nomanifest"
echo '{"id":"net","version":"1.2.3"}' >"$root/plugins/net/plugin.json"
echo '{}' >"$root/plugins/_template/plugin.json"
echo readme >"$root/plugins/README.md"
# shellcheck source=../lib.sh
if [ ! -f "$here/../lib.sh" ]; then
	echo "scripts/lib.sh is missing" >&2
	exit 1
fi
source "$here/../lib.sh"

assert_eq plugin-ids net "$(plugin_ids)"
mkdir -p "$root/plugins/gpu"
echo '{}' >"$root/plugins/gpu/plugin.json"
assert_eq plugin-ids-two gpu$'\n'net "$(plugin_ids)"
echo '{"id":"net","version":"1.2.4"}' >"$root/plugins/net/plugin.json"
assert_eq version 1.2.4 "$(manifest_version "$root/plugins/net/plugin.json")"

export FAKE_LOG=$tmp/log
: >"$FAKE_LOG"
TRINETRA_PLUGIN_BIN=$here/bin/trinetra-plugin tp check --out x
assert_eq tp-bin 'tp check --out x' "$(cat "$FAKE_LOG")"
: >"$FAKE_LOG"
mkdir -p "$tmp/want" "$tmp/b/net"
echo '{"id":"net"}' >"$tmp/want/net.json"
(cd / && TRINETRA_PLUGIN_BIN=$here/bin/trinetra-plugin build_plugin net "$tmp/want" "$tmp/b")
assert_eq build-plugin-tp "tp check --build-only --out $tmp/b net" "$(cat "$FAKE_LOG")"
assert_eq build-plugin-info '{"id":"net"}' "$(cat "$tmp/b/net/build-info.json")"
rm "$tmp/b/net/build-info.json"
rc=0
(cd / && FAKE_TP_RC=1 TRINETRA_PLUGIN_BIN=$here/bin/trinetra-plugin build_plugin net "$tmp/want" "$tmp/b") || rc=$?
assert_eq build-plugin-fail-rc 1 "$rc"
assert_eq build-plugin-fail-noinfo 1 "$([ ! -e "$tmp/b/net/build-info.json" ] && echo 1)"
unset TRINETRA_PLUGIN_BIN
for bad in $'v0.1.0\n\n' 'v0.1' 'v0.1.0-rc.1' '$(touch pwned)' 'v01.0.0' $'v0.1.0\nv0.2.0' ''; do
	printf '%s\n' "$bad" >"$root/.sdk-tool-version"
	rc=0
	err=$(tp version 2>&1) || rc=$?
	assert_eq "pin-rc-$bad" 1 "$rc"
	assert_eq "pin-msg-$bad" '.sdk-tool-version is not a vX.Y.Z version' "$err"
done
printf 'v0.1.0' >"$root/.sdk-tool-version"
rc=0
tp version >/dev/null 2>&1 || rc=$?
assert_eq pin-nonl 1 "$rc"
test ! -e pwned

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
