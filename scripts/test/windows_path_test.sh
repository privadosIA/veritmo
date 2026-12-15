#!/usr/bin/env bash
# Tests of scripts/windows-path.sh with a fake vswhere and a fake Visual Studio folder.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

sandbox
for t in head tr cat; do p="$(PATH="$T_REAL_PATH" command -v "$t")"; ln -sf "$p" "$T_BIN/$t"; done
SCRIPT="$TEST_REPO/scripts/windows-path.sh"
VS="$T_DIR/vs/BuildTools"
mkdir -p "$VS/Common7/IDE/CommonExtensions/Microsoft/CMake/CMake/bin"
printf '#!/bin/sh\n' > "$VS/Common7/IDE/CommonExtensions/Microsoft/CMake/CMake/bin/cmake.exe"; chmod +x "$VS/Common7/IDE/CommonExtensions/Microsoft/CMake/CMake/bin/cmake.exe"
printf '#!/bin/sh\necho "%s"\n' "$VS" > "$T_DIR/vswhere"; chmod +x "$T_DIR/vswhere"
export GITHUB_PATH="$T_DIR/github_path"
run() { : >"$GITHUB_PATH"; out="$(VSWHERE="$T_DIR/vswhere" bash "$SCRIPT" 2>&1)"; st=$?; path="$(cat "$GITHUB_PATH")"; }

run
assert_status "no CMake installed, Visual Studio has one" 0 "$st"
assert_contains "Git Bash goes first" "$(printf '%s\n' "$path" | sed -n '1p')" 'C:\Program Files\Git\bin'
assert_contains "and its usr/bin" "$path" 'C:\Program Files\Git\usr\bin'
assert_contains "the CMake of Visual Studio is added" "$path" 'CommonExtensions\Microsoft\CMake\CMake\bin'

stub cmake 'echo cmake'
run
assert_status "a CMake of its own" 0 "$st"
assert_not_contains "then Visual Studio's is not added" "$path" "CMake"
assert_contains "and it says so" "$out" "cmake is on the PATH already"
rm "$T_BIN/cmake"

rm -rf "$VS/Common7"
run
assert_status "Visual Studio without the CMake tools" 0 "$st"
assert_not_contains "nothing is added for CMake" "$path" "CMake"
assert_contains "it says what to install" "$out" "C++ CMake tools for Windows"

out="$(env -u GITHUB_PATH bash "$SCRIPT" 2>&1)"; st=$?
assert_status "outside a workflow" 1 "$st"

cleanup_sandbox
pass_summary
