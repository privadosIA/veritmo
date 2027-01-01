#!/usr/bin/env bash
# Tests of the BACKEND of scripts/build-sd.sh and scripts/build-acestep.sh with a fake git, cmake and nvcc: the flags each backend
# passes to CMake (cuda is what it always was), what each needs, and the names of the files on Windows. Nothing is built.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
# the flags compared are those of a build with no host compiler named: whoever runs the tests may have one in their environment
unset NVCC_CCBIN

setup() { # script
    sandbox
    mkdir -p "$IL_ROOT/scripts"
    cp "$TEST_REPO/scripts/$1" "$IL_ROOT/scripts/$1"
    mkdir -p "$IL_ROOT/scripts/lib"; cp "$TEST_REPO/scripts/lib/portable-cpu.sh" "$IL_ROOT/scripts/lib/"
    CALLS="$T_DIR/calls"; : >"$CALLS"; export CALLS
    stub git 'if [[ " $* " == *" clone "* ]]; then mkdir -p "${@: -1}/.git"; fi; exit 0'
    stub cmake 'echo "cmake $*" >>"$CALLS"
if [[ "$1" == --build ]]; then
  d="$2"; mkdir -p "$d/bin" "$d/bin/Release"
  for f in bin/sd-cli bin/Release/sd-cli.exe ace-lm ace-synth ace-server ace-lm.exe ace-synth.exe ace-server.exe; do printf "#!/bin/sh\n" >"$d/$f"; chmod +x "$d/$f"; done
  touch "$d/libggml.so.1" "$d/libggml.dylib" "$d/ggml.dll"
fi'
    stub nvcc 'echo "Cuda compilation tools, release 12.8, V12.8.61"'
    rm -f "$T_BIN/uname" "$T_BIN/nproc"
    stub uname 'if [[ "${1:-}" == -m ]]; then echo "${FAKE_MACHINE:-x86_64}"; else echo "${FAKE_UNAME:-Linux}"; fi'
    stub nproc 'echo 2'
    for t in paste tr; do ln -sf "$(PATH="$T_REAL_PATH" command -v "$t")" "$T_BIN/$t"; done
}
configure() { grep -m1 -- '-S ' "$CALLS" | sed 's#-S [^ ]* -B [^ ]* ##'; }

# --- build-sd.sh ------------------------------------------------------------------------------
setup build-sd.sh
out="$(bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_status "cuda by default" 0 "$st"
assert_eq "the flags are the ones it always had" "cmake -DSD_CUDA=ON -DCMAKE_BUILD_TYPE=Release" "$(configure)"
assert_eq "bin/sd is installed" "yes" "$([[ -x $IL_ROOT/bin/sd ]] && echo yes)"
cleanup_sandbox

setup build-sd.sh; rm "$T_BIN/nvcc"
out="$(BACKEND=cuda bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_status "cuda without nvcc" 1 "$st"
assert_contains "says nvcc is missing" "$out" "'nvcc' not found"
out="$(BACKEND=cpu bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_status "cpu needs no nvcc" 0 "$st"
assert_eq "cpu flags" "cmake -DSD_CUDA=OFF -DCMAKE_BUILD_TYPE=Release" "$(configure)"
: >"$CALLS"
out="$(SD_CUDA=OFF bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_status "SD_CUDA=OFF, the old way" 0 "$st"
assert_eq "SD_CUDA=OFF is the cpu build" "cmake -DSD_CUDA=OFF -DCMAKE_BUILD_TYPE=Release" "$(configure)"
cleanup_sandbox

setup build-sd.sh
out="$(BACKEND=vulkan bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_status "vulkan without the SDK" 1 "$st"
assert_contains "asks for the Vulkan SDK" "$out" "needs the Vulkan SDK"
stub glslc 'echo glslc'
: >"$CALLS"
out="$(BACKEND=vulkan bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_status "vulkan with glslc" 0 "$st"
assert_eq "vulkan flags" "cmake -DSD_VULKAN=ON -DCMAKE_BUILD_TYPE=Release" "$(configure)"
assert_contains "says it is experimental" "$out" "experimental"
cleanup_sandbox

setup build-sd.sh
out="$(BACKEND=metal bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_status "metal on Linux" 2 "$st"
assert_contains "says macOS only" "$out" "macOS only"
: >"$CALLS"
out="$(FAKE_UNAME=Darwin BACKEND=metal bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_status "metal on macOS" 0 "$st"
assert_eq "metal flags" "cmake -DSD_METAL=ON -DCMAKE_BUILD_TYPE=Release" "$(configure)"
: >"$CALLS"
out="$(FAKE_UNAME=Darwin BACKEND=cpu bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_eq "a cpu build on macOS turns Metal off" "cmake -DSD_CUDA=OFF -DGGML_METAL=OFF -DCMAKE_BUILD_TYPE=Release" "$(configure)"
out="$(BACKEND=opencl bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_status "an unknown backend" 2 "$st"
cleanup_sandbox

