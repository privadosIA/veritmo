#!/usr/bin/env bash
# scripts/check-toolchain.sh
#
# Prints the version of every tool the component builds need and fails, listing what is missing, when one is not there. It is the first
# step of the trial workflows on the owner's runners (.gitea/workflows/components-*.yml), where nothing is installed by the workflow.
#
#   bash scripts/check-toolchain.sh [--cmake] [--msvc] [--cuda] [--vulkan] [--dotnet] [--go] [--nsis]
#
# Always: bash, git. --cmake: CMake (the engines need it; the services do not). --go: Go (only the release job needs it; building the engines does not). --msvc: the Visual Studio C++ compiler (cl), found with vswhere, as MSVC is not on the PATH of a shell;
# --cuda: nvcc; --vulkan: glslc; --dotnet: the .NET SDK. On Windows it also refuses a `bash` that is not Git Bash (WSL's bash.exe of
# C:\Windows\System32 answers to the same name and runs a Linux with none of these tools).
set -uo pipefail

want=(bash git)
for a in "$@"; do
    case "$a" in
        --cmake) want+=(cmake) ;;
        --go) want+=(go) ;;
        --nsis) want+=(makensis) ;;
        --msvc) want+=(cl) ;;
        --cuda) want+=(nvcc) ;;
        --vulkan) want+=(glslc) ;;
        --dotnet) want+=(dotnet) ;;
        -h|--help) sed -n '2,/^set /p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//'; exit 0 ;;
        *) echo "check-toolchain: unknown option '$a'" >&2; exit 2 ;;
    esac
done

missing=()
show() { printf '  %-8s %s\n' "$1" "$2"; }

# the first line of what a tool prints for its version flag
first() { "$@" 2>&1 | head -n1; }

echo "check-toolchain: $(uname -s)"
for t in "${want[@]}"; do
    case "$t" in
        cl)
            vswhere=""
            for v in "/c/Program Files (x86)/Microsoft Visual Studio/Installer/vswhere.exe" "C:/Program Files (x86)/Microsoft Visual Studio/Installer/vswhere.exe"; do
                [[ -x "$v" ]] && { vswhere="$v"; break; }
            done
            if command -v vswhere >/dev/null 2>&1; then vswhere="$(command -v vswhere)"; fi
            if [[ -z "$vswhere" ]]; then missing+=("cl (Visual Studio Build Tools with the C++ workload: vswhere is not there)"); continue; fi
            path="$("$vswhere" -latest -products '*' -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath 2>/dev/null | tr -d '\r' | head -n1)"
            if [[ -n "$path" ]]; then show cl "MSVC in $path"; else missing+=("cl (the C++ tools of Visual Studio are not installed)"); fi ;;
        bash)
            show bash "$(first bash --version)"
            case "$(uname -s)" in
                MINGW*|MSYS*|CYGWIN*) ;;
                Linux) if [[ -n "${WINDIR:-}${SYSTEMROOT:-}" || "$(uname -r)" == *[Mm]icrosoft* ]]; then missing+=("Git Bash (this bash is WSL's, a Linux without the Windows tools: put C:\\Program Files\\Git\\bin first)"); fi ;;
            esac ;;
        go)    if command -v go >/dev/null 2>&1; then show go "$(first go version)"; else missing+=(go); fi ;;
        git)   if command -v git >/dev/null 2>&1; then show git "$(first git --version)"; else missing+=(git); fi ;;
        cmake) if command -v cmake >/dev/null 2>&1; then show cmake "$(first cmake --version)"; else missing+=(cmake); fi ;;
        nvcc)  if command -v nvcc >/dev/null 2>&1; then show nvcc "$(nvcc --version 2>&1 | tail -n1)"; else missing+=("nvcc (the CUDA toolkit)"); fi ;;
        glslc) if command -v glslc >/dev/null 2>&1; then show glslc "$(first glslc --version)"; else missing+=("glslc (the Vulkan SDK)"); fi ;;
        makensis) if command -v makensis >/dev/null 2>&1; then show makensis "$(first makensis /VERSION)"; else missing+=("makensis (NSIS 3, https://nsis.sourceforge.io: the installer of the desktop app)"); fi ;;
        dotnet) if command -v dotnet >/dev/null 2>&1; then show dotnet "$(first dotnet --version)"; else missing+=("dotnet (the .NET SDK 10 or newer)"); fi ;;
    esac
done

if (( ${#missing[@]} )); then
    echo "check-toolchain: missing:" >&2
    printf '  - %s\n' "${missing[@]}" >&2
    exit 1
fi
echo "check-toolchain: everything is there."
