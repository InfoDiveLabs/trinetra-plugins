#!/usr/bin/env bash
# Usage: scripts/test/test-real-roundtrip.sh (normally via run.sh)
# Env:   REAL_TRINETRA_REGISTRY, TRINETRA_PLUGIN_BIN  real binaries; skipped when either is unset
#        REAL_TRINETRA_DIR  Trinetra checkout; builds a test-key trinetra-registry for the publish and index step
# Builds, CI-signs, co-signs, packages and indexes one plugin through the release scripts with only gh stubbed.
set -euo pipefail

if [ -z "${REAL_TRINETRA_REGISTRY:-}" ] || [ -z "${TRINETRA_PLUGIN_BIN:-}" ]; then
	echo "skip: real round trip (REAL_TRINETRA_REGISTRY unset)"
	exit 0
fi

here=$(cd "$(dirname "$0")" && pwd)
src=$(cd "$here/../.." && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT
reg=$REAL_TRINETRA_REGISTRY
id=uptime

root=$tmp/reg
mkdir -p "$root/plugins" "$tmp/bin" "$tmp/state"
cp -R "$src/.sdk-tool-version" "$src/.go-version" "$src/capabilities" "$src/revoked.json" "$src/scripts" "$root/"
cp -R "$src/plugins/$id" "$root/plugins/"
# shellcheck source=../lib.sh
source "$root/scripts/lib.sh"
v=$(jq -r .version "$root/plugins/$id/plugin.json")
tag=$id-v$v

cat >"$tmp/bin/gh" <<'EOF'
#!/usr/bin/env bash
set -eu
st=$FAKE_STATE
op="$1 $2"
tag=$3
shift 3
d=$st/$tag
files=() pats=() json="" draft="" notes="" dir=.
while [ "$#" -gt 0 ]; do
	case "$1" in
	--notes-file) notes=$(cat "$2"); shift ;;
	--notes) notes=$2; shift ;;
	--title) shift ;;
	--json) json=$2; shift ;;
	-p) pats+=("$2"); shift ;;
	-D) dir=$2; shift ;;
	--draft) draft=true ;;
	--draft=false) draft=false ;;
	--clobber | --yes) ;;
	*) files+=("$1") ;;
	esac
	shift
done
case "$op" in
"release create")
	mkdir "$d" "$d/assets"
	echo "${draft:-false}" >"$d/draft"
	printf '%s' "$notes" >"$d/body"
	;;
"release upload") cp "${files[@]}" "$d/assets/" ;;
"release edit")
	[ -z "$draft" ] || echo "$draft" >"$d/draft"
	[ -z "$notes" ] || printf '%s' "$notes" >"$d/body"
	;;
"release view")
	[ -d "$d" ] || { echo "release not found" >&2; exit 1; }
	[ -z "$json" ] || jq -n --rawfile body "$d/body" --argjson draft "$(cat "$d/draft")" \
		--argjson names "$(ls "$d/assets" | jq -R . | jq -s .)" '{body: $body, isDraft: $draft, assets: [$names[] | {name: .}]}'
	;;
"release download")
	got=0
	for p in "${pats[@]}"; do
		for f in "$d/assets"/$p; do
			[ -f "$f" ] || continue
			cp "$f" "$dir/"
			got=1
		done
	done
	[ "$got" = 1 ]
	;;
*) exit 1 ;;
esac
EOF
chmod +x "$tmp/bin/gh"
ln -s "$reg" "$tmp/bin/trinetra-registry"
export PATH="$tmp/bin:$PATH" FAKE_STATE=$tmp/state GH_TOKEN=tok GITHUB_REPOSITORY=org/repo

seed() { head -c 32 /dev/zero | tr '\0' "\\$1" | base64; }
tkreg=""
if [ -n "${REAL_TRINETRA_DIR:-}" ]; then
	(cd "$REAL_TRINETRA_DIR" && go build -tags trinetra_testkeys -o "$tmp/tk/trinetra-registry" ./cmd/trinetra-registry)
	tkreg=$tmp/tk/trinetra-registry
	seed 001 >"$tmp/ci.key"
	seed 002 >"$tmp/maint.key"
