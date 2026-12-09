#!/usr/bin/env bash
# Usage: scripts/sweep-apply.sh <plan-file>
# Env:   GH_TOKEN, TRINETRA_POINTER_SIGNING_KEY, GITHUB_REPOSITORY, FORCE_INDEX (1 or empty), REINDEX_AFTER_DAYS (default 6),
#        TRINETRA_DIR (Trinetra checkout holding the first-party plugins; default .trinetra)
# Applies sweep-plan.sh lines: publishes co-signed drafts, verifies unindexed releases, then rebuilds and re-signs the index.
# Plan lines and downloaded archives are untrusted. Exits 1 if any release failed; an index-step failure exits at once.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
plan=$1

# shellcheck source=lib.sh
source "$root/scripts/lib.sh"

td=$(cd "${TRINETRA_DIR:-$root/.trinetra}" && pwd)
umask 077
work=$(mktemp -d)
cleanup() {
	local id
	if [ -f "$td/.staged-community" ]; then
		while IFS= read -r id; do
			if [[ $id =~ ^[a-z][a-z0-9-]*$ ]]; then
				rm -rf "${td:?}/plugins/$id"
			elif [ -n "$id" ]; then
				echo "::warning::ignoring an invalid staged plugin id" >&2
			fi
		done <"$td/.staged-community"
		rm -f "$td/.staged-community"
	fi
	rm -rf "$work"
}
trap cleanup EXIT
keyfile=$work/pointer.key
if [ -n "${TRINETRA_POINTER_SIGNING_KEY:-}" ]; then
	printf '%s\n' "$TRINETRA_POINTER_SIGNING_KEY" >"$keyfile"
fi
unset TRINETRA_POINTER_SIGNING_KEY

repo=${GITHUB_REPOSITORY:-}
days=${REINDEX_AFTER_DAYS:-6}
[[ $days =~ ^[0-9]{1,4}$ ]] || days=6
new=$work/new
mkdir -p "$new" "$work/pk" "$work/dl"

failed=0
fail() {
	echo "::error::$1"
	failed=1
}
reg() { env -u GH_TOKEN trinetra-registry "$@"; }

line_re='^(publish|index) ([A-Za-z0-9._-]+) ([a-z][a-z0-9-]*) ([A-Za-z0-9._-]+)$'
name_re='^(\./?|(\./)?[A-Za-z0-9._@-]+(/[A-Za-z0-9._@-]+)*/?)$'

