#!/usr/bin/env bash
# Usage: scripts/test/test-sweep-apply.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT
export TMPDIR=$tmp/tmpdir
mkdir -p "$TMPDIR"
apply=$here/../sweep-apply.sh
export PATH="$here/bin:$PATH"
export GH_TOKEN=tok
key=SECRETKEYVALUE-0123456789
export TRINETRA_POINTER_SIGNING_KEY=$key
export GITHUB_REPOSITORY=org/repo
export FAKE_LOG=$tmp/log FAKE_STATE=$tmp/state FAKE_ASSETS=$tmp/assets
export FAKE_INDEX=$tmp/index.json
export TRINETRA_DIR=$tmp/trin
mkdir -p "$TRINETRA_DIR/plugins"

ts() { # seconds-ago
	local t=$(($(date +%s) - $1))
	date -u -r "$t" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d "@$t" +%Y-%m-%dT%H:%M:%SZ
}
setup() {
	rm -rf "$FAKE_STATE" "$FAKE_ASSETS" "$FAKE_LOG" "$FAKE_INDEX"
	mkdir -p "$FAKE_STATE" "$FAKE_ASSETS"
	: >"$FAKE_LOG"
	FAKE_FAIL="" FORCE_INDEX="" FAKE_DL_FAIL=""
	export FAKE_FAIL FORCE_INDEX FAKE_DL_FAIL
	unset REINDEX_AFTER_DAYS
}
run() {
	printf '%s' "$1" >"$tmp/plan"
	rc=0
	out=$(bash "$apply" "$tmp/plan" 2>&1) || rc=$?
}
count() { grep -c -- "$1" "$FAKE_LOG" || true; }
index_json() { echo "{}" >"$FAKE_STATE/index.json"; printf '{"issued":"%s","plugins":[]}\n' "$1" >"$FAKE_INDEX"; }
drafts() { local i p=""; for i in "$@"; do p+="publish $i-v1.0.0 $i 1.0.0"$'\n'; done; printf '%s' "$p"; }

setup
index_json "$(ts 100)"
ids=(a b c d e f g h i j k)
for i in "${ids[@]}"; do echo '{"body":"placeholder"}' >"$FAKE_STATE/$i-v1.0.0.json"; done
run "$(drafts "${ids[@]}")"
assert_eq all-rc 0 "$rc"
assert_eq all-undraft 11 "$(count '--draft=false')"
assert_eq all-sign-index 1 "$(count 'registry sign .* -kind index')"
assert_eq all-index-upload 1 "$(count '^release upload index .*index.json ')"
last_undraft=$(grep -n -- '--draft=false' "$FAKE_LOG" | tail -1 | cut -d: -f1)
sign_line=$(grep -n 'registry sign .* -kind index' "$FAKE_LOG" | cut -d: -f1)
upl_line=$(grep -n '^release upload index .*index.json ' "$FAKE_LOG" | cut -d: -f1)
cat_line=$(grep -n '^release upload index .*capabilities.json ' "$FAKE_LOG" | cut -d: -f1)
[ "$last_undraft" -lt "$sign_line" ] && [ "$sign_line" -lt "$upl_line" ] || assert_eq order ok "$last_undraft $sign_line $upl_line"
assert_eq catalog-first 1 "$([ "$cat_line" -lt "$upl_line" ] && echo 1 || echo 0)"
assert_eq archs 3 "$(grep -c '^registry package .*/a-1.0.0-linux-' "$FAKE_LOG")"
assert_eq verify-before-undraft 1 "$(grep -n 'registry index .*example.invalid' "$FAKE_LOG" | head -1 | cut -d: -f1 | xargs -I{} sh -c '[ {} -lt '"$(grep -n -- '--draft=false' "$FAKE_LOG" | head -1 | cut -d: -f1)"' ] && echo 1')"
assert_eq prev-used 1 "$(count 'registry index .*-base-url https://github.com/org/repo/releases/download/{id}-v{version}/ .*-prev .*-revoked ')"
assert_eq key-not-logged 0 "$(grep -c "$key" "$FAKE_LOG" || true)"
case "$out" in *"$key"*) assert_eq key-not-printed no yes ;; esac
assert_eq notrailer-warn 11 "$(grep -c '::warning::.*has no trinetra-build' <<<"$out")"

