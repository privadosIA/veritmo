#!/usr/bin/env bash
# Tests of scripts/lib/dashboard-licences.mjs on a made-up build of the dashboard: the file it writes holds the licence of every package and font of the
# site, and it fails when one is missing.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
node="$(PATH="$T_REAL_PATH" command -v node)" || { echo "SKIP: node is not installed"; exit 0; }

sandbox
C="$T_DIR/checkout"; SITE="$T_DIR/site"; A="$T_DIR/3rdpartylicenses.txt"
f() { mkdir -p "$(dirname "$1")"; printf '%s\n' "$2" >"$1"; }
f "$C/node_modules/lib/package.json" '{"license":"MIT","author":"Someone"}'
f "$C/node_modules/lib/NOTICE" "the notice of lib"
f "$C/node_modules/@fontsource/inter/package.json" '{"license":"OFL-1.1"}'
LONG="$(printf 'the licence text, long enough to be one. %.0s' 1 2 3)"
rule='--------------------------------------------------------------------------------'
printf '%s\nPackage: lib\nLicense: "MIT"\n\n%s\n%s\nPackage: @fontsource/inter\nLicense: "OFL-1.1"\n\n%s\n' "$rule" "$LONG" "$rule" "$LONG" >"$A"
f "$SITE/media/inter-latin-400.woff2" x
run() { rm -f "$SITE/3rdpartylicenses.txt"; out="$("$node" "$TEST_REPO/scripts/lib/dashboard-licences.mjs" "$C" "$SITE" "$A" 2>&1)"; st=$?; }

run
assert_status "everything has its licence" 0 "$st"
text="$(cat "$SITE/3rdpartylicenses.txt")"
assert_contains "the package" "$text" "Package: lib"
assert_contains "its notice too" "$text" "the notice of lib"
assert_contains "the font" "$text" "Package: @fontsource/inter"

f "$SITE/media/anton-latin-400.woff2" x
run
assert_status "a font with no licence" 1 "$st"
assert_contains "it names it" "$out" "anton-latin-400.woff2"
rm "$SITE/media/anton-latin-400.woff2"

printf '%s\nPackage: bare\nLicense: "BSD-3-Clause"\n' "$rule" >>"$A"
f "$C/node_modules/bare/package.json" '{"license":"BSD-3-Clause"}'
run
assert_status "a package with no licence text" 1 "$st"
assert_contains "it names it" "$out" "bare"
assert_eq "and no file is written" "" "$(ls "$SITE/3rdpartylicenses.txt" 2>/dev/null)"

rm -rf "$C/node_modules/bare"
run
assert_status "a bundled package that is not installed" 1 "$st"

cleanup_sandbox
pass_summary
