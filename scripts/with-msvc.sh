#!/usr/bin/env bash
# scripts/with-msvc.sh
#
# Runs a command in the environment of the Visual Studio C++ tools (cl, the Windows SDK, the CMake and Ninja that come with Visual Studio), the
# way a "Developer Command Prompt" does, from Git Bash:
#
#   bash scripts/with-msvc.sh bash scripts/build-sd.sh
#
# The Vulkan builds need it on Windows: ggml builds its Vulkan shader generator as a nested CMake project inside MSBuild, which the Visual Studio
# generator cannot configure from a plain shell ("The C compiler identification is unknown"), so those builds use Ninja, which needs cl on the PATH.
# Where it is not needed it just runs the command: off Windows, or when cl is on the PATH already (a Developer Command Prompt, or GitHub's runner).
#
# It writes a small .cmd that calls vcvars64.bat and then starts the command again in Git Bash, so the environment is the real one, not a copy.
# VSWHERE points to another vswhere.exe (the tests use it).
set -euo pipefail

[[ $# -gt 0 ]] || { sed -n '2,/^set /p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//' >&2; exit 2; }

case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) ;; *) exec "$@" ;; esac
if command -v cl >/dev/null 2>&1; then exec "$@"; fi

vswhere="${VSWHERE:-/c/Program Files (x86)/Microsoft Visual Studio/Installer/vswhere.exe}"
[[ -x "$vswhere" ]] || { echo "with-msvc: no vswhere.exe: Visual Studio (the Build Tools with the C++ workload) is not installed" >&2; exit 1; }
vs="$("$vswhere" -latest -products '*' -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath | tr -d '\r' | head -n1)"
[[ -n "$vs" ]] || { echo "with-msvc: Visual Studio has no C++ tools (install the 'Desktop development with C++' workload)" >&2; exit 1; }
vsu="${vs//\\//}"
vcvars="$vsu/VC/Auxiliary/Build/vcvars64.bat"
[[ -f "$vcvars" ]] || { echo "with-msvc: $vcvars is not there" >&2; exit 1; }

tmp="$(mktemp -d "${TMPDIR:-/tmp}/with-msvc.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT
win() { if command -v cygpath >/dev/null 2>&1; then cygpath -w "$1"; else printf '%s' "$1"; fi; }

# the command, quoted, to run again in Git Bash from the same folder
{
    echo '#!/usr/bin/env bash'
    printf 'cd %q\n' "$PWD"
    printf 'exec'; printf ' %q' "$@"; echo
} > "$tmp/inner.sh"
{
    printf '@echo off\r\n'
    printf 'call "%s" >nul\r\n' "$(win "$vcvars")"
    printf 'if errorlevel 1 exit /b 1\r\n'
    printf '"%s" --noprofile --norc "%s"\r\n' "$(win "$(command -v bash)")" "$(win "$tmp/inner.sh")"
    printf 'exit /b %%errorlevel%%\r\n'
} > "$tmp/run.cmd"

cmd.exe //c "$(win "$tmp/run.cmd")"
