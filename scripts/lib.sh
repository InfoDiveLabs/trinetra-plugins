#!/usr/bin/env bash
# Usage: source scripts/lib.sh   (expects root to be set)
# Helpers shared by the build scripts.

id_re='^[a-z][a-z0-9-]{1,31}$'
pin_re='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
version_re='(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[A-Za-z]+\.(0|[1-9][0-9]*))?'

plugin_ids() {
	local d id
	for d in "$root"/plugins/*/; do
		id=$(basename "$d")
		case "$id" in _*) continue ;; esac
		[ -f "$d/plugin.json" ] && echo "$id"
	done
	return 0
}

sdk_pin() {
	local f="$root/.sdk-tool-version" raw
	if [ -f "$f" ] && [ ! -L "$f" ]; then
		raw=$(head -c 65 "$f"; printf x)
		raw=${raw%x}
		if [[ $raw == *$'\n' ]]; then
			raw=${raw%$'\n'}
			if [[ $raw =~ $pin_re ]]; then
				printf '%s\n' "$raw"
				return 0
			fi
		fi
	fi
	echo ".sdk-tool-version is not a vX.Y.Z version" >&2
	return 1
}

tp() {
	local pin
	if [ -n "${TRINETRA_PLUGIN_BIN:-}" ]; then
		"$TRINETRA_PLUGIN_BIN" "$@"
		return
	fi
	pin=$(sdk_pin) || return 1
	go run "github.com/InfoDiveLabs/trinetra/sdk/cmd/trinetra-plugin@$pin" "$@"
}

# build_plugin <id> <desired-dir> <out-dir>: builds the plugin into <out-dir>/<id> with its build-info.json.
build_plugin() {
	(cd "$root" && tp check --build-only --out "$3" "$1") &&
		cp "$2/$1.json" "$3/$1/build-info.json"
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
