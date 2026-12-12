#!/usr/bin/env bash
# Usage: scripts/check-no-secret-literals.sh [dir]
# Fails (exit 1, file:line per hit) if any tracked file holds a provider-secret-shaped literal,
# or a base64 value (fakeToken, DecodeString, JSON, raw strings) that decodes to one.
# GitHub push protection decodes base64, so fixtures must be built from two pieces at run time.
set -euo pipefail

root=${1:-.}
pat='ghp_[A-Za-z0-9]{20,}|gh[ousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|xox[abpr]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16}|sk_live_[A-Za-z0-9]{10,}|glpat-[A-Za-z0-9_-]{16,}|hooks\.slack\.com/services/[A-Za-z0-9]+/[A-Za-z0-9]+/[A-Za-z0-9]+|discord(app)?\.com/api/webhooks/[0-9]+/[A-Za-z0-9_-]+|PVEAPIToken=[^ "]*=[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-|Bearer [A-Za-z0-9._~+/=-]{32,}|-----BEGIN [A-Z ]*PRIVATE KEY-----|[0-9]{8,10}:AA[A-Za-z0-9_-]{33}'

list_files() {
	if [ -e "$root/.git" ] && git -C "$root" rev-parse --git-dir >/dev/null 2>&1; then
		git -C "$root" ls-files -z | while IFS= read -r -d '' f; do [ -f "$root/$f" ] && printf '%s\n' "$root/$f"; done
	else
		find "$root" -type f ! -path '*/.git/*' -print
	fi
}

hits=0
while IFS= read -r f; do
	case $f in */go.sum) continue ;; esac
	grep -qI . "$f" 2>/dev/null || continue
	if grep -nEH "$pat" "$f" | cut -d: -f1,2 | sort -u | sed 's/$/: secret-shaped literal/' | grep .; then hits=1; fi
	while IFS=: read -r ln enc; do
		dec=$(printf '%s' "$enc" | base64 -d 2>/dev/null | LC_ALL=C tr -d '\000' || true)
		if printf "%s" "$dec" | LC_ALL=C grep -aqE "$pat"; then
			echo "$f:$ln: base64 value decodes to a secret-shaped value"
			hits=1
		fi
	done < <(grep -noE '[A-Za-z0-9+/]{8,}={0,2}' "$f" | grep -vE '^[0-9]+:[A-Za-z]+$' || true)
done < <(list_files | sort)

exit "$hits"
