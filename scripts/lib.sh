#!/usr/bin/env bash
# Usage: source scripts/lib.sh   (expects root to be set)
# Helpers shared by the build scripts.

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
	local pin
	pin=$(cat "$root/.sdk-tool-version" 2>/dev/null) || pin=""
	if ! LC_ALL=C grep -Eqx 'v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)' <<<"$pin" || [[ $pin == *$'\n'* ]]; then
		echo ".sdk-tool-version is not a vX.Y.Z version" >&2
		return 1
	fi
	printf '%s\n' "$pin"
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
