#!/usr/bin/env bash
# Tests of scripts/lock-components.sh with a fake curl and a copy of the script in a sandbox repository.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

sandbox
mkdir -p "$IL_ROOT/scripts"
cp "$TEST_REPO/scripts/lock-components.sh" "$IL_ROOT/scripts/lock-components.sh"
for t in dirname sha256sum shasum cp; do p="$(PATH="$T_REAL_PATH" command -v "$t" 2>/dev/null)"; [[ -n "$p" ]] && ln -sf "$p" "$T_BIN/$t"; done
BODY='{"release": "components-2026.12.1", "components": []}'
printf '%s' "$BODY" >"$T_DIR/body.json"
stub curl 'out=""; url=""; while [[ $# -gt 0 ]]; do case "$1" in -o) out="$2"; shift ;; http*) url="$1" ;; esac; shift; done
echo "$url" >"'"$T_DIR"'/url"
if [[ "$url" == *"components-2026.12.1"* ]]; then cp "'"$T_DIR"'/body.json" "$out"; else exit 22; fi'
want="$(printf '%s' "$BODY" | { sha256sum 2>/dev/null || shasum -a 256; } | cut -d' ' -f1)"

out="$(bash "$IL_ROOT/scripts/lock-components.sh" components-2026.12.1 2>&1)"; st=$?
assert_status "locks a release" 0 "$st"
assert_contains "it fetched the release's manifest" "$(cat "$T_DIR/url")" "/releases/download/components-2026.12.1/components.json"
assert_eq "one line: the tag and the hash" "components-2026.12.1 $want" "$(grep -v '^#' "$IL_ROOT/components.lock")"

out="$(bash "$IL_ROOT/scripts/lock-components.sh" components-2099.01.1 2>&1)"; st=$?
assert_status "a release that does not exist" 1 "$st"
assert_eq "the lock is left as it was" "components-2026.12.1 $want" "$(grep -v '^#' "$IL_ROOT/components.lock")"

printf '%s' '{"release": "components-2026.11.9", "components": []}' >"$T_DIR/other.json"
out="$(bash "$IL_ROOT/scripts/lock-components.sh" components-2026.12.1 "$T_DIR/other.json" 2>&1)"; st=$?
assert_status "a manifest of another release" 1 "$st"
assert_contains "says so" "$out" "is not the components.json of components-2026.12.1"

out="$(bash "$IL_ROOT/scripts/lock-components.sh" latest 2>&1)"; st=$?
assert_status "a tag that is not a components tag" 2 "$st"
out="$(bash "$IL_ROOT/scripts/lock-components.sh" 2>&1)"; st=$?
assert_status "no tag" 2 "$st"

cleanup_sandbox
pass_summary