setup
index_json "$(ts 100)"
FAKE_FAIL=b
run "$(drafts a b c)"
assert_eq fail-rc 1 "$rc"
assert_eq fail-undraft 2 "$(count '--draft=false')"
assert_eq fail-b 0 "$(count 'release edit b-v1.0.0')"
assert_eq fail-index 1 "$(count 'registry sign .* -kind index')"
assert_eq fail-upload 1 "$(count '^release upload index .*index.json ')"
case "$out" in *"::error::b-v1.0.0: not published"*"trinetra-release cosign b-v1.0.0 --force-resign"*) ;; *) assert_eq fail-msg error "$out" ;; esac

setup
index_json "$(ts 100)"
trailers=$'x\n\ntrinetra-build: abc\ntrinetra-source: def'
printf '{"body":%s}\n' "$(jq -Rs . <<<"$trailers")" >"$FAKE_STATE/a-v1.0.0.json"
run "$(drafts a)"
assert_eq trailer-nowarn 0 "$(grep -c 'has no trinetra-build' <<<"$out" || true)"
assert_eq trailer-undraft 1 "$(count '--draft=false')"

setup
index_json "$(ts 100)"
run $'index a-v1.0.0 a 1.0.0\n'
assert_eq idx-rc 0 "$rc"
assert_eq idx-undraft 0 "$(count '--draft=false')"
assert_eq idx-download 1 "$(count '^release download a-v1.0.0 -p a-1.0.0-linux-\*.tgz')"
assert_eq idx-rebuilt 1 "$(count 'registry sign .* -kind index')"

setup
index_json "$(ts 100)"
FAKE_FAIL=a
run $'index a-v1.0.0 a 1.0.0\nindex b-v1.0.0 b 1.0.0\n'
assert_eq idx-bad-rc 1 "$rc"
case "$out" in *"::error::a-v1.0.0: published but its packages do not verify; delete this release"*) ;; *) assert_eq idx-bad-msg error "$out" ;; esac
assert_eq idx-bad-rebuilt 1 "$(count 'registry sign .* -kind index')"

setup
index_json "$(ts 100)"
run ''
assert_eq fresh-rc 0 "$rc"
assert_eq fresh-sign 0 "$(count 'registry sign')"
assert_eq fresh-upload 0 "$(count '^release upload')"

setup
index_json "$(ts 604800)"
run ''
assert_eq stale-rc 0 "$rc"
assert_eq stale-sign 1 "$(count 'registry sign .* -kind index')"
assert_eq stale-nopackages 0 "$(count 'registry index .*-packages')"

setup
index_json "$(ts 604800)"
REINDEX_AFTER_DAYS=8 run ''
assert_eq days-sign 0 "$(count 'registry sign')"

for bad in 'yesterday' '' '2026-13-45T00:00:00Z' '2026-01-01 00:00:00' '1700000000' '2999-01-01T00:00:00Z'; do
	setup
	index_json "$bad"
	run ''
	assert_eq "badissued-rc [$bad]" 0 "$rc"
	assert_eq "badissued-sign [$bad]" 1 "$(count 'registry sign .* -kind index')"
done
setup
echo '{}' >"$FAKE_STATE/index.json"; echo '{"plugins":[]}' >"$FAKE_INDEX"
run ''
assert_eq noissued-sign 1 "$(count 'registry sign .* -kind index')"
setup
echo '{}' >"$FAKE_STATE/index.json"; echo 'junk' >"$FAKE_INDEX"
run ''
assert_eq junkindex-sign 1 "$(count 'registry sign .* -kind index')"

setup
index_json "$(ts 100)"
FORCE_INDEX=1 run ''
assert_eq force-sign 1 "$(count 'registry sign .* -kind index')"

setup
run ''
assert_eq none-rc 0 "$rc"
assert_eq none-sign 0 "$(count 'registry sign')"
case "$out" in *"nothing to index"*) ;; *) assert_eq none-msg msg "$out" ;; esac

setup
run "$(drafts a)"
assert_eq noprev-rc 0 "$rc"
assert_eq noprev-sign 1 "$(count 'registry sign .* -kind index')"
assert_eq noprev-prev 0 "$(count 'registry index .*-prev')"
assert_eq noprev-create 1 "$(count '^release create index ')"

