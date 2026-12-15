#!/usr/bin/env bash
# scripts/windows-path.sh
#
# For the trial on the owner's Windows runner (.gitea/workflows/components-windows.yml): puts on the PATH of the NEXT steps (by appending to
# $GITHUB_PATH) what a host-mode runner does not have by itself:
#   - Git Bash first, so that `bash` is never WSL's;
#   - when no CMake is installed, the one that comes with the Visual Studio Build Tools ("C++ CMake tools for Windows"), which lives inside
#     Visual Studio and is not on the PATH of a shell.
#
#   bash scripts/windows-path.sh
#
# VSWHERE points to another vswhere.exe (the tests use it).
set -uo pipefail

out="${GITHUB_PATH:?GITHUB_PATH is not set: this runs as a step of a workflow}"
add() { printf '%s\n' "$1" >> "$out"; echo "windows-path: $1"; }

add 'C:\Program Files\Git\bin'
add 'C:\Program Files\Git\usr\bin'

if command -v cmake >/dev/null 2>&1; then
    echo "windows-path: cmake is on the PATH already ($(command -v cmake))"
    exit 0
fi
vswhere="${VSWHERE:-/c/Program Files (x86)/Microsoft Visual Studio/Installer/vswhere.exe}"
[[ -x "$vswhere" ]] || { echo "windows-path: no CMake on the PATH and no vswhere to look for the one of Visual Studio" >&2; exit 0; }
vs="$("$vswhere" -latest -products '*' -property installationPath 2>/dev/null | tr -d '\r' | head -n1)"
rel='Common7/IDE/CommonExtensions/Microsoft/CMake/CMake/bin'
vsu="${vs//\\//}"   # the same path with forward slashes, for Git Bash
if [[ -n "$vs" && -x "$vsu/$rel/cmake.exe" ]]; then
    add "${vs}\\Common7\\IDE\\CommonExtensions\\Microsoft\\CMake\\CMake\\bin"
else
    echo "windows-path: no CMake on the PATH, and none with Visual Studio either (install 'C++ CMake tools for Windows' or CMake itself)" >&2
fi
exit 0
