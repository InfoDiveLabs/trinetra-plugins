#!/usr/bin/env bash
# Usage: scripts/test/test-drafts-apply.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT
export TMPDIR=$tmp/tmpdir
mkdir -p "$TMPDIR"
apply=$here/../drafts-apply.sh
export PATH="$here/bin:$PATH"
export GH_TOKEN=tok
key=SECRETKEYVALUE-0123456789
export TRINETRA_CI_SIGNING_KEY=$key
S1=$(printf 'a%.0s' {1..64})
export FAKE_LOG=$tmp/log FAKE_STATE=$tmp/state
mkdir -p "$FAKE_STATE"

setup() {
	rm -rf "$tmp/build" "$tmp/want" "$FAKE_STATE" "$FAKE_LOG" "$FAKE_LOG.notes"
	mkdir -p "$tmp/build" "$tmp/want" "$FAKE_STATE"
	: >"$FAKE_LOG"
	FAKE_FAIL=""
	export FAKE_FAIL
	local id
	for id in "$@"; do
		mkdir -p "$tmp/build/$id/bin"
		printf '{"id":"%s","version":"1.0.0"}\n' "$id" >"$tmp/build/$id/plugin.json"
		echo bin >"$tmp/build/$id/bin/x"
		jq -nS --arg id "$id" --arg s "$S1" '{id:$id,version:"1.0.0",source_sha256:$s}' >"$tmp/want/$id.json"
		cp "$tmp/want/$id.json" "$tmp/build/$id/build-info.json"
	done
}
run() { # plan-text; sets rc and out
	printf '%s' "$1" >"$tmp/plan"
	rc=0
	out=$(bash "$apply" "$tmp/plan" "$tmp/build" "$tmp/want" 2>&1) || rc=$?
}
log() { cat "$FAKE_LOG"; }
count() { grep -c -- "$1" "$FAKE_LOG" || true; }
state() { printf '%s\n' "$2" >"$FAKE_STATE/$1.json"; }

setup net
run $'create net-v1.0.0 net 1.0.0\n'
assert_eq create-rc 0 "$rc"
assert_eq create-order 'registry|release create|release upload|release edit' "$(grep -o '^registry\|^release create\|^release upload\|^release edit' "$FAKE_LOG" | paste -sd'|' -)"
assert_eq create-cmd 1 "$(grep -c -- '^release create net-v1.0.0 --draft --title net-v1.0.0 --notes-file ' "$FAKE_LOG")"
assert_eq sign-cmd 1 "$(grep -c -- 'registry sign -key .* -kind manifest -in .*/net/plugin.json -out .*/net/plugin.json.ci.sig' "$FAKE_LOG")"
assert_eq upload-cmd 1 "$(grep -c -- '^release upload net-v1.0.0 .*net-1.0.0-build.tgz .*build-info.json$' "$FAKE_LOG")"
want_sha=$(shasum -a 256 "$tmp/want/net.json" | cut -d' ' -f1)
stub_note="Plugin net 1.0.0, CI-signed. Awaiting maintainer co-sign: trinetra-release cosign net-v1.0.0"
assert_eq notes "$stub_note
$stub_note

trinetra-build: $want_sha
trinetra-source: $S1" "$(cat "$FAKE_LOG.notes")"

setup net
state net-v1.0.0 '{"isDraft":true,"assets":[{"name":"net-1.0.0-build.tgz"}]}'
run $'replace net-v1.0.0 net 1.0.0\n'
assert_eq replace-rc 0 "$rc"
assert_eq replace-create 0 "$(count 'release create')"
assert_eq replace-delete 0 "$(count 'release delete')"
assert_eq replace-order 'release view|release upload|release edit' "$(grep -o '^release [a-z]*' "$FAKE_LOG" | paste -sd'|' -)"
assert_eq clobber 1 "$(grep -c -- '^release upload net-v1.0.0 .* --clobber$' "$FAKE_LOG")"

setup net
state net-v1.0.0 '{"isDraft":true,"assets":[{"name":"plugin.json.maint.sig"}]}'
run $'replace net-v1.0.0 net 1.0.0\nprune net-v1.0.0 net 1.0.0\n'
assert_eq signed-rc 0 "$rc"
assert_eq signed-writes 0 "$(grep -c '^release \(upload\|edit\|delete\|create\)' "$FAKE_LOG" || true)"

setup net
state net-v1.0.0 '{"isDraft":false,"assets":[]}'
run $'replace net-v1.0.0 net 1.0.0\nprune net-v1.0.0 net 1.0.0\n'
assert_eq published-rc 0 "$rc"
assert_eq published-writes 0 "$(grep -c '^release \(upload\|edit\|delete\|create\)' "$FAKE_LOG" || true)"

setup net
state net-v0.9.0 '{"isDraft":true,"assets":[]}'
run $'prune net-v0.9.0 net 0.9.0\n'
assert_eq prune-rc 0 "$rc"
assert_eq prune-delete 'release delete net-v0.9.0 --yes' "$(grep '^release delete' "$FAKE_LOG")"

setup net
run $'prune net-v0.9.0 net 0.9.0\nreplace net-v1.0.0 net 1.0.0\n'
assert_eq view-fails-rc 1 "$rc"
assert_eq view-fails-writes 0 "$(grep -c '^release \(upload\|edit\|delete\|create\)' "$FAKE_LOG" || true)"
case "$out" in *::error::*) ;; *) assert_eq view-fails-msg error "$out" ;; esac
state net-v0.9.0 '{"isDraft":true}'
run $'prune net-v0.9.0 net 0.9.0\n'
assert_eq no-assets-rc 1 "$rc"
assert_eq no-assets-delete 0 "$(count 'release delete')"
state net-v0.9.0 'not json'
run $'prune net-v0.9.0 net 0.9.0\n'
assert_eq junk-rc 1 "$rc"
assert_eq junk-delete 0 "$(count 'release delete')"