setup
index_json "$(ts 100)"
state=$FAKE_STATE
printf '{}\n' >"$state/index.json"
rm "$FAKE_INDEX"
run "$(drafts a)"
assert_eq indexdl-fail-rc 1 "$rc"
assert_eq indexdl-fail-upload 0 "$(count '^release upload index')"
assert_eq indexdl-fail-sign 0 "$(count 'registry sign')"

setup
index_json "$(ts 100)"
FAKE_FAIL=zzz
FAKE_GH_FAIL="release upload index" run "$(drafts a)"
assert_eq upload-fail-rc 1 "$rc"

setup
index_json "$(ts 100)"
FAKE_GH_FAIL="release upload a-v1.0.0"
export FAKE_GH_FAIL
run "$(drafts a b)"
unset FAKE_GH_FAIL
assert_eq gh-upload-fail-rc 1 "$rc"
assert_eq gh-upload-fail-undraft 1 "$(count '--draft=false')"
assert_eq gh-upload-fail-edit-a 0 "$(count 'release edit a-v1.0.0')"

setup
index_json "$(ts 100)"
run $'bogus a-v1.0.0 a 1.0.0\npublish a-v1.0.0 a 1.0.1\npublish ../x-v1.0.0 ../x 1.0.0\npublish a-v1.0.0;id a 1.0.0\npublish a-v1.0.0 a 1.0.0 extra\nkeep a-v1.0.0 a 1.0.0\n'
assert_eq malformed-rc 1 "$rc"
assert_eq malformed-errors 6 "$(grep -c '^::error::' <<<"$out")"
assert_eq malformed-gh 0 "$(count '^release \(download a-\|upload a-\|edit\)')"

evil() { # name builder
	setup
	index_json "$(ts 100)"
	mkdir -p "$FAKE_ASSETS/a-v1.0.0"
	python3 -I - "$FAKE_ASSETS/a-v1.0.0/a-1.0.0-build.tgz" "$1" <<'PY'
import sys, tarfile, io
out, kind = sys.argv[1:3]
with tarfile.open(out, "w:gz") as t:
    def f(name, data=b"x"):
        i = tarfile.TarInfo(name); i.size = len(data); t.addfile(i, io.BytesIO(data))
    f("plugin.json", b"{}"); f("plugin.json.ci.sig")
    if kind == "dotdot": f("../evil")
    if kind == "abs": f("/tmp/evil-sweep-test")
    if kind == "sym":
        i = tarfile.TarInfo("bin"); i.type = tarfile.SYMTYPE; i.linkname = "/etc"; t.addfile(i)
    if kind == "hard":
        i = tarfile.TarInfo("h"); i.type = tarfile.LNKTYPE; i.linkname = "plugin.json"; t.addfile(i)
    if kind == "fifo":
        i = tarfile.TarInfo("p"); i.type = tarfile.FIFOTYPE; t.addfile(i)
PY
	run "$(drafts a)"
	assert_eq "evil-$1-rc" 1 "$rc"
	assert_eq "evil-$1-undraft" 0 "$(count '--draft=false')"
	assert_eq "evil-$1-package" 0 "$(count '^registry package')"
}
for k in dotdot abs sym hard fifo; do evil "$k"; done
[ ! -e /tmp/evil-sweep-test ] && [ ! -e "$tmp/evil" ] || assert_eq escaped no yes

setup
index_json "$(ts 100)"
FAKE_DL_FAIL=build.tgz
run "$(drafts a b)"
assert_eq dlfail-rc 1 "$rc"
assert_eq dlfail-undraft 0 "$(count '--draft=false')"

setup
setup
FORCE_INDEX=1 run ''
assert_eq force-noprev-sign 0 "$(count 'registry sign')"
assert_eq force-noprev-create 0 "$(count '^release create')"

setup
index_json "$(ts 100)"
rm "$FAKE_STATE/index.json"
FAKE_GH_FAIL="release create index" run "$(drafts a)"
assert_eq bootstrap-fail-rc 1 "$rc"
assert_eq bootstrap-fail-upload 0 "$(count '^release upload index')"

setup
index_json "$(ts 100)"
run "$(drafts a)"
assert_eq withprev-nocreate 0 "$(count '^release create')"