# check_listing <tgz>: only regular files and directories, no absolute or .. paths.
check_listing() {
	local tgz=$1 names types t n
	names=$(tar -tzf "$tgz" 2>/dev/null) || return 1
	types=$(tar -tvzf "$tgz" 2>/dev/null | cut -c1) || return 1
	[ "$(wc -l <<<"$names")" = "$(wc -l <<<"$types")" ] || return 1
	while IFS= read -r n; do
		[[ $n =~ $name_re ]] || return 1
		case "/$n/" in */../*) return 1 ;; esac
	done <<<"$names"
	while IFS= read -r t; do
		case "$t" in - | d) ;; *) return 1 ;; esac
	done <<<"$types"
}

# manifest_matches <manifest> <id> <version>
manifest_matches() {
	[ "$(jq -r '(.id // "") + " " + (.version // "")' "$1" 2>/dev/null || true)" = "$2 $3" ]
}

# safe_extract <tgz> <dest>: extracts after check_listing.
safe_extract() {
	local tgz=$1 dest=$2
	check_listing "$tgz" || return 1
	tar -xzf "$tgz" -C "$dest" --no-same-owner 2>/dev/null || return 1
	if [ -n "$(find "$dest" \( ! -type f ! -type d -o -type f -links +1 -o -name '*
*' \) -print -quit)" ]; then
		return 1
	fi
}

# publish_one <tag> <id> <version>: returns 1 with $reason set when the draft must stay a draft.
publish_one() {
	local tag=$1 id=$2 v=$3 dl b pk body
	reason=""
	dl=$(mktemp -d "$work/dl/XXXXXX")
	b=$dl/b
	pk=$work/pk/$id-$v
	mkdir -p "$b" "$pk"
	if ! gh release download "$tag" -p "$id-$v-build.tgz" -p plugin.json.maint.sig -D "$dl"; then
		reason="download failed"
		return 1
	fi
	if [ ! -f "$dl/$id-$v-build.tgz" ] || [ ! -f "$dl/plugin.json.maint.sig" ]; then
		reason="the build or the maintainer signature is missing"
		return 1
	fi
	if ! safe_extract "$dl/$id-$v-build.tgz" "$b"; then
		reason="the build archive is not a plain set of files"
		return 1
	fi
	if ! manifest_matches "$b/plugin.json" "$id" "$v"; then
		reason="the manifest id or version does not match the tag"
		return 1
	fi
	rm -f "$b/plugin.json.maint.sig"
	cp "$dl/plugin.json.maint.sig" "$b/plugin.json.maint.sig"
	local arch
	for arch in amd64 arm64 arm; do
		if ! reg package -dir "$b" -os linux -arch "$arch" -out "$pk/$id-$v-linux-$arch.tgz"; then
			reason="packaging $arch failed"
			return 1
		fi
	done
	if ! reg index -packages "$pk" -base-url "https://example.invalid/" -serial 1 -lifetime 1d -out "$work/check.json"; then
		reason="the packages do not verify"
		return 1
	fi
	if body=$(gh release view "$tag" --json body 2>/dev/null | jq -r '.body // ""' 2>/dev/null); then
		if ! grep -q '^trinetra-build: ' <<<"$body" || ! grep -q '^trinetra-source: ' <<<"$body"; then
			echo "::warning::$tag: the release has no trinetra-build/trinetra-source trailers and will plan as legacy"
		fi
	fi
	if ! gh release upload "$tag" "$pk"/*.tgz --clobber; then
		reason="uploading the packages failed"
		return 1
	fi
	if ! gh release edit "$tag" --draft=false; then
		reason="publishing the draft failed"
		return 1
	fi
	if ! mv "$pk"/*.tgz "$new"/; then
		fail "$tag: published but not staged for the index; the next run will index it"
	fi
}

# index_one <tag> <id> <version>: collects a published release's packages for the index.
index_one() {
	local tag=$1 id=$2 v=$3 dl
	dl=$(mktemp -d "$work/dl/XXXXXX")
	if ! gh release download "$tag" -p "$id-$v-linux-*.tgz" -D "$dl" ||
		[ -z "$(find "$dl" -type f -name "$id-$v-linux-*.tgz" -print -quit)" ] ||
		[ -n "$(find "$dl" \( ! -type f -o -links +1 \) -not -path "$dl" -print -quit)" ] ||
		! reg index -packages "$dl" -base-url "https://example.invalid/" -serial 1 -lifetime 1d -out "$work/check.json"; then
		fail "$tag: published but its packages do not verify; delete this release"
		return 0
	fi
	local f
	for f in "$dl"/*.tgz; do
		if ! check_listing "$f" || ! tar -xzOf "$f" plugin.json >"$dl/m.json" 2>/dev/null || ! manifest_matches "$dl/m.json" "$id" "$v"; then
			fail "$tag: published but a package manifest does not match the tag; delete this release"
			return 0
		fi
	done
	mv "$dl"/*.tgz "$new"/
}

n=0
while IFS= read -r line || [ -n "$line" ]; do
	n=$((n + 1))
	[ -n "$line" ] || continue
	if ! [[ $line =~ $line_re ]]; then
		fail "plan line $n is malformed"
		continue
	fi
	action=${BASH_REMATCH[1]}
	tag=${BASH_REMATCH[2]}
	id=${BASH_REMATCH[3]}
	v=${BASH_REMATCH[4]}
	if ! split_tag "$tag" || [ "$tag_id" != "$id" ] || [ "$tag_version" != "$v" ]; then
		fail "plan line $n: the tag does not match the plugin and version"
		continue
	fi
	case "$action" in
	publish)
		if ! publish_one "$tag" "$id" "$v"; then
			fail "$tag: not published: $reason. If the draft was rebuilt after signing: trinetra-release cosign $tag --force-resign"
		fi
		;;
	index) index_one "$tag" "$id" "$v" ;;
	esac
done <"$plan"

# issued_age <index.json>: prints the age in seconds, or fails when issued is not a strict RFC 3339 timestamp.
issued_age() {
	jq -er --argjson now "$(date +%s)" '
		.issued
		| if type != "string" or (test("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\\.[0-9]+)?(Z|[+-][0-9]{2}:[0-9]{2})$") | not) then error("bad")
		  else capture("^(?<base>[^.Zz+-]*(-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}))(\\.[0-9]+)?(?<z>Z|[+-][0-9]{2}:[0-9]{2})$") as $c
		  | ($c.base | strptime("%Y-%m-%dT%H:%M:%S") | mktime) as $t
		  | (if $c.z == "Z" then 0 else ((($c.z[1:3] | tonumber) * 3600 + ($c.z[4:6] | tonumber) * 60) * (if $c.z[0:1] == "-" then -1 else 1 end)) end) as $off
		  | $now - ($t - $off) end
	' "$1" 2>/dev/null
}

prev=""
if err=$(gh release view index 2>&1 >/dev/null); then
	mkdir -p "$work/prev"
	if ! gh release download index -p index.json -D "$work/prev" || [ ! -s "$work/prev/index.json" ]; then
		echo "::error::cannot download the current index; leaving it in place. re-upload the previous index.json and index.json.sig to release index, or delete release index so the next run bootstraps"
		exit 1
	fi
	prev=$work/prev/index.json
elif [[ $err != *"release not found"* ]]; then
	echo "::error::cannot read the index release; leaving it in place"
	exit 1
fi

[[ $repo =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]] || {
	echo "::error::GITHUB_REPOSITORY is not owner/name"
	exit 1
}
have_new=0
[ -z "$(find "$new" -type f -print -quit)" ] || have_new=1
rebuild=0
if [ -z "$prev" ] && [ "$have_new" = 0 ]; then
	rebuild=0
elif [ "$have_new" = 1 ] || [ "${FORCE_INDEX:-}" = 1 ]; then
	rebuild=1
elif [ -n "$prev" ]; then
	age=""
	if age=$(issued_age "$prev") && [[ $age =~ ^-?[0-9]+$ ]] && [ "$age" -ge -86400 ] && [ "$age" -le $((days * 86400)) ]; then
		rebuild=0
	else
		rebuild=1
	fi
fi
if [ "$rebuild" = 0 ]; then
	echo "nothing to index"
	exit "$failed"
fi

if [ ! -s "$keyfile" ]; then
	echo "::error::no signing key available"
	exit 1
fi
serial=$(date +%s)
args=(-base-url "https://github.com/$repo/releases/download/{id}-v{version}/" -serial "$serial" -lifetime 21d)
[ "$have_new" = 0 ] || args+=(-packages "$new")
[ -z "$prev" ] || args+=(-prev "$prev")
reg index "${args[@]}" -revoked "$root/revoked.json" -out "$work/index.json"
reg sign -key "$keyfile" -kind index -in "$work/index.json" -out "$work/index.json.sig"
stage_sources
reg catalog -dir "$root/capabilities" -plugins "$td/plugins" -serial "$serial" -index-serial "$serial" -lifetime 720h -out "$work/capabilities.json"
reg sign -key "$keyfile" -kind capabilities -in "$work/capabilities.json" -out "$work/capabilities.json.sig"
if [ -z "$prev" ] && ! gh release create index --title index --notes "Signed plugin index"; then
	echo "::error::cannot create the index release; it may already exist, so the index was not replaced"
	exit 1
fi
gh release upload index "$work/capabilities.json.sig" --clobber
gh release upload index "$work/capabilities.json" --clobber
gh release upload index "$work/index.json.sig" --clobber
gh release upload index "$work/index.json" --clobber

exit "$failed"
