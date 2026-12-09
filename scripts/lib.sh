#!/usr/bin/env bash
# Usage: source scripts/lib.sh   (expects root and td to be set)
# Helpers shared by the build scripts.

version_re='(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[A-Za-z]+\.(0|[1-9][0-9]*))?'

community_ids() {
	local d id
	for d in "$root"/plugins/*/; do
		id=$(basename "$d")
		case "$id" in _*) continue ;; esac
		[ -f "$d/plugin.json" ] && echo "$id"
	done
	return 0
}

stage_sources() {
	local id
	mkdir -p "$td/plugins"
	touch "$td/.staged-community"
	while IFS= read -r id; do
		if [[ $id =~ ^[a-z][a-z0-9-]*$ ]]; then
			rm -rf "${td:?}/plugins/$id"
		elif [ -n "$id" ]; then
			echo "ignoring an invalid staged plugin id" >&2
		fi
	done <"$td/.staged-community"
	: >"$td/.staged-community"
	for id in $(community_ids); do
		if [ -e "$td/plugins/$id" ]; then
			echo "$id: a registry plugin may not use the id of a first-party plugin" >&2
			return 1
		fi
		cp -R "$root/plugins/$id" "$td/plugins/$id"
		echo "$id" >>"$td/.staged-community"
	done
}

all_ids() {
	local d id
	for d in "$td"/plugins/*/; do
		id=$(basename "$d")
		case "$id" in _*) continue ;; esac
		[ -f "$d/plugin.json" ] && echo "$id"
	done
	return 0
}

manifest_version() {
	jq -r .version "$1"
}

split_tag() {
	if [[ $1 =~ ^(.+)-v($version_re)$ ]]; then
		tag_id=${BASH_REMATCH[1]}
		tag_version=${BASH_REMATCH[2]}
		return 0
	fi
	return 1
}

sha256_file() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}
