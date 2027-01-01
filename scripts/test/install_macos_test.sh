#!/usr/bin/env bash
# Tests of scripts/install-macos.sh with a fake Mac (uname, sysctl) and a fake GitHub (curl): what it unpacks and where, the update, what it refuses to
# touch, a broken download and a download cut in half. It runs the script with `bash --posix`: macOS runs it with its own old bash as sh.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

sandbox
for t in tar gzip shasum sha256sum; do p="$(PATH="$T_REAL_PATH" command -v "$t" 2>/dev/null)"; [[ -n "$p" ]] && ln -sf "$p" "$T_BIN/$t"; done
SCRIPT="$TEST_REPO/scripts/install-macos.sh"
REL="$T_DIR/releases"; mkdir -p "$REL"
# release VERSION: publishes a fake archive whose program says its version and what it was asked
release() {
    local n="veritmo-$1-macos-arm64" d="$T_DIR/build/veritmo-$1-macos-arm64"
    mkdir -p "$d"
    printf '#!/bin/sh\necho "veritmo %s $*"\necho "stdin=$(cat)"\n' "$1" >"$d/veritmo"; chmod +x "$d/veritmo"
    echo lock >"$d/components.lock"
    (cd "$T_DIR/build" && tar -czf "$REL/$n.tar.gz" "$n")
    (cd "$REL" && shasum -a 256 "$n.tar.gz" >"$n.tar.gz.sha256")
    echo "$1" >"$REL/latest"
}
stub uname 'case "${1:-}" in -s) echo "${FAKE_OS:-Darwin}" ;; *) echo x86_64 ;; esac'
stub sysctl 'echo "${FAKE_ARM:-1}"'
stub curl '
out=""; url=""; fmt=""
while [[ $# -gt 0 ]]; do case "$1" in -o) out="$2"; shift 2 ;; -w) fmt="$2"; shift 2 ;; -*) shift ;; *) url="$1"; shift ;; esac; done
[[ -z "${FAKE_OFFLINE:-}" ]] || exit 6
if [[ -n "$fmt" ]]; then printf "%s" "https://github.com/privadosIA/veritmo/releases/tag/$(cat '"$REL"'/latest)"; exit 0; fi
f='"$REL"'/"${url##*/}"
[[ -f "$f" ]] || exit 22
cp "$f" "$out"'
stub sw_vers 'echo "${FAKE_MACOS:-15.6}"'
stub pgrep '[ -n "${FAKE_RUNNING:-}" ] || exit 1; echo 4321'
DIR="$HOME/veritmo-program"
run() { out="$(sh_posix "$SCRIPT" "$@" 2>&1)"; st=$?; }
sh_posix() { bash --posix "$@"; }
leftovers() { find "$HOME" -maxdepth 1 -name '.veritmo-install.*' | wc -l | tr -d ' '; }

release v0.8.0
FAKE_RUNNING=1 run --unattended --features essential
assert_status "a first install" 0 "$st"
assert_not_contains "with nothing to restart, whatever else is running" "$out" "start it again"
assert_contains "it opens setup with what it was given" "$out" "veritmo v0.8.0 setup --unattended --features essential"
assert_eq "and nothing of its own input" "stdin=" "${out##*$'\n'}"
assert_eq "the program is in its folder" "lock" "$(cat "$DIR/components.lock")"
assert_eq "no download is left behind" "0" "$(leftovers)"

# piped, as the line of the README does it
out="$(VERITMO_NO_SETUP=1 bash --posix -s <"$SCRIPT" 2>&1)"; st=$?
assert_status "from a pipe, without opening setup" 0 "$st"
assert_not_contains "setup is not run" "$out" "veritmo v0.8.0 setup"
assert_contains "it says how to open it" "$out" "\"$DIR/veritmo\" setup"

release v0.9.1
VERITMO_NO_SETUP=1 run
assert_status "an update" 0 "$st"
assert_not_contains "nothing running, nothing to restart" "$out" "start it again"
assert_contains "the new one" "$("$DIR/veritmo" x </dev/null)" "v0.9.1"
assert_contains "the one that was there is kept beside" "$("$DIR.previous/veritmo" x </dev/null)" "v0.8.0"

FAKE_RUNNING=1 VERITMO_NO_SETUP=1 VERITMO_VERSION=v0.8.0 run
assert_status "a release asked by name" 0 "$st"
assert_contains "an update with Veritmo running says to restart it" "${out##*$'\n'}" "close it and start it again to use v0.8.0"
FAKE_RUNNING=1 VERITMO_VERSION=v0.8.0 run
assert_status "an update that opens setup" 0 "$st"
assert_contains "says it too, before setup takes over" "$out" "close it and start it again to use v0.8.0"
assert_contains "is the one installed" "$("$DIR/veritmo" x </dev/null)" "v0.8.0"

echo broken >>"$REL/veritmo-v0.9.1-macos-arm64.tar.gz"
VERITMO_NO_SETUP=1 run
assert_status "a download that is not the published file" 1 "$st"
assert_contains "says so" "$out" "SHA-256"
assert_contains "and what was there stays" "$("$DIR/veritmo" x </dev/null)" "v0.8.0"
assert_eq "with nothing left behind" "0" "$(leftovers)"

VERITMO_NO_SETUP=1 VERITMO_VERSION=v9.9.9 run
assert_status "a release that is not there" 1 "$st"
FAKE_OFFLINE=1 VERITMO_NO_SETUP=1 run
assert_status "no connection" 1 "$st"
assert_contains "says which address" "$out" "cannot reach"

mkdir -p "$HOME/mine"; echo keep >"$HOME/mine/notes"
VERITMO_DIR="$HOME/mine" VERITMO_NO_SETUP=1 run
assert_status "a folder of the person" 1 "$st"
assert_eq "is not touched" "keep" "$(cat "$HOME/mine/notes")"
rm -rf "$DIR.previous"; mkdir -p "$DIR.previous"; echo keep >"$DIR.previous/notes"
VERITMO_NO_SETUP=1 VERITMO_VERSION=v0.8.0 run
assert_status "a .previous that is not ours" 1 "$st"
assert_eq "is not touched either" "keep" "$(cat "$DIR.previous/notes")"
rm -rf "$DIR.previous"
VERITMO_DIR="relative" VERITMO_NO_SETUP=1 run
assert_status "a relative folder" 1 "$st"

FAKE_ARM=0 VERITMO_NO_SETUP=1 run
assert_status "an Intel Mac" 1 "$st"
assert_contains "says why" "$out" "Apple Silicon"
FAKE_MACOS=13.7 VERITMO_NO_SETUP=1 run
assert_status "a macOS too old for the engines" 1 "$st"
assert_contains "says which it needs" "$out" "macOS 14"
FAKE_MACOS=14.7 VERITMO_NO_SETUP=1 VERITMO_VERSION=v0.8.0 run
assert_status "macOS 14 installs" 0 "$st"
assert_contains "and is told what needs 15" "$out" "need macOS 15"
FAKE_OS=Linux VERITMO_NO_SETUP=1 run
assert_status "another system" 1 "$st"

# cut in half, nothing runs
head -c "$(($(wc -c <"$SCRIPT") / 2))" "$SCRIPT" >"$T_DIR/half.sh"
rm -rf "$DIR"
out="$(bash --posix "$T_DIR/half.sh" 2>&1)"
assert_eq "a script cut in half installs nothing" "" "$(ls "$DIR" 2>/dev/null)"

cleanup_sandbox
pass_summary
