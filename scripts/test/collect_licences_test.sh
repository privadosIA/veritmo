#!/usr/bin/env bash
# Tests of scripts/collect-licences.sh on a made-up repository with a fake `go`: it fails when the licence of anything that travels in the program is missing.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

sandbox
mkdir -p "$IL_ROOT/scripts/lib/licences" "$IL_ROOT/internal/music/musicmotion/fonts" "$IL_ROOT/internal/music/musicmotion/looks" "$IL_ROOT/cmd/veritmo" "$T_DIR/mod/dep/sub"
cp "$TEST_REPO/scripts/collect-licences.sh" "$IL_ROOT/scripts/"
echo "BSD" >"$IL_ROOT/scripts/lib/licences/Go-LICENSE.txt"
F="$IL_ROOT/internal/music/musicmotion/fonts"
echo x >"$F/inter-400.woff2"; echo x >"$F/inter-700.woff2"; echo OFL >"$F/inter.LICENSE.txt"
echo MIT >"$T_DIR/mod/dep/LICENSE"; echo "vendored BSD" >"$T_DIR/mod/dep/sub/LICENSE"
stub go 'echo "example.org/dep|'"$T_DIR"'/mod/dep|'"$T_DIR"'/mod/dep/sub"'
run() { rm -rf "$T_DIR/out"; bash "$IL_ROOT/scripts/collect-licences.sh" --out "$T_DIR/out" 2>&1; }

out="$(run)"; st=$?
assert_status "everything has its licence" 0 "$st"
assert_eq "the font's" "OFL" "$(cat "$T_DIR/out/fonts/inter.txt")"
assert_eq "Go's" "BSD" "$(cat "$T_DIR/out/go/go.txt")"
assert_eq "the module's" "MIT" "$(cat "$T_DIR/out/go/modules/example.org_dep/LICENSE")"
assert_eq "and the one of the code it vendors" "vendored BSD" "$(cat "$T_DIR/out/go/modules/example.org_dep/sub/LICENSE")"

echo x >"$F/anton-400.woff2"
out="$(run)"; st=$?
assert_status "a font with no licence" 1 "$st"
assert_contains "names the file" "$out" "anton.LICENSE.txt"
rm "$F/anton-400.woff2"

echo x >"$IL_ROOT/internal/music/musicmotion/looks/new-library.min.js"
out="$(run)"; st=$?
assert_status "a library nobody declared" 1 "$st"
assert_contains "names it" "$out" "new-library.min.js"
rm "$IL_ROOT/internal/music/musicmotion/looks/new-library.min.js"

echo x >"$IL_ROOT/internal/music/musicmotion/looks/three.min.js"
out="$(run)"; st=$?
assert_status "a declared library whose licence is gone" 1 "$st"
assert_contains "names the text" "$out" "three.LICENSE.txt"
rm "$IL_ROOT/internal/music/musicmotion/looks/three.min.js"

rm "$T_DIR/mod/dep/LICENSE"
out="$(run)"; st=$?
assert_status "a Go module with no licence" 1 "$st"
assert_contains "names the module" "$out" "example.org/dep has no licence file"

cleanup_sandbox
pass_summary