setup build-sd.sh
out="$(CUDA_ARCHS='75;80;86;89;120' bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_eq "published builds name the architectures" "cmake -DSD_CUDA=ON -DCMAKE_BUILD_TYPE=Release -DCMAKE_CUDA_ARCHITECTURES=75;80;86;89;120" "$(configure)"
: >"$CALLS"
out="$(CUDA_ARCHS='75;80' BACKEND=cpu bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"
assert_not_contains "architectures only matter for cuda" "$(configure)" "CUDA_ARCHITECTURES"
rm -rf "$IL_ROOT/bin"
out="$(FAKE_UNAME=MINGW64_NT-10.0 BACKEND=cpu bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_status "Windows, from Git Bash" 0 "$st"
assert_eq "the program ends in .exe, found under Release/" "yes" "$([[ -x $IL_ROOT/bin/sd.exe ]] && echo yes)"
cleanup_sandbox

setup build-sd.sh
out="$(NVCC_CCBIN=g++-14 bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"
assert_eq "NVCC_CCBIN names the host compiler of nvcc" "cmake -DSD_CUDA=ON -DCMAKE_BUILD_TYPE=Release -DCMAKE_CUDA_HOST_COMPILER=g++-14" "$(configure)"
: >"$CALLS"
out="$(NVCC_CCBIN=g++-14 BACKEND=cpu bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"
assert_not_contains "and only for cuda builds" "$(configure)" "CUDA_HOST_COMPILER"
cleanup_sandbox

# --- build-acestep.sh -------------------------------------------------------------------------
setup build-acestep.sh
out="$(bash "$IL_ROOT/scripts/build-acestep.sh" 2>&1)"; st=$?
assert_status "acestep, cuda by default" 0 "$st"
assert_eq "the flags are the ones it always had" "cmake -DGGML_CUDA=ON -DCMAKE_BUILD_TYPE=Release" "$(configure)"
assert_eq "the programs are installed" "yes" "$([[ -x $IL_ROOT/bin/acestep/ace-lm && -x $IL_ROOT/bin/ace-server ]] && echo yes)"
assert_eq "with their libraries" "yes" "$([[ -e $IL_ROOT/bin/acestep/libggml.so.1 ]] && echo yes)"
cleanup_sandbox

setup build-acestep.sh; rm "$T_BIN/nvcc"
out="$(BACKEND=cpu bash "$IL_ROOT/scripts/build-acestep.sh" 2>&1)"; st=$?
assert_status "acestep cpu needs no nvcc" 0 "$st"
assert_eq "acestep cpu flags" "cmake -DCMAKE_BUILD_TYPE=Release" "$(configure)"
: >"$CALLS"
out="$(BACKEND=vulkan bash "$IL_ROOT/scripts/build-acestep.sh" 2>&1)"; st=$?
assert_status "acestep vulkan without the SDK" 1 "$st"
stub glslc 'echo glslc'
out="$(BACKEND=vulkan bash "$IL_ROOT/scripts/build-acestep.sh" 2>&1)"; st=$?
assert_eq "acestep vulkan flags" "cmake -DGGML_VULKAN=ON -DCMAKE_BUILD_TYPE=Release" "$(configure)"
: >"$CALLS"
out="$(FAKE_UNAME=Darwin BACKEND=metal bash "$IL_ROOT/scripts/build-acestep.sh" 2>&1)"; st=$?
assert_eq "acestep metal flags" "cmake -DGGML_METAL=ON -DCMAKE_BUILD_TYPE=Release" "$(configure)"
assert_eq "the macOS libraries are copied" "yes" "$([[ -e $IL_ROOT/bin/acestep/libggml.dylib ]] && echo yes)"
out="$(FAKE_UNAME=Linux BACKEND=metal bash "$IL_ROOT/scripts/build-acestep.sh" 2>&1)"; st=$?
assert_status "acestep metal on Linux" 2 "$st"
rm -rf "$IL_ROOT/bin"
out="$(FAKE_UNAME=MINGW64_NT-10.0 BACKEND=cpu bash "$IL_ROOT/scripts/build-acestep.sh" 2>&1)"; st=$?
assert_status "acestep on Windows" 0 "$st"
assert_eq "the .exe programs and the .dll libraries" "yes" "$([[ -x $IL_ROOT/bin/acestep/ace-lm.exe && -e $IL_ROOT/bin/acestep/ggml.dll ]] && echo yes)"
cleanup_sandbox

# --- COMPONENTS_BUILD_ROOT: a persistent runner builds outside the workspace ---------------------------------------------------------
setup build-sd.sh
out="$(COMPONENTS_BUILD_ROOT="$T_DIR/persistent/sd-cpu/rev" BACKEND=cpu bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_status "build in another root" 0 "$st"
assert_eq "bin/sd is there, outside the workspace" "yes" "$([[ -x $T_DIR/persistent/sd-cpu/rev/bin/sd ]] && echo yes)"
assert_eq "and the workspace holds no file of the build" "0" "$(find "$IL_ROOT/bin" "$IL_ROOT/third_party" -type f 2>/dev/null | wc -l | tr -d ' ')"
assert_eq "the sources were cloned there" "yes" "$([[ -d $T_DIR/persistent/sd-cpu/rev/third_party/stable-diffusion.cpp/.git ]] && echo yes)"
cleanup_sandbox

