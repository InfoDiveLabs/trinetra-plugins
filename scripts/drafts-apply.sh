#!/usr/bin/env bash
# Usage: scripts/drafts-apply.sh <plan-file> <build-dir> <desired-dir>
# Env:   GH_TOKEN, TRINETRA_CI_SIGNING_KEY
# Applies draft-plan.sh lines: create, replace and prune CI-signed drafts. Plan lines are untrusted and re-validated.
# Exits 1 if any line was malformed, conflicted or a command failed; every line is still processed.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
plan=$1
build=$2
desired=$3

# shellcheck source=lib.sh
source "$root/scripts/lib.sh"

umask 077
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
keyfile=$work/ci.key
if [ -n "${TRINETRA_CI_SIGNING_KEY:-}" ]; then
	printf '%s\n' "$TRINETRA_CI_SIGNING_KEY" >"$keyfile"
fi
unset TRINETRA_CI_SIGNING_KEY

failed=0
fail() {
	echo "::error::$1"
	failed=1
}

line_re='^(create|replace|prune|conflict|keep|signed|published|legacy) ([A-Za-z0-9._-]+) ([a-z][a-z0-9-]*) ([A-Za-z0-9._-]+)$'

# recheck <tag>: returns 0 when the release is an unsigned draft, 2 when it should be skipped, 1 on any doubt.
recheck() {
	local tag=$1 view state
	if ! view=$(gh release view "$tag" --json isDraft,assets 2>/dev/null); then
		fail "$tag: cannot read the release; leaving it unchanged"
		return 1
	fi
	if ! state=$(jq -r '
		if (.isDraft | type) == "boolean" and (.assets | type) == "array"
			and ([.assets[] | type == "object" and (.name | type) == "string"] | all)
		then
			if (.isDraft | not) then "published"
			elif ([.assets[].name] | index("plugin.json.maint.sig")) != null then "signed"
			else "unsigned" end
		else error("unexpected release data") end
	' <<<"$view" 2>/dev/null); then
		state=""
	fi
	case "$state" in
	unsigned) return 0 ;;
	signed | published)
		echo "::notice::$tag is $state; skipping"
		return 2
		;;
	*)
		fail "$tag: unexpected release data; leaving it unchanged"
		return 1
		;;
	esac
}

# prepare <id> <version>: validates and signs the build, sets tgz; returns 0 ready, 2 skipped, 1 failed.
prepare() {
	local id=$1 v=$2 d="$build/$1" mv
	if [ ! -f "$d/plugin.json" ]; then
		echo "::warning::$id: no build found; skipping"
		return 2
	fi
	mv=$(jq -r '(.id // "") + " " + (.version // "")' "$d/plugin.json" 2>/dev/null || true)
	if [ "$mv" != "$id $v" ]; then
		echo "::warning::$id: built id or version differs from the plan ($v); skipping"
		return 2
	fi
	if [ ! -f "$d/build-info.json" ] || [ ! -f "$desired/$id.json" ] || ! cmp -s "$d/build-info.json" "$desired/$id.json"; then
		echo "::warning::$id: build-info.json does not match the wanted file; skipping"
		return 2
	fi
	if [ -n "$(find "$d" \( ! -type f ! -type d -o -type f -links +1 \) -print -quit)" ]; then
		fail "$id: the build directory holds symlinks, hardlinks or special files"
		return 1
	fi
	if [ ! -s "$keyfile" ]; then
		fail "$id: no signing key available"
		return 1
	fi
	if ! env -u GH_TOKEN trinetra-registry sign -key "$keyfile" -kind manifest -in "$d/plugin.json" -out "$d/plugin.json.ci.sig"; then
		fail "$id: signing failed"
		return 1
	fi
	tgz="$work/$id-$v-build.tgz"
	if ! tar -C "$d" -czf "$tgz" .; then
		fail "$id: could not pack the build"
		return 1
	fi
	notes="$work/notes-$id.txt"
	stub="$work/stub-$id.txt"
	printf 'Plugin %s %s, CI-signed. Awaiting maintainer co-sign: trinetra-release cosign %s\n' "$id" "$v" "$id-v$v" >"$stub"
	printf 'Plugin %s %s, CI-signed. Awaiting maintainer co-sign: trinetra-release cosign %s\n\ntrinetra-build: %s\ntrinetra-source: %s\n' \
		"$id" "$v" "$id-v$v" "$(sha256_file "$desired/$id.json")" "$(jq -r .source_sha256 "$desired/$id.json")" >"$notes"
	return 0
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
	tgz="" notes="" stub=""
	case "$action" in
	create)
		rc=0
		prepare "$id" "$v" || rc=$?
		[ "$rc" = 0 ] || continue
		if gh release create "$tag" --draft --title "$tag" --notes-file "$stub" &&
			gh release upload "$tag" "$tgz" "$build/$id/build-info.json" &&
			gh release edit "$tag" --notes-file "$notes"; then
			echo "created draft $tag"
		else
			fail "$tag: creating the draft failed"
		fi
		;;
	replace)
		prepare "$id" "$v" || continue
		rc=0
		recheck "$tag" || rc=$?
		[ "$rc" = 0 ] || continue
		if gh release upload "$tag" "$tgz" "$build/$id/build-info.json" --clobber &&
			gh release edit "$tag" --notes-file "$notes"; then
			echo "refreshed draft $tag"
		else
			fail "$tag: refreshing the draft failed"
		fi
		;;
	prune)
		rc=0
		recheck "$tag" || rc=$?
		[ "$rc" = 0 ] || continue
		if gh release delete "$tag" --yes; then
			echo "deleted stale draft $tag"
		else
			fail "$tag: deleting the draft failed"
		fi
		;;
	conflict)
		if [ "$(jq -r '.origin // ""' "$desired/$id.json" 2>/dev/null || true)" = registry ]; then
			fail "$id $v is published with different source; bump the version in plugins/$id/plugin.json"
		else
			fail "$id $v is published with different source; bump the version in Trinetra (scripts/bump-plugins.sh $id)"
		fi
		;;
	legacy)
		echo "::notice::$tag was published before source tracking; nothing to do"
		;;
	keep | signed | published) ;;
	esac
done <"$plan"

exit "$failed"
