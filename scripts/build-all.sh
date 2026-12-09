#!/usr/bin/env bash
# Usage: scripts/build-all.sh <out-dir> [plugin-id ...]
# Env:   ARCHES        linux architectures to build (default "amd64")
#        TRINETRA_DIR  checkout of the trinetra repo (default .trinetra)
#        KEEP_GOING    when 1, keep building after a failure and exit 1 at the end
# Builds, tests and hashes plugins into <out-dir>/<id>/ (plugin.json, bin/, files/, contracts/).
# First-party plugins build in place from the Trinetra checkout; community plugins are staged into it.
# Requires the registry tool on PATH.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
out=$1
shift
arches=${ARCHES:-amd64}
td=$(cd "${TRINETRA_DIR:-$root/.trinetra}" && pwd)
mkdir -p "$out"
out=$(cd "$out" && pwd)

# shellcheck source=lib.sh
source "$root/scripts/lib.sh"
stage_sources

if [ "$#" -gt 0 ]; then
	ids=("$@")
else
	ids=($(all_ids))
fi

build_one() {
	local id=$1 src="$td/plugins/$1" arch
	rm -rf "$out/$id"
	(cd "$td" && trinetra-registry check -dir "plugins/$id" -catalog "$root/capabilities" -plugins "$td/plugins")
	for arch in $arches; do
		(
			cd "$td"
			go vet "./plugins/$id/"
			if [ "$arch" = amd64 ]; then
				go test -count=1 "./plugins/$id/"
			fi
			mkdir -p "$out/$id/bin/linux-$arch"
			CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -o "$out/$id/bin/linux-$arch/trinetra-plugin-$id" "./plugins/$id/"
		)
	done
	cp "$src/plugin.json" "$out/$id/plugin.json"
	if [ -d "$src/files" ]; then
		cp -R "$src/files" "$out/$id/files"
	fi
	if [ -d "$src/contracts" ]; then
		cp -R "$src/contracts" "$out/$id/contracts"
	fi
	trinetra-registry hash -dir "$out/$id" -manifest plugin.json
}

failed=()
for id in ${ids[@]+"${ids[@]}"}; do
	if [ "${KEEP_GOING:-0}" = 1 ]; then
		if ! (build_one "$id"); then
			rm -rf "$out/$id"
			failed+=("$id")
		fi
	else
		build_one "$id"
	fi
done

if [ "${#failed[@]}" -gt 0 ]; then
	echo "failed plugins: ${failed[*]}" >&2
	exit 1
fi
