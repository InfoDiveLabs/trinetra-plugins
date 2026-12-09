#!/usr/bin/env bash
# Usage: scripts/sweep-plan.sh <releases.json> <index.json | ->
# Prints "<action> <tag> <id> <version>" sorted by tag; writes nothing.
# releases.json holds one or more JSON arrays of GitHub releases; "-" lists every published release as unindexed.
# Actions: publish (co-signed draft), index (published release missing from the index).
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
releases=$1
index=$2

# shellcheck source=lib.sh
source "$root/scripts/lib.sh"

indexed=""
if [ "$index" != - ]; then
	indexed=$(jq -r '
		if (.plugins | type) != "array" then error("plugins is not an array") else . end
		| .plugins[]
		| if (.id | type) != "string" or (.versions | type) != "array" then error("malformed plugin entry") else . end
		| .id as $id
		| .versions[]
		| if (.version | type) != "string" then error("malformed version entry") else . end
		| $id + " " + .version
	' "$index") || {
		echo "sweep-plan: cannot read the index (plugins must be an array)" >&2
		exit 1
	}
fi

rows=$(jq -rs '
	[.[][]]
	| .[]
	| select(.tag_name | test("^[A-Za-z0-9._-]+$"))
	| if (.assets | type) != "array" then error("release " + .tag_name + " has no assets array") else . end
	| [.tag_name, (.draft | tostring), ([.assets[].name | select(type == "string" and test("^[A-Za-z0-9._-]+$"))] | join(" "))]
	| join("\t")
' "$releases") || {
	echo "sweep-plan: cannot read releases (missing or non-array assets?)" >&2
	exit 1
}

lines=()
while IFS=$'\t' read -r tag draft assets; do
	[ -n "$tag" ] || continue
	split_tag "$tag" || continue
	id=$tag_id
	v=$tag_version
	assets=" $assets "
	if [ "$draft" = true ]; then
		case "$assets" in
		*" $id-$v-build.tgz "*)
			case "$assets" in
			*" plugin.json.maint.sig "*) lines+=("publish $tag $id $v") ;;
			esac
			;;
		esac
	else
		case "$assets" in
		*" $id-$v-linux-"*".tgz "*)
			if ! grep -Fxq -- "$id $v" <<<"$indexed"; then
				lines+=("index $tag $id $v")
			fi
			;;
		esac
	fi
done <<<"$rows"

if [ "${#lines[@]}" -gt 0 ]; then
	printf '%s\n' "${lines[@]}" | LC_ALL=C sort -s -t' ' -k2,2
fi
