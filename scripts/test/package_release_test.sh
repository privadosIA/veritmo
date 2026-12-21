#!/usr/bin/env bash
# Tests of scripts/package-release.sh with a fake `go` (it writes the file `-o` names) and a copy of the script in a sandbox repository.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

sandbox
mkdir -p "$IL_ROOT/scripts"
cp "$TEST_REPO/scripts/package-release.sh" "$TEST_REPO/scripts/version.sh" "$IL_ROOT/scripts/"
for t in tar zip unzip gzip sha256sum shasum du cut; do p="$(PATH="$T_REAL_PATH" command -v "$t" 2>/dev/null)"; [[ -n "$p" ]] && ln -sf "$p" "$T_BIN/$t"; done
echo "# no components release yet" >"$IL_ROOT/components.lock"
mkdir -p "$IL_ROOT/scripts/lib" "$IL_ROOT/scripts/test" "$IL_ROOT/docs"
echo x >"$IL_ROOT/scripts/build-sd.sh"; echo x >"$IL_ROOT/scripts/lib/portable-cpu.sh"; echo x >"$IL_ROOT/scripts/test/lib.sh"; echo x >"$IL_ROOT/scripts/sync-public.sh"; echo x >"$IL_ROOT/docs/COMPONENTS.md"
echo licence >"$IL_ROOT/LICENSE"; echo notice >"$IL_ROOT/NOTICE"
mkdir -p "$T_DIR/web/dashboard-full"; echo 3020146f >"$T_DIR/web/dashboard-full/VERSION"; echo '<html>' >"$T_DIR/web/dashboard-full/index.html"
# a components release: its manifest and the archives of two systems
mkdir -p "$T_DIR/comp"
echo '{"release": "components-2026.12.1"}' >"$T_DIR/comp/components.json"
echo a >"$T_DIR/comp/sd-linux-x64-cuda.tar.gz"; echo b >"$T_DIR/comp/whisper-cli-linux-x64-cpu.tar.gz"
echo c >"$T_DIR/comp/sd-windows-x64-cuda.tar.gz"; echo d >"$T_DIR/comp/sd-windows-x64-vulkan.tar.gz"
echo e >"$T_DIR/comp/sd-macos-arm64-metal.tar.gz"; echo f >"$T_DIR/comp/sd-windows-x64-cuda.fragment.json"
echo g >"$T_DIR/comp/audiocpp-windows-x64-cuda.tar.gz"; echo h >"$T_DIR/comp/audiocpp-linux-x64-cpu.tar.gz"
stub go 'out=""; while [[ $# -gt 0 ]]; do case "$1" in -o) out="$2"; shift ;; esac; shift; done
echo "$GOOS/$GOARCH/$CGO_ENABLED" >"'"$T_DIR"'/go-env"; echo "fake program" >"$out"'
run() { bash "$IL_ROOT/scripts/package-release.sh" "$@" 2>&1; }

# --- build flavor (no components given): the scripts and the list of what to install, no programs
out="$(run --system linux --arch x64 --web "$T_DIR/web" --out "$T_DIR/out" --version v0.1.0)"; st=$?
assert_status "packs the archive for building" 0 "$st"
assert_eq "built for linux/amd64 without CGO" "linux/amd64/0" "$(cat "$T_DIR/go-env")"
N=veritmo-v0.1.0-linux-x64-build
A="$T_DIR/out/$N.tar.gz"
list="$(tar -tzf "$A")"
assert_contains "the program is inside" "$list" "$N/veritmo"
assert_contains "the dashboard is inside" "$list" "$N/web/dashboard-full/index.html"
assert_contains "the lock of the components is inside" "$list" "$N/components.lock"
assert_contains "the build scripts are inside (the page of setup lists them)" "$list" "$N/scripts/build-sd.sh"
assert_contains "and their library" "$list" "$N/scripts/lib/portable-cpu.sh"
assert_contains "and the document about building" "$list" "$N/docs/COMPONENTS.md"
assert_not_contains "but not the tests of the scripts" "$list" "scripts/test"
assert_not_contains "nor what syncs the repositories" "$list" "sync-public.sh"
assert_not_contains "no programs travel in it" "$list" "components/"
readme="$(tar -xzOf "$A" "$N/LEEME.txt")"
assert_contains "the readme says how to start" "$readme" "./veritmo setup"
assert_contains "it says it is the one for building" "$readme" "FOR BUILDING THE PROGRAMS YOURSELF"
assert_contains "and what Linux needs, with the official links" "$readme" "https://developer.nvidia.com/cuda-downloads"
assert_contains "the checksum names the archive" "$(cat "$A.sha256")" "$N.tar.gz"