else
	"$reg" keygen -out "$tmp/maint.key" >/dev/null
	cipub=$("$reg" keygen -out "$tmp/ci.key" | sed -n 's/^public: //p')
fi
ppub=$("$reg" keygen -out "$tmp/pointer.key" | sed -n 's/^public: //p')

export TRINETRA_REF=v0.7.0 TRINETRA_COMMIT=$(printf 'a%.0s' {1..40})
bash "$root/scripts/desired.sh" "$tmp/desired"
mkdir "$tmp/build"
build_plugin "$id" "$tmp/desired" "$tmp/build"
test -f "$tmp/build/$id/plugin.json"
test -f "$tmp/build/$id/bin/linux-amd64/trinetra-plugin-$id"
cmp "$tmp/build/$id/build-info.json" "$tmp/desired/$id.json"
assert_eq build-info-id "$id $v" "$(jq -r '.id + " " + .version' "$tmp/desired/$id.json")"

bash "$root/scripts/draft-plan.sh" "$tmp/desired" "$here/fixtures/releases-roundtrip.json" >"$tmp/draft.plan"
assert_eq draft-plan "published uptime-v0.0.1 uptime 0.0.1|create $tag $id $v" "$(paste -sd'|' - <"$tmp/draft.plan")"

TRINETRA_CI_SIGNING_KEY=$(cat "$tmp/ci.key") bash "$root/scripts/drafts-apply.sh" "$tmp/draft.plan" "$tmp/build" "$tmp/desired"
d=$FAKE_STATE/$tag
assert_eq draft true "$(cat "$d/draft")"
test -f "$d/assets/$id-$v-build.tgz"
cmp "$d/assets/build-info.json" "$tmp/desired/$id.json"
assert_eq trailer "trinetra-build: $(sha256_file "$tmp/desired/$id.json")" "$(grep '^trinetra-build: ' "$d/body")"
mkdir "$tmp/draft"
tar -xzf "$d/assets/$id-$v-build.tgz" -C "$tmp/draft"
cmp "$tmp/draft/build-info.json" "$tmp/desired/$id.json"
test -f "$tmp/draft/plugin.json.ci.sig"

"$reg" sign -key "$tmp/maint.key" -kind manifest -in "$tmp/draft/plugin.json" -out "$d/assets/plugin.json.maint.sig"
if [ -z "$tkreg" ]; then
	"$reg" verify -pubkey "$cipub" -kind manifest -in "$tmp/draft/plugin.json" -sig "$tmp/draft/plugin.json.ci.sig" >/dev/null
	echo "skip: real publish and index (REAL_TRINETRA_DIR unset)"
	exit 0
fi

ls "$d/assets" | jq -R '{name: .}' | jq -s --arg t "$tag" '[{tag_name: $t, draft: true, body: "", assets: .}]' >"$tmp/releases.json"
bash "$root/scripts/sweep-plan.sh" "$tmp/releases.json" - >"$tmp/sweep.plan"
assert_eq sweep-plan "publish $tag $id $v" "$(cat "$tmp/sweep.plan")"
ln -sf "$tkreg" "$tmp/bin/trinetra-registry"
TRINETRA_POINTER_SIGNING_KEY=$(cat "$tmp/pointer.key") bash "$root/scripts/sweep-apply.sh" "$tmp/sweep.plan"
assert_eq published false "$(cat "$d/draft")"
for arch in amd64 arm64 arm; do
	test -f "$d/assets/$id-$v-linux-$arch.tgz"
done
ix=$FAKE_STATE/index/assets
for f in index capabilities; do
	"$reg" verify -pubkey "$ppub" -kind "$f" -in "$ix/$f.json" -sig "$ix/$f.json.sig" >/dev/null
done
assert_eq indexed "$v" "$(jq -r --arg id "$id" '.plugins[] | select(.id == $id) | .versions[].version' "$ix/index.json")"
"$reg" index -prev "$ix/index.json" -serial "$(($(jq -r .serial "$ix/index.json") + 1))" -lifetime 21d -revoked "$root/revoked.json" -out "$tmp/next.json" >/dev/null
assert_eq reindexed "$v" "$(jq -r --arg id "$id" '.plugins[] | select(.id == $id) | .versions[].version' "$tmp/next.json")"
echo "ran: real round trip ($id $v)"
