#!/usr/bin/env bash
# Usage: scripts/draft-plan.sh <desired-dir> <releases.json>
# Prints "<action> <tag> <id> <version>" sorted by tag; writes nothing.
# releases.json holds one or more JSON arrays of GitHub releases.
# Actions: create keep replace signed published legacy conflict prune.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
desired=$1
releases=$2

# shellcheck source=lib.sh
source "$root/scripts/lib.sh"

wanted=""
for f in "$desired"/*.json; do
	[ -e "$f" ] || continue
	id=$(jq -r .id "$f")
	v=$(jq -r .version "$f")
	tag="$id-v$v"
	wanted+="$tag $(sha256_file "$f") $(jq -r .source_sha256 "$f")"$'\n'
done

want_field() {
	awk -v t="$1" -v c="$2" '$1 == t { print $c; exit }' <<<"$wanted"
}

# tag, draft, signed, build, source-v2; absent trailers are "-", trailers are the last line with the key, "bad" if its value is not 64 hex
rows=$(jq -rs '
	def trailer($k):
		[(.body // "") | split("\n")[] | sub("\r$"; "") | select(startswith($k + ": "))]
		| last // null
		| if . == null then "-" elif test("^" + $k + ": [0-9a-f]{64}$") then .[($k | length) + 2:] else "bad" end;
	[.[][]]
	| .[]
	| select(.tag_name | test("^[A-Za-z0-9._-]+$"))
	| if (.assets | type) != "array" then error("release " + .tag_name + " has no assets array") else . end
	| [.tag_name, (.draft | tostring), ([.assets[].name] | index("plugin.json.maint.sig") != null | tostring), trailer("trinetra-build"), trailer("trinetra-source-v2")]
	| join("\t")
' "$releases") || {
	echo "draft-plan: cannot read releases (missing or non-array assets?)" >&2
	exit 1
}

seen=" "
lines=()
while IFS=$'\t' read -r tag draft signed build source; do
	[ -n "$tag" ] || continue
	split_tag "$tag" || continue
	id=$tag_id
	v=$tag_version
	seen+="$tag "
	wsha=$(want_field "$tag" 2)
	wsrc=$(want_field "$tag" 3)
	if [ "$draft" = true ]; then
		if [ "$signed" = true ]; then
			act=signed
		elif [ -z "$wsha" ]; then
			act=prune
		elif [ "$build" = "$wsha" ]; then
			act=keep
		else
			act=replace
		fi
	elif [ "$source" = - ]; then
		act=legacy
	elif [ -n "$wsrc" ] && [ "$source" != "$wsrc" ]; then
		act=conflict
	else
		act=published
	fi
	lines+=("$act $tag $id $v")
done <<<"$rows"

while read -r tag _; do
	[ -n "$tag" ] || continue
	case "$seen" in *" $tag "*) continue ;; esac
	split_tag "$tag" || continue
	lines+=("create $tag $tag_id $tag_version")
done <<<"$wanted"

if [ "${#lines[@]}" -gt 0 ]; then
	printf '%s\n' "${lines[@]}" | LC_ALL=C sort -s -t' ' -k2,2
fi