mismatch() { # kind plan
	setup
	index_json "$(ts 100)"
	mkdir -p "$FAKE_ASSETS/a-v1.0.0" "$tmp/mm"
	rm -rf "$tmp/mm"/*
	printf '{"id":"other","version":"1.0.0"}\n' >"$tmp/mm/plugin.json"
	echo sig >"$tmp/mm/plugin.json.ci.sig"
	case "$1" in
	publish) tar -C "$tmp/mm" -czf "$FAKE_ASSETS/a-v1.0.0/a-1.0.0-build.tgz" . ;;
	index) for arch in amd64 arm64 arm; do tar -C "$tmp/mm" -czf "$FAKE_ASSETS/a-v1.0.0/a-1.0.0-linux-$arch.tgz" plugin.json plugin.json.ci.sig; done ;;
	esac
	run "$2"
}
mismatch publish "$(drafts a)"
assert_eq mm-publish-rc 1 "$rc"
assert_eq mm-publish-undraft 0 "$(count '--draft=false')"
assert_eq mm-publish-package 0 "$(count '^registry package')"
mismatch index $'index a-v1.0.0 a 1.0.0\n'
assert_eq mm-index-rc 1 "$rc"
assert_eq mm-index-sign 0 "$(count 'registry sign')"
case "$out" in *"::error::a-v1.0.0: published but a package manifest does not match the tag"*) ;; *) assert_eq mm-index-msg error "$out" ;; esac

setup
index_json "$(ts 100)"
GITHUB_REPOSITORY='a/b;c' run "$(drafts a)"
assert_eq badrepo-rc 1 "$rc"
assert_eq badrepo-upload 0 "$(count '^release upload index')"

setup
index_json "$(ts 100)"
run "$(drafts a)"
sigl=$(grep -n '^release upload index .*/index.json.sig ' "$FAKE_LOG" | cut -d: -f1)
jsl=$(grep -n '^release upload index .*/index.json --clobber' "$FAKE_LOG" | cut -d: -f1)
assert_eq sigfirst 1 "$([ -n "$sigl" ] && [ "$sigl" -lt "$jsl" ] && echo 1 || echo 0)"

setup
index_json "$(ts 100)"
mkdir -p "$TRINETRA_DIR/keepme"
printf '../keepme\n' >"$TRINETRA_DIR/.staged-community"
run "$(drafts a)"
assert_eq stagedid-rc 0 "$rc"
assert_eq stagedid-kept 1 "$([ -d "$TRINETRA_DIR/keepme" ] && echo 1 || echo 0)"
rm -rf "$TRINETRA_DIR/keepme" "$TRINETRA_DIR/.staged-community"

if [ -z "${REAL_TRINETRA_REGISTRY:-}" ]; then
	echo "SKIP: real catalog (set REAL_TRINETRA_REGISTRY)"
else
	real=${REAL_TRINETRA_DIR:-$here/../../.trinetra}
	[ -x "$REAL_TRINETRA_REGISTRY" ] && [ -d "$real/plugins" ] || {
		echo "real catalog: REAL_TRINETRA_REGISTRY is not executable or REAL_TRINETRA_DIR has no plugins" >&2
		exit 1
	}
	real=$(cd "$real" && pwd)
	td=$real
	root=$(cd "$here/../.." && pwd)
	source "$root/scripts/lib.sh"
	stage_sources
	rc=0
	catout=$(cd "$root" && env -u GH_TOKEN "$REAL_TRINETRA_REGISTRY" catalog -dir capabilities -plugins "$real/plugins" -serial 1 -index-serial 1 -lifetime 720h -out "$tmp/cat.json" 2>&1) || rc=$?
	while IFS= read -r id; do [[ $id =~ ^[a-z][a-z0-9-]*$ ]] && rm -rf "${real:?}/plugins/$id"; done <"$real/.staged-community"
	rm -f "$real/.staged-community"
	[ "$rc" = 0 ] || echo "$catout" >&2
	assert_eq real-catalog 0 "$rc"
	assert_eq real-catalog-out 1 "$([ -s "$tmp/cat.json" ] && echo 1 || echo 0)"
	echo "ran: real catalog ok ($REAL_TRINETRA_REGISTRY)"
fi

setup
index_json "$(ts 100)"
run $'publish uptime-v1.0.0 uptime 1.0.0\nindex uptime-v1.0.1 uptime 1.0.1\n'
assert_eq contracts-rc 0 "$rc"
assert_eq contracts-undraft 1 "$(count '--draft=false')"
assert_eq contracts-packages 3 "$(count '^registry package .*uptime-1.0.0-linux-')"
assert_eq contracts-index-sign 1 "$(count 'registry sign .* -kind index')"