setup build-acestep.sh
out="$(COMPONENTS_BUILD_ROOT="$T_DIR/persistent/acestep-cpu/rev" BACKEND=cpu bash "$IL_ROOT/scripts/build-acestep.sh" 2>&1)"; st=$?
assert_status "acestep in another root" 0 "$st"
assert_eq "its programs are there" "yes" "$([[ -x $T_DIR/persistent/acestep-cpu/rev/bin/acestep/ace-lm && -x $T_DIR/persistent/acestep-cpu/rev/bin/ace-server ]] && echo yes)"
assert_eq "the workspace holds no file of it" "0" "$(find "$IL_ROOT/bin" -type f 2>/dev/null | wc -l | tr -d ' ')"
cleanup_sandbox

# --- Vulkan on Windows: Ninja, in the MSVC environment ----------------------------------------------------------------------------
for script in build-sd.sh build-acestep.sh; do
    setup "$script"
    stub glslc 'echo glslc'
    out="$(FAKE_UNAME=MINGW64_NT-10.0 BACKEND=vulkan bash "$IL_ROOT/scripts/$script" 2>&1)"; st=$?
    assert_status "$script: Windows Vulkan without cl on the PATH" 1 "$st"
    assert_contains "$script: it says to use with-msvc.sh" "$out" "bash scripts/with-msvc.sh"
    stub cl 'echo cl'
    : >"$CALLS"
    out="$(FAKE_UNAME=MINGW64_NT-10.0 BACKEND=vulkan bash "$IL_ROOT/scripts/$script" 2>&1)"; st=$?
    assert_status "$script: Windows Vulkan with cl" 0 "$st"
    assert_contains "$script: Ninja is the generator" "$(configure)" "-G Ninja"
    : >"$CALLS"
    out="$(FAKE_UNAME=MINGW64_NT-10.0 BACKEND=cpu bash "$IL_ROOT/scripts/$script" 2>&1)"; st=$?
    assert_not_contains "$script: the Visual Studio generator stays for the other backends" "$(configure)" "Ninja"
    cleanup_sandbox
done

# a build folder of the Visual Studio generator is started again for Ninja
setup build-sd.sh; stub glslc 'echo glslc'; stub cl 'echo cl'
mkdir -p "$IL_ROOT/third_party/stable-diffusion.cpp/build/stale" "$IL_ROOT/third_party/stable-diffusion.cpp/.git"
printf 'CMAKE_GENERATOR:INTERNAL=Visual Studio 17 2022\n' >"$IL_ROOT/third_party/stable-diffusion.cpp/build/CMakeCache.txt"
out="$(FAKE_UNAME=MINGW64_NT-10.0 BACKEND=vulkan bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_contains "the old build folder is dropped" "$out" "configured with Visual Studio 17 2022: starting it again"
assert_eq "its files are gone" "no" "$([[ -e $IL_ROOT/third_party/stable-diffusion.cpp/build/stale ]] && echo yes || echo no)"
cleanup_sandbox


# --- PORTABLE=1: the published builds do not use the instructions of the machine that builds them (5c.1) ---
x86='-DGGML_NATIVE=OFF -DGGML_AVX=ON -DGGML_AVX2=ON -DGGML_FMA=ON -DGGML_F16C=ON -DGGML_BMI2=ON -DGGML_AVX512=OFF'
setup build-sd.sh
out="$(PORTABLE=1 BACKEND=cpu bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"; st=$?
assert_status "sd portable build" 0 "$st"
assert_eq "sd: the x86-64-v3 baseline reaches CMake" "cmake -DSD_CUDA=OFF -DCMAKE_BUILD_TYPE=Release $x86" "$(configure)"
: >"$CALLS"; out="$(FAKE_MACHINE=arm64 FAKE_UNAME=Darwin PORTABLE=1 BACKEND=metal bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"
assert_eq "sd on Apple Silicon: no native, no x86 flags" "cmake -DSD_METAL=ON -DCMAKE_BUILD_TYPE=Release -DGGML_NATIVE=OFF" "$(configure)"
: >"$CALLS"; out="$(BACKEND=cpu bash "$IL_ROOT/scripts/build-sd.sh" 2>&1)"
assert_not_contains "sd: a local build keeps native (no PORTABLE)" "$(configure)" "GGML_NATIVE"
cleanup_sandbox
setup build-acestep.sh
out="$(PORTABLE=1 BACKEND=cpu bash "$IL_ROOT/scripts/build-acestep.sh" 2>&1)"; st=$?
assert_status "acestep portable build" 0 "$st"
assert_eq "acestep: the x86-64-v3 baseline reaches CMake" "cmake -DCMAKE_BUILD_TYPE=Release $x86" "$(configure)"
cleanup_sandbox
pass_summary