out="$(run --system windows --arch x64 --web "$T_DIR/web" --out "$T_DIR/out" --version v0.1.0 --flavor build)"; st=$?
assert_status "packs the Windows archive for building" 0 "$st"
W=veritmo-v0.1.0-windows-x64-build
readme="$(unzip -p "$T_DIR/out/$W.zip" "$W/LEEME.txt")"
assert_contains "Windows: Git for Windows, from its own site" "$readme" "https://git-scm.com/download/win"
assert_contains "Windows: Visual Studio Build Tools" "$readme" "https://visualstudio.microsoft.com/downloads/"
assert_contains "Windows: CMake" "$readme" "https://cmake.org/download/"
assert_contains "the readme uses the Windows command" "$readme" '.\veritmo.exe setup'
assert_contains "it is veritmo.exe" "$(unzip -Z1 "$T_DIR/out/$W.zip")" "$W/veritmo.exe"

out="$(run --system macos --arch arm64 --web "$T_DIR/web" --out "$T_DIR/out" --version v0.1.0 --flavor build)"; st=$?
assert_status "packs the macOS archive for building" 0 "$st"
assert_eq "built for darwin/arm64" "darwin/arm64/0" "$(cat "$T_DIR/go-env")"
assert_contains "macOS: Xcode command-line tools and Homebrew" "$(tar -xzOf "$T_DIR/out/veritmo-v0.1.0-macos-arm64-build.tar.gz" veritmo-v0.1.0-macos-arm64-build/LEEME.txt)" "xcode-select --install"

# --- ready flavor: the programs of this system come inside
out="$(run --system windows --arch x64 --web "$T_DIR/web" --out "$T_DIR/out" --version v0.1.0 --components "$T_DIR/comp")"; st=$?
assert_status "packs the archive with the programs" 0 "$st"
R=veritmo-v0.1.0-windows-x64
list="$(unzip -Z1 "$T_DIR/out/$R.zip")"
assert_contains "the manifest is inside" "$list" "$R/components/components.json"
assert_contains "the programs of Windows are inside" "$list" "$R/components/sd-windows-x64-cuda.tar.gz"
assert_contains "all its variants" "$list" "$R/components/sd-windows-x64-vulkan.tar.gz"
assert_not_contains "not the programs of another system" "$list" "sd-linux-x64"
assert_not_contains "nor of another" "$list" "sd-macos-arm64"
assert_not_contains "nor the fragments that only the assembly of the release reads" "$list" "fragment.json"
assert_not_contains "audio.cpp is too big to travel inside: setup downloads it" "$list" "audiocpp"

