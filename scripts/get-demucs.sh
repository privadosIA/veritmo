#!/usr/bin/env bash
# scripts/get-demucs.sh
#
# Installs what "Voice separation for the timing of the words" needs: demucs.cpp (a C++ port of Demucs v4 that runs on
# the CPU, no Python, no GPU) and the htdemucs weights. Optional: without them the words are timed from the whole mix.
#
#   bash scripts/get-demucs.sh           # the weights; checks for bin/demucs
#   bash scripts/get-demucs.sh --build-only   # only builds it (no model), what the components workflow uses
#   bash scripts/get-demucs.sh --build   # also builds the multi-threaded CLI (CPU) into bin/demucs
#
# The weights go to models/demucs/. Safe to re-run: a file that is already there with the right size and SHA-256 is not
# downloaded again, and one that does not match is deleted and the script fails naming it.
#
# demucs.cpp is built from one pinned commit (DEMUCS_CPP_REV overrides it), never from the head of a branch. The
# commit is the latest on main when this was written: 2026-11-06. It needs git, cmake, a C++17 compiler with OpenMP and
# the sources of its submodules (Eigen, libnyquist, googletest), which the script fetches. With OpenBLAS installed
# (Arch: sudo pacman -S openblas; Debian: libopenblas-openmp-dev) DEMUCS_OPENBLAS=1 builds against it.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
# COMPONENTS_BUILD_ROOT puts the sources, the build folders and bin/ somewhere else (a persistent folder outside the workspace, as the Gitea
# trial runners do, so a second run reuses the build); unset, they are in this repository as always.
BUILD_ROOT="${COMPONENTS_BUILD_ROOT:-${ROOT}}"
BIN_DIR="${BUILD_ROOT}/bin"
# size and SHA-256 of a file, with what Linux, macOS and Git Bash have
size_of() { wc -c <"$1" | tr -d ' '; }
sha256_of() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi; }
# Windows from Git Bash or MSYS: programs end in .exe
EXE=""; case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) EXE=".exe" ;; esac
MODEL_DIR="${ROOT}/models/demucs"
BUILD=0
BUILD_ONLY=0
[[ "${1:-}" == "--build" ]] && BUILD=1
# --build-only: just the program, no model or weights (what the components workflow needs: the models are never published)
[[ "${1:-}" == "--build-only" ]] && { BUILD=1; BUILD_ONLY=1; }

# name | url | size in bytes | sha256 (checked after the download)
# The pre-converted ggml weights are the ones the README of demucs.cpp points to (a Hugging Face dataset of the community);
# the Demucs weights are released under the MIT license of the Demucs repository (facebookresearch/demucs).
HF="https://huggingface.co"
MODELS=(
    "ggml-model-htdemucs-4s-f16.bin|${HF}/datasets/Retrobear/demucs.cpp/resolve/main/ggml-model-htdemucs-4s-f16.bin|83994361|72b17c42d308982ddb5069bc3bf48b81a5aac4cb6516e4366c0fa7cef6df0064"
    "ggml-model-htdemucs-6s-f16.bin|${HF}/datasets/Retrobear/demucs.cpp/resolve/main/ggml-model-htdemucs-6s-f16.bin|54855129|09704f4ceae204e56e77d5eefd6ac71d7275be81fd507e6913371d59abcee856"
)
[[ "${BUILD_ONLY}" == 1 ]] && MODELS=()

[[ "${BUILD_ONLY}" == 1 ]] || mkdir -p "${MODEL_DIR}"
for entry in "${MODELS[@]+"${MODELS[@]}"}"; do
    IFS='|' read -r name url size sha <<<"${entry}"
    dst="${MODEL_DIR}/${name}"
    if [[ -f "${dst}" ]]; then
        if [[ "$(size_of "${dst}")" == "${size}" && "$(sha256_of "${dst}")" == "${sha}" ]]; then
            echo "[get-demucs] ✓  ${name} is already there"
            continue
        fi
        rm -f "${dst}"
        echo "[get-demucs] ✗  ${name} did not match its size and SHA-256: it was deleted." >&2
        echo "[get-demucs]    Run the script again to download it." >&2
        exit 1
    fi
    echo "[get-demucs] Downloading ${name} ..."
    curl -fL "${url}" -o "${dst}.part"
    got="$(size_of "${dst}.part")"
    sum="$(sha256_of "${dst}.part")"
    if [[ "${got}" != "${size}" || "${sum}" != "${sha}" ]]; then
        rm -f "${dst}.part"
        echo "[get-demucs] ✗  ${name}: expected ${size} bytes and ${sha}, got ${got} and ${sum}: nothing installed." >&2
        exit 1
    fi
    mv "${dst}.part" "${dst}"
    echo "[get-demucs] ✓  ${name}"
