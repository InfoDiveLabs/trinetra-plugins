#!/usr/bin/env bash
# Usage: scripts/check-codeowners-shape.sh [CODEOWNERS]
# Fails unless everything outside the generated block is exactly the fixed head and core rules.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
file=${1:-$root/.github/CODEOWNERS}

sed '/^# BEGIN generated from plugins\/\*\/meta\.json$/,/^# END generated$/{
/^# BEGIN generated from plugins\/\*\/meta\.json$/b
/^# END generated$/b
d
}' "$file" | diff -u - <(cat <<'W'
* @Suraj-Tiwari

# BEGIN generated from plugins/*/meta.json
# END generated

/plugins/*/meta.json @Suraj-Tiwari
/capabilities/ @Suraj-Tiwari
/.github/ @Suraj-Tiwari
/scripts/ @Suraj-Tiwari
/.go-version @Suraj-Tiwari
/.sdk-tool-version @Suraj-Tiwari
/revoked.json @Suraj-Tiwari
W
) || { echo "$file: lines outside the generated block differ from the fixed shape" >&2; exit 1; }
