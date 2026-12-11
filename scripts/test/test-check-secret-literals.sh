#!/usr/bin/env bash
# Usage: scripts/test/test-check-secret-literals.sh (normally via run.sh)
# Bad fixtures are assembled here from two halves so no secret-shaped literal is ever committed.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rc=$?; rm -rf "$tmp"; exit $rc' EXIT

fx=$here/fixtures/secret-literals
mkdir -p "$tmp/plugins/bad" "$tmp/plugins/good"
cp "$fx"/good/* "$tmp/plugins/good/"

check() { bash "$here/../check-no-secret-literals.sh" "$1" >/dev/null 2>&1; }

rc=0
check "$tmp" || rc=$?
assert_eq good 0 "$rc"

mk() { # name content
	rm -f "$tmp"/plugins/bad/*
	printf '%s\n' "$2" >"$tmp/plugins/bad/$1"
	rc=0
	check "$tmp" || rc=$?
}

b1='Z2hwXzE2QzdlNDJGMjkyYzY5'; b2='MTJFNzcxMGM4MzgzNDdBZTE3OEI0YQ=='
mk one_piece.go "tok := fakeToken(\"$b1$b2\")"
assert_eq one_piece 1 "$rc"
mk spaced.go "tok := fakeToken ( \"$b1$b2\" )"
assert_eq spaced 1 "$rc"
mk raw.go "tok := fakeToken(\`$b1$b2\`)"
assert_eq raw 1 "$rc"
mk decode.go "b, _ := base64.StdEncoding.DecodeString(\"$b1$b2\")"
assert_eq decode 1 "$rc"
mk value.json "{\"token\": \"$b1$b2\"}"
assert_eq json 1 "$rc"
mk plain_ghp.go "tok := \"$(printf 'ghp')_16C7e42F292c6912E7710c838347Ae178B4a\""
assert_eq plain_ghp 1 "$rc"
u1="b9d1e3a5-2c4f-"; u2="4a6b-8d7e-0f1a2b3c4d5e"
mk pve.go "h := \"PVEAPIToken=a@pve!t=$u1$u2\""
assert_eq pve 1 "$rc"

mkdir -p "$tmp/scripts"
printf '%s\n' "x=\"$b1$b2\"" >"$tmp/scripts/other.sh"
rm -f "$tmp"/plugins/bad/*
rc=0
check "$tmp" || rc=$?
assert_eq outside_plugins 1 "$rc"
rm -f "$tmp/scripts/other.sh"

hdr="Authorization: Bearer "
mk plain_bearer.go "req := \"${hdr}abcdefghijklmnopqrstuvwxyz012345\""
assert_eq plain_bearer 1 "$rc"

a="https://hooks.slack.com/"; b="services/T01ABCDEF/B01ABCDEF/abcdEFGH12345678"
mk webhook.json "{\"url\": \"${a}${b}\"}"
assert_eq webhook 1 "$rc"

a="https://discord.com/api/"; b="webhooks/123456789012345678/AbCdEfGhIjKlMnOpQrStUvWxYz"
mk discord.json "{\"url\": \"${a}${b}\"}"
assert_eq discord 1 "$rc"

out=$(bash "$here/../check-no-secret-literals.sh" "$tmp" 2>&1 || true)
case $out in *discord.json:1*) ;; *) echo "missing file:line in output: $out" >&2; exit 1 ;; esac