done

# A demucs that is there but does not start counts as missing. It has no --version: with no arguments it prints its usage.
# --build-only is the build of the components release: it has to make the pinned revision into BIN_DIR, so a demucs the system has does not count.
candidates=("${BIN_DIR}/demucs${EXE}")
[[ "${BUILD_ONLY}" == 1 ]] || candidates+=("$(command -v demucs 2>/dev/null || true)")
for candidate in "${candidates[@]}"; do
    if [[ -n "${candidate}" && -x "${candidate}" ]] && [[ "$("${candidate}" 2>&1 || true)" == *Usage* ]]; then
        echo "[get-demucs] ✓  demucs found: ${candidate}"
        exit 0
    fi
done

if [[ "${BUILD}" == "1" ]]; then
    # Linux (g++ with OpenMP), macOS (Apple clang with libomp: brew install libomp) and Windows (Git Bash with MSVC, which has OpenMP).
    missing=()
    for tool in git cmake; do
        command -v "${tool}" >/dev/null || missing+=("${tool}")
    done
    # (on Windows the compiler is MSVC, which is not on the PATH of a shell and which CMake finds through Visual Studio by itself)
    if [[ -z "${EXE}" ]]; then command -v g++ >/dev/null || command -v c++ >/dev/null || missing+=("a C++ compiler"); fi
    omp=()
    if [[ "$(uname -s)" == "Darwin" ]]; then
        # Apple clang has no OpenMP of its own: libomp from Homebrew provides it.
        LIBOMP="$(brew --prefix libomp 2>/dev/null || true)"
        # libomp.a, so that the program does not depend on a Homebrew path at run time (it is meant to be published)
        if [[ -z "${LIBOMP}" || ! -f "${LIBOMP}/lib/libomp.a" ]]; then missing+=("libomp (brew install libomp)"); else
            ompflags="-Xpreprocessor -fopenmp -I${LIBOMP}/include"
            omp=("-DOpenMP_C_FLAGS=${ompflags}" "-DOpenMP_CXX_FLAGS=${ompflags}" -DOpenMP_C_LIB_NAMES=omp -DOpenMP_CXX_LIB_NAMES=omp
                 "-DOpenMP_omp_LIBRARY=${LIBOMP}/lib/libomp.a")
        fi
    fi
    if [[ ${#missing[@]} -gt 0 ]]; then
        echo "[get-demucs] ✗  needed to build demucs: ${missing[*]} (Arch: sudo pacman -S base-devel cmake git; Debian: sudo apt-get install build-essential cmake git)" >&2
        exit 1
    fi
    SRC="${BUILD_ROOT}/third_party/demucs.cpp"
    REV="${DEMUCS_CPP_REV:-4edae497a114de1ccb17ac9b4a2b8fc0144714d7}"
    REPO="${DEMUCS_CPP_REPO:-https://github.com/sevagh/demucs.cpp.git}"
    if [[ ! -d "${SRC}/.git" ]]; then git init -q "${SRC}"; git -C "${SRC}" remote add origin "${REPO}"; fi
    if [[ "$(git -C "${SRC}" rev-parse HEAD 2>/dev/null || true)" != "${REV}" ]]; then
        git -C "${SRC}" fetch -q --depth 1 origin "${REV}" || { echo "[get-demucs] ✗  cannot fetch ${REV} of demucs.cpp" >&2; exit 1; }
        git -C "${SRC}" checkout -q --detach FETCH_HEAD
    fi
    git -C "${SRC}" submodule update -q --init --recursive --depth 1 || { echo "[get-demucs] ✗  cannot fetch the submodules of demucs.cpp" >&2; exit 1; }
    echo "[get-demucs] demucs.cpp at $(git -C "${SRC}" rev-parse --short HEAD)"
    # The CMakeLists of demucs.cpp hard-codes the flags of GCC and clang (-Wall -Wextra, -Ofast, -march=native), which MSVC rejects at its first
    # test of the compiler: on Windows they become the MSVC ones (the OpenMP flag is added by CMake). And demucs_mt.cpp hands a std::filesystem::path
    # to a std::string parameter, which only converts on POSIX (a path is wide on Windows): .string(). Idempotent: the files are restored first.
    git -C "${SRC}" checkout -q -- CMakeLists.txt cli-apps/demucs_mt.cpp
    if [[ -n "${EXE}" ]]; then
        sed -i -e 's|^set(CMAKE_CXX_FLAGS "-Wall -Wextra")|set(CMAKE_CXX_FLAGS "/EHsc /W3")|' \
               -e 's|^set(CMAKE_CXX_FLAGS_RELEASE "-Ofast[^"]*")|set(CMAKE_CXX_FLAGS_RELEASE "/O2 /arch:AVX2")|' "${SRC}/CMakeLists.txt"
        sed -i 's|write_audio_file(target_waveform, p_target);|write_audio_file(target_waveform, p_target.string());|' "${SRC}/cli-apps/demucs_mt.cpp"
        grep -q 'p_target.string()' "${SRC}/cli-apps/demucs_mt.cpp" && grep -q '/EHsc' "${SRC}/CMakeLists.txt" && grep -q '/arch:AVX2' "${SRC}/CMakeLists.txt" \
            || { echo "[get-demucs] ✗  the compiler flags of demucs.cpp are not where the Windows patch expects them" >&2; exit 1; }
    elif [[ "${PORTABLE:-0}" == 1 ]]; then
        # PORTABLE=1 (published builds): -march=native becomes the fixed baseline of scripts/lib/portable-cpu.sh (nothing on arm64)
        . "${SCRIPT_DIR}/lib/portable-cpu.sh"
        # (not sed -i: BSD sed on macOS wants a suffix argument)
        sed "s| -march=native| $(portable_march)|" "${SRC}/CMakeLists.txt" >"${SRC}/CMakeLists.txt.new" && mv "${SRC}/CMakeLists.txt.new" "${SRC}/CMakeLists.txt"
        if grep -q -- '-march=native' "${SRC}/CMakeLists.txt"; then
            echo "[get-demucs] ✗  PORTABLE=1 but -march=native is still in the CMakeLists of demucs.cpp" >&2; exit 1
        fi
    fi
    blas=OFF
    [[ "${DEMUCS_OPENBLAS:-0}" == "1" ]] && blas=ON
    # CMake 4 refuses the minimum version of the CMakeLists of demucs.cpp and its submodules; older CMake ignores the variable.
    cmake -S "${SRC}" -B "${SRC}/build" -DCMAKE_BUILD_TYPE=Release -DUSE_OPENBLAS="${blas}" -DCMAKE_POLICY_VERSION_MINIMUM=3.5 "${omp[@]}" \
        || { echo "[get-demucs] ✗  cmake failed: a C++17 compiler with OpenMP is needed (and OpenBLAS with DEMUCS_OPENBLAS=1)" >&2; exit 1; }
    cmake --build "${SRC}/build" --config Release -j --target demucs_mt.cpp.main
    built=""
    for candidate in "${SRC}/build/demucs_mt.cpp.main${EXE}" "${SRC}/build/Release/demucs_mt.cpp.main${EXE}"; do
        [[ -x "${candidate}" ]] && { built="${candidate}"; break; }
    done
    [[ -n "${built}" ]] || { echo "[get-demucs] ✗  demucs_mt.cpp.main was not built under ${SRC}/build" >&2; exit 1; }
    mkdir -p "${BIN_DIR}"
    install -m 0755 "${built}" "${BIN_DIR}/demucs${EXE}"
    echo "[get-demucs] ✓  Built ${BIN_DIR}/demucs${EXE} (CPU, multi-threaded: demucs <model> <wav> <out dir> <threads>)"
    exit 0
fi

echo "[get-demucs] ✗  demucs is not installed. Run: bash scripts/get-demucs.sh --build" >&2
exit 1
