#!/usr/bin/env bash
# Usage: scripts/test/test-workflows.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
wf=$here/../../.github/workflows
pr=$wf/pr.yml
rel=$wf/release.yml
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT

job() { awk -v j="  $2:" '$0 == j { f = 1; print; next } f && /^  [A-Za-z_-]+:/ { exit } f' "$1"; }
has() { grep -Fqx -- "$2" <<<"$1" && echo 1 || echo 0; }
runs() {
	awk '
		/^ *run: \|/ { match($0, /^ */); ind = RLENGTH; inrun = 1; next }
		inrun { match($0, /^ */); if ($0 ~ /^ *$/ || RLENGTH > ind) { print; next } inrun = 0 }
		/^ *run: / { sub(/^ *run: /, ""); print }
	' "$1"
}

assert_eq pr-jobs 'list check plugins scaffold' "$(awk '/^jobs:$/ { f = 1; next } f && /^  [A-Za-z_-]+:$/' "$pr" | tr -d ' :' | paste -sd' ' -)"
assert_eq pr-no-leg-named-plugins 0 "$(grep -cE '^    name: *plugins *$' "$pr" || true)"

agg=$(job "$pr" plugins)
assert_eq agg-always 1 "$(has "$agg" '    if: always()')"
assert_eq agg-needs 1 "$(has "$agg" '    needs: [list, check]')"
awk '/run: \|/ { f = 1; next } f { sub(/^          /, ""); print }' <<<"$agg" >"$tmp/agg.sh"
agg_rc() { LIST=$1 CHECK=$2 IDS=$3 bash "$tmp/agg.sh" >/dev/null 2>&1 && echo pass || echo fail; }
assert_eq agg-ok pass "$(agg_rc success success '["alpha"]')"
assert_eq agg-empty pass "$(agg_rc success skipped '[]')"
assert_eq agg-leg-failed fail "$(agg_rc success failure '["alpha"]')"
assert_eq agg-leg-cancelled fail "$(agg_rc success cancelled '["alpha"]')"
assert_eq agg-leg-skipped fail "$(agg_rc success skipped '["alpha"]')"
assert_eq agg-empty-ran fail "$(agg_rc success success '[]')"
assert_eq agg-list-failed fail "$(agg_rc failure skipped '')"
assert_eq agg-list-cancelled fail "$(agg_rc cancelled skipped '[]')"

list=$(job "$pr" list)
assert_eq list-cmd 1 "$(has "$list" '          tp check --changed --list --base "$BASE_SHA" > "$RUNNER_TEMP/ids"')"
assert_eq list-validates 1 "$(grep -c 'id =~ \$id_re' <<<"$list")"

check=$(job "$pr" check)
assert_eq check-name 1 "$(has "$check" '    name: check (${{ matrix.id }})')"
assert_eq check-if 1 "$(has "$check" "    if: needs.list.outputs.ids != '[]'")"
assert_eq check-matrix 1 "$(has "$check" '        id: ${{ fromJSON(needs.list.outputs.ids) }}')"
assert_eq check-env 1 "$(has "$check" '          PLUGIN_ID: ${{ matrix.id }}')"
assert_eq check-cmd 1 "$(has "$check" '          tp check --base "$BASE_SHA" "$PLUGIN_ID"')"

scaffold=$(job "$pr" scaffold)
assert_eq scaffold-order 'tp new scratchplugin --maintainer "$GITHUB_REPOSITORY_OWNER"|tp codeowners --check|tp check scratchplugin' \
	"$(grep -E '^ *tp (new|codeowners --check$|check scratchplugin)' <<<"$scaffold" | sed 's/^ *//' | tail -3 | paste -sd'|' -)"
assert_eq scaffold-codeowners-check 2 "$(grep -c '^ *tp codeowners --check$' <<<"$scaffold")"

for f in "$pr" "$rel"; do
	n=$(basename "$f")
	assert_eq "$n-no-expr-in-run" 0 "$(runs "$f" | grep -c '\${{' || true)"
	assert_eq "$n-no-actions-cache" 0 "$(grep -c 'actions/cache' "$f" || true)"
	assert_eq "$n-setup-go-uncached" "$(grep -c 'uses: actions/setup-go@' "$f")" "$(grep -c '^ *cache: false$' "$f")"
done

test_job=$(job "$rel" test)
assert_eq rel-test-needs 1 "$(has "$test_job" '    needs: [plan, build]')"
assert_eq rel-test-no-upload 0 "$(grep -c 'upload-artifact' <<<"$test_job" || true)"
assert_eq rel-test-read 1 "$(has "$test_job" '      contents: read')"
assert_eq rel-build-only 0 "$(job "$rel" build | grep -c 'tp check' || true)"
assert_eq rel-apply-needs 1 "$(has "$(job "$rel" apply)" '    needs: [plan, build, test]')"
assert_eq rel-drafts-gated 1 "$(grep -c "^        if: \${{ !cancelled() && (needs.test.result == 'success' || (needs.test.result == 'skipped' && needs.plan.outputs.build_ids == '')) }}$" "$rel")"
