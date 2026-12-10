#!/usr/bin/env bash
# Usage: scripts/test/test-workflows.sh (normally via run.sh)
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
gh_dir=$here/../../.github
wf=$gh_dir/workflows
pr=$wf/pr.yml
rel=$wf/release.yml
golatest=$wf/go-latest.yml
action=$gh_dir/actions/setup-trinetra/action.yml
all=("$pr" "$rel" "$golatest" "$action")
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT

job() { awk -v j="  $2:" '$0 == j { f = 1; print; next } f && /^  [A-Za-z0-9_-]+:/ { exit } f' "$1"; }
has() { grep -Fqx -- "$2" <<<"$1" && echo 1 || echo 0; }
count() { grep -cE -- "$1" "${@:2}" | awk -F: '{ n += $NF } END { print n + 0 }'; }
runs() {
	awk '
		function ind(s) { match(s, /^ *(- )?/); return RLENGTH }
		inrun { match($0, /^ */); if ($0 ~ /^ *$/ || RLENGTH > key) { print; next } inrun = 0 }
		/^ *(- )?run: *[|>][-+0-9]* *$/ { key = ind($0); inrun = 1; next }
		/^ *(- )?run: / { sub(/^ *(- )?run: */, ""); print }
	' "$1"
}
# missing <uses-prefix> <line> <file>: counts uses of the action whose step lacks the exact line.
missing() {
	awk -v u="uses: $1@" -v want="$2" '
		function done() { if (open && !seen) n++; open = 0 }
		{ match($0, /^ */); cur = RLENGTH }
		open && $0 !~ /^ *$/ && (cur < base || (cur == base && $0 ~ /^ *- /)) { done() }
		open && $0 ~ "^ *" want "$" { seen = 1 }
		index($0, u) { done(); open = 1; seen = 0; match($0, /^ */); base = RLENGTH }
		END { done(); print n + 0 }
	' "$3"
}

assert_eq pr-jobs 'list check plugins scaffold' "$(awk '/^jobs:$/ { f = 1; next } f && /^  [A-Za-z0-9_-]+:/' "$pr" | sed 's/:.*//' | tr -d ' ' | paste -sd' ' -)"
assert_eq pr-no-name-plugins 0 "$(count "^ *-? *name: *[\"']?plugins[\"']? *(#.*)?$" "$pr")"

agg=$(job "$pr" plugins)
assert_eq agg-always 1 "$(has "$agg" '    if: always()')"
assert_eq agg-needs 1 "$(has "$agg" '    needs: [list, check]')"
assert_eq agg-env-list 1 "$(has "$agg" '          LIST: ${{ needs.list.result }}')"
assert_eq agg-env-check 1 "$(has "$agg" '          CHECK: ${{ needs.check.result }}')"
assert_eq agg-env-ids 1 "$(has "$agg" '          IDS: ${{ needs.list.outputs.ids }}')"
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
assert_eq list-jq-checked 1 "$(has "$list" "          ids=\$(jq -Rsc 'split(\"\\n\") | map(select(. != \"\"))' \"\$RUNNER_TEMP/ids\")")"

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

for f in "${all[@]}"; do
	n=$(basename "$f")
	assert_eq "$n-no-expr-in-run" 0 "$(runs "$f" | grep -c '\${{' || true)"
	assert_eq "$n-no-actions-cache" 0 "$(count 'actions/cache' "$f")"
	assert_eq "$n-setup-go-uncached" 0 "$(missing actions/setup-go 'cache: false' "$f")"
	assert_eq "$n-checkout-no-creds" 0 "$(missing actions/checkout 'persist-credentials: false' "$f")"
	assert_eq "$n-no-persist-true" 0 "$(count 'persist-credentials: *[^f ]' "$f")"
	assert_eq "$n-no-continue-on-error" 0 "$(count 'continue-on-error' "$f")"
	assert_eq "$n-no-pull-request-target" 0 "$(count 'pull_request_target' "$f")"
done
for f in "$pr" "$golatest" "$action"; do
	assert_eq "$(basename "$f")-no-environment" 0 "$(count '^ *environment:' "$f")"
done
assert_eq rel-environment-only-apply 1 "$(count '^ *environment:' "$rel")"
assert_eq rel-environment-in-apply 1 "$(has "$(job "$rel" apply)" '    environment: registry')"

test_job=$(job "$rel" test)
assert_eq rel-test-needs 1 "$(has "$test_job" '    needs: [plan, build]')"
assert_eq rel-test-no-upload 0 "$(grep -c 'upload-artifact' <<<"$test_job" || true)"
assert_eq rel-test-read 1 "$(has "$test_job" '      contents: read')"
assert_eq rel-test-cmd 1 "$(has "$test_job" '          tp check "$PLUGIN_ID"')"
assert_eq rel-build-only 0 "$(job "$rel" build | grep -c 'tp check' || true)"
apply=$(job "$rel" apply)
assert_eq rel-apply-needs 1 "$(has "$apply" '    needs: [plan, build, test]')"
assert_eq rel-apply-picks 1 "$(grep -c '^ *picked=$(bash scripts/pick-artifacts.sh "$RUNNER_TEMP/jobs.json" "$RUNNER_TEMP/artifacts.json")$' <<<"$apply")"
assert_eq rel-unpack-gated 1 "$(has "$apply" "        if: \${{ github.run_attempt == '1' && needs.build.result != 'skipped' }}")"
assert_eq rel-drafts-gated 1 "$(has "$apply" "        if: \${{ !cancelled() && github.run_attempt == '1' && (needs.test.result == 'success' || (needs.test.result == 'skipped' && needs.plan.outputs.build_ids == '')) }}")"
assert_eq rel-rerun-notice 1 "$(has "$apply" "        if: \${{ github.run_attempt != '1' }}")"