# --- the same on Linux (tar): audio.cpp stays out, the rest of the programs of the system come inside
out="$(run --system linux --arch x64 --web "$T_DIR/web" --out "$T_DIR/out-linux" --version v0.1.0 --components "$T_DIR/comp")"; st=$?
assert_status "packs the Linux archive with the programs" 0 "$st"
llist="$(tar -tzf "$T_DIR/out-linux/veritmo-v0.1.0-linux-x64.tar.gz")"
assert_contains "Linux: the programs are inside" "$llist" "components/sd-linux-x64-cuda.tar.gz"
assert_contains "Linux: the others too" "$llist" "components/whisper-cli-linux-x64-cpu.tar.gz"
assert_not_contains "Linux: audio.cpp is downloaded by setup" "$llist" "audiocpp"
assert_contains "Linux: the readme says why" "$(tar -xzOf "$T_DIR/out-linux/veritmo-v0.1.0-linux-x64.tar.gz" veritmo-v0.1.0-linux-x64/LEEME.txt)" "audio.cpp music engines"
assert_not_contains "no build scripts: it is the one that needs nothing" "$list" "/scripts/"
assert_contains "the readme says nothing else is needed" "$(unzip -p "$T_DIR/out/$R.zip" "$R/LEEME.txt")" "Nothing else has to be installed first"
assert_contains "the dashboard is inside" "$list" "$R/web/dashboard-full/index.html"

# when the lock names a release, the manifest inside must be that one
sum="$(sha256sum "$T_DIR/comp/components.json" 2>/dev/null || shasum -a 256 "$T_DIR/comp/components.json")"; sum="${sum%% *}"
printf '# x\ncomponents-2026.12.1 %s\n' "$sum" >"$IL_ROOT/components.lock"
out="$(run --system linux --arch x64 --web "$T_DIR/web" --out "$T_DIR/out" --version v0.1.0 --components "$T_DIR/comp")"; st=$?
assert_status "the manifest the lock names" 0 "$st"
printf '# x\ncomponents-2026.12.1 %s\n' "$(printf '0%.0s' $(seq 64))" >"$IL_ROOT/components.lock"
out="$(run --system linux --arch x64 --web "$T_DIR/web" --out "$T_DIR/out" --version v0.1.0 --components "$T_DIR/comp")"; st=$?
assert_status "another manifest than the lock's" 1 "$st"
assert_contains "says so" "$out" "is not the manifest components.lock names"
echo "# no components release yet" >"$IL_ROOT/components.lock"

out="$(run --system linux --arch arm64 --web "$T_DIR/web" --out "$T_DIR/out" --version v0.1.0 --components "$T_DIR/comp")"; st=$?
assert_status "no programs for that system" 1 "$st"
assert_contains "says which files it looked for" "$out" "holds no archive for linux arm64"
out="$(run --system linux --arch x64 --web "$T_DIR/web" --out "$T_DIR/out" --version v0.1.0 --flavor ready)"; st=$?
assert_status "ready without programs" 2 "$st"
out="$(run --system linux --arch x64 --web "$T_DIR/web" --out "$T_DIR/out" --flavor soup)"; st=$?
assert_status "an unknown flavor" 2 "$st"

# --- a relative output folder (the workflow uses one)
out="$(cd "$T_DIR" && bash "$IL_ROOT/scripts/package-release.sh" --system windows --arch x64 --web web --out rel --version v0.1.1 2>&1)"; st=$?
assert_status "a relative output folder" 0 "$st"
assert_contains "the Windows archive is in it" "$(ls "$T_DIR/rel")" "veritmo-v0.1.1-windows-x64-build.zip"

# --- refusals
out="$(run --system linux --arch x64 --web "$T_DIR/nothing" --out "$T_DIR/out" --version v0.1.0)"; st=$?
assert_status "no dashboard built" 1 "$st"
assert_contains "says to build it" "$out" "does not exist: build it first"
out="$(run --system freebsd --arch x64 --web "$T_DIR/web" --out "$T_DIR/out")"; st=$?
assert_status "a system it does not know" 2 "$st"
out="$(run --system linux --arch riscv --web "$T_DIR/web" --out "$T_DIR/out")"; st=$?
assert_status "an architecture it does not know" 2 "$st"
out="$(run --system linux)"; st=$?
assert_status "missing options" 2 "$st"
rm "$IL_ROOT/components.lock"
out="$(run --system linux --arch x64 --web "$T_DIR/web" --out "$T_DIR/out" --version v0.1.0)"; st=$?
assert_status "no components.lock" 1 "$st"

cleanup_sandbox
pass_summary