setup net
run $'keep net-v1.0.0 net 1.0.0\nsigned net-v1.0.0 net 1.0.0\npublished net-v1.0.0 net 1.0.0\nlegacy net-v1.0.0 net 1.0.0\n'
assert_eq noop-rc 0 "$rc"
assert_eq noop-log '' "$(log)"
case "$out" in *::notice::*) ;; *) assert_eq legacy-notice notice "$out" ;; esac

setup net core
run $'conflict core-v1.0.0 core 1.0.0\ncreate net-v1.0.0 net 1.0.0\n'
assert_eq conflict-rc 1 "$rc"
assert_eq conflict-create 1 "$(count 'release create net-v1.0.0')"
case "$out" in *"::error::core 1.0.0 is published with different source; bump the version in Trinetra (scripts/bump-plugins.sh core)"*) ;; *) assert_eq conflict-msg error "$out" ;; esac

setup net
rm "$tmp/build/net/plugin.json"
run $'create net-v1.0.0 net 1.0.0\n'
assert_eq nomanifest-rc 0 "$rc"
assert_eq nomanifest-log '' "$(log)"
setup net
printf '{"id":"net","version":"2.0.0"}\n' >"$tmp/build/net/plugin.json"
run $'create net-v1.0.0 net 1.0.0\n'
assert_eq version-log '' "$(log)"
setup net
echo '{}' >"$tmp/build/net/build-info.json"
run $'create net-v1.0.0 net 1.0.0\n'
assert_eq buildinfo-log '' "$(log)"
case "$out" in *::warning::*) ;; *) assert_eq warning warning "$out" ;; esac

setup net
run $'bogus net-v1.0.0 net 1.0.0\ncreate net-v1.0.0 net 1.0.1\ncreate net-v1.0.0 other 1.0.0\ncreate ../x-v1.0.0 ../x 1.0.0\ncreate net-v1.0.0 net 1.0.0 extra\ncreate net-v1.0.0;id net 1.0.0\n'
assert_eq malformed-rc 1 "$rc"
assert_eq malformed-log '' "$(log)"
assert_eq malformed-errors 6 "$(grep -c '^::error::' <<<"$out")"

setup net
ln -s /etc/passwd "$tmp/build/net/link"
run $'create net-v1.0.0 net 1.0.0\n'
assert_eq symlink-rc 1 "$rc"
assert_eq symlink-log '' "$(log)"

setup net core
FAKE_FAIL=net
run $'create net-v1.0.0 net 1.0.0\ncreate core-v1.0.0 core 1.0.0\n'
assert_eq signfail-rc 1 "$rc"
assert_eq signfail-created 'release create core-v1.0.0 --draft --title core-v1.0.0 --notes-file' "$(grep -o '^release create.*--notes-file' "$FAKE_LOG")"

FAKE_GH_FAIL="release upload"
export FAKE_GH_FAIL
setup net
run $'create net-v1.0.0 net 1.0.0\n'
unset FAKE_GH_FAIL
assert_eq upload-fail-rc 1 "$rc"
assert_eq upload-fail-edit 0 "$(count 'release edit')"
assert_eq upload-fail-create 1 "$(count 'release create')"

for assets in '[{"name":"plugin.json.maint.sig"},1]' '[1]' '[{"label":"x"}]'; do
	setup net
	state net-v1.0.0 "{\"isDraft\":true,\"assets\":$assets}"
	run $'replace net-v1.0.0 net 1.0.0\nprune net-v1.0.0 net 1.0.0\n'
	assert_eq "badassets-rc $assets" 1 "$rc"
	assert_eq "badassets-writes $assets" 0 "$(grep -c '^release \(upload\|edit\|delete\|create\)' "$FAKE_LOG" || true)"
done

setup net
printf '{"id":"other","version":"1.0.0"}\n' >"$tmp/build/net/plugin.json"
run $'create net-v1.0.0 net 1.0.0\n'
assert_eq id-mismatch-log '' "$(log)"
setup net
ln "$tmp/build/net/bin/x" "$tmp/build/net/hard"
run $'create net-v1.0.0 net 1.0.0\n'
assert_eq hardlink-rc 1 "$rc"
assert_eq hardlink-log '' "$(log)"

setup net
state net-v1.0.0 '{"isDraft":true,"assets":[]}'
FAKE_FAIL=net
run $'replace net-v1.0.0 net 1.0.0\n'
assert_eq sign-before-recheck 0 "$(count 'release view')"

assert_eq key-leak '' "$(grep -rl -- "$key" "$TMPDIR" "$tmp" 2>/dev/null || true)"
assert_eq tmp-clean '' "$(ls -A "$TMPDIR")"

setup net
jq '. + {origin:"registry"}' "$tmp/want/net.json" >"$tmp/want/net.json.new"
mv "$tmp/want/net.json.new" "$tmp/want/net.json"
run $'conflict net-v1.0.0 net 1.0.0\n'
assert_eq conflict-registry-rc 1 "$rc"
case "$out" in *"::error::net 1.0.0 is published with different source; bump the version in plugins/net/plugin.json"*) ;; *) assert_eq conflict-registry-msg error "$out" ;; esac
