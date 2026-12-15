#!/usr/bin/env bash
# Tests of scripts/check-toolchain.sh with fake tools: it lists the versions, names every missing tool and fails, and refuses a WSL bash.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

sandbox
for t in bash head tr; do p="$(PATH="$T_REAL_PATH" command -v "$t")"; ln -sf "$p" "$T_BIN/$t"; done
SCRIPT="$TEST_REPO/scripts/check-toolchain.sh"
tools() { # stubs of git cmake go
    stub git 'echo "git version 2.43.0"'; stub cmake 'echo "cmake version 3.28.3"'; stub go 'echo "go version go1.26.0 windows/amd64"'
}
run() { out="$(bash "$SCRIPT" "$@" 2>&1)"; st=$?; }

tools
run --cmake
assert_status "the basic tools are there" 0 "$st"
assert_contains "git is listed" "$out" "git version 2.43.0"
assert_contains "cmake is listed" "$out" "cmake version 3.28.3"
assert_not_contains "go is not asked for unless it is wanted" "$out" "go1.26.0"
assert_contains "it says everything is there" "$out" "everything is there"

stub go_missing 'true'; rm -f "$T_BIN/go"
run
assert_status "no Go installed: the engines do not need it" 0 "$st"
run --go
assert_status "but Go can be asked for" 1 "$st"
assert_contains "and is named" "$out" "- go"
tools
run --go
assert_status "Go there" 0 "$st"
assert_contains "its version" "$out" "go1.26.0"
run --cuda --vulkan --dotnet
assert_status "CUDA, Vulkan and .NET missing" 1 "$st"
assert_contains "nvcc is named" "$out" "nvcc (the CUDA toolkit)"
assert_contains "glslc is named" "$out" "glslc (the Vulkan SDK)"
assert_contains "dotnet is named" "$out" "dotnet (the .NET SDK 10 or newer)"
assert_not_contains "what is there is not named as missing" "$out" "- cmake"

stub nvcc 'echo "Cuda compilation tools, release 12.8, V12.8.61"'; stub glslc 'echo "shaderc v2025.3"'; stub dotnet 'echo "10.0.100"'
run --cuda --vulkan --dotnet
assert_status "everything installed" 0 "$st"
assert_contains "the nvcc version" "$out" "release 12.8"

rm "$T_BIN/cmake"
run
assert_status "the services need no cmake" 0 "$st"
run --cmake
assert_status "a missing cmake, when it is asked for" 1 "$st"
assert_contains "named" "$out" "- cmake"

tools
run --cmake --msvc
assert_status "MSVC without vswhere" 1 "$st"
assert_contains "named" "$out" "cl (Visual Studio Build Tools"
stub vswhere 'echo "C:\\Program Files\\Microsoft Visual Studio\\2022\\BuildTools"'
run --msvc
assert_status "MSVC found with vswhere" 0 "$st"
assert_contains "its place is shown" "$out" "BuildTools"
stub vswhere 'exit 0'
run --msvc
assert_status "vswhere finds no C++ tools" 1 "$st"

# the bash of WSL answers to the same name: a Linux under Windows is refused
rm -f "$T_BIN/uname"; stub uname 'case "$1" in -s) echo Linux ;; -r) echo "5.15.153.1-microsoft-standard-WSL2" ;; esac'
run
assert_status "WSL's bash" 1 "$st"
assert_contains "says it is WSL's" "$out" "WSL"

run --nothing
assert_status "an unknown option" 2 "$st"

cleanup_sandbox
pass_summary
