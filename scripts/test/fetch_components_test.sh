#!/usr/bin/env bash
# Tests of scripts/fetch-components.sh with a fake curl that serves a folder and a copy of the script in a sandbox repository.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

sandbox
mkdir -p "$IL_ROOT/scripts"
cp "$TEST_REPO/scripts/fetch-components.sh" "$IL_ROOT/scripts/"
for t in sha256sum shasum python3 wc tr dirname cut rm; do p="$(PATH="$T_REAL_PATH" command -v "$t" 2>/dev/null)"; [[ -n "$p" ]] && ln -sf "$p" "$T_BIN/$t"; done
TAG=components-2026.12.1
SRV="$T_DIR/srv/$TAG"; mkdir -p "$SRV"
printf one >"$SRV/sd-windows-x64-cuda.tar.gz"; printf two >"$SRV/sd-macos-arm64-metal.tar.gz"
sum() { { sha256sum "$1" 2>/dev/null || shasum -a 256 "$1"; } | cut -d' ' -f1; }
B="https://example.test/dl/$TAG"
cat >"$SRV/components.json" <<EOF
{"release": "$TAG", "components": [
 {"url": "$B/sd-windows-x64-cuda.tar.gz", "sha256": "$(sum "$SRV/sd-windows-x64-cuda.tar.gz")", "size": 3, "system": "windows", "arch": "x64"},
 {"url": "$B/sd-macos-arm64-metal.tar.gz", "sha256": "$(sum "$SRV/sd-macos-arm64-metal.tar.gz")", "size": 3, "system": "macos", "arch": "arm64"},
 {"url": "https://github.com/rhasspy/piper/x.tar.gz", "sha256": "$(printf '0%.0s' $(seq 64))", "size": 1, "system": "windows", "arch": "x64"}]}
EOF
stub curl 'out=""; url=""; while [[ $# -gt 0 ]]; do case "$1" in -o) out="$2"; shift ;; http*) url="$1" ;; esac; shift; done
f="'"$T_DIR"'/srv/${url#https://example.test/dl/}"; [[ -f "$f" ]] || exit 22; cp "$f" "$out"'
run() { COMPONENTS_BASE=https://example.test/dl bash "$IL_ROOT/scripts/fetch-components.sh" "$@" 2>&1; }

out="$(run $TAG "$T_DIR/o1" --system windows --arch x64)"; st=$?
assert_status "fetches the archives of one system" 0 "$st"
assert_eq "its archive" "one" "$(cat "$T_DIR/o1/sd-windows-x64-cuda.tar.gz")"
assert_eq "not the ones of another system" "no" "$([[ -e "$T_DIR/o1/sd-macos-arm64-metal.tar.gz" ]] && echo yes || echo no)"
assert_eq "not the programs of other projects (they keep their own address)" "no" "$([[ -e "$T_DIR/o1/x.tar.gz" ]] && echo yes || echo no)"
assert_contains "the manifest comes too" "$(ls "$T_DIR/o1")" "components.json"

printf tampered >"$SRV/sd-windows-x64-cuda.tar.gz"
out="$(run $TAG "$T_DIR/o2" --system windows --arch x64)"; st=$?
assert_status "an archive that is not the one of the manifest" 1 "$st"
assert_contains "says so" "$out" "does not match the SHA-256"
assert_eq "and is not left" "no" "$([[ -e "$T_DIR/o2/sd-windows-x64-cuda.tar.gz" ]] && echo yes || echo no)"
printf one >"$SRV/sd-windows-x64-cuda.tar.gz"

printf '# x\n%s %s\n' "$TAG" "$(printf '0%.0s' $(seq 64))" >"$IL_ROOT/components.lock"
out="$(run $TAG "$T_DIR/o3" --system windows --arch x64)"; st=$?
assert_status "a manifest that is not the one the lock names" 1 "$st"
assert_contains "says so" "$out" "does not match the hash in components.lock"
printf '# x\n%s %s\n' "$TAG" "$(sum "$SRV/components.json")" >"$IL_ROOT/components.lock"
out="$(run $TAG "$T_DIR/o4" --system windows --arch x64)"; st=$?
assert_status "the manifest the lock names" 0 "$st"

out="$(run $TAG "$T_DIR/o5" --system linux --arch x64)"; st=$?
assert_status "no archive for that system" 1 "$st"
out="$(run latest "$T_DIR/o6")"; st=$?
assert_status "a tag that is not a components tag" 2 "$st"
out="$(COMPONENTS_BASE=https://example.test/dl bash "$IL_ROOT/scripts/fetch-components.sh" components-2099.01.1 "$T_DIR/o7" 2>&1)"; st=$?
assert_status "a release that does not exist" 1 "$st"

cleanup_sandbox
pass_summary
