#!/usr/bin/env bash
# scripts/get-whisper.sh
#
# Installs what "Take it from a video or audio" needs to read the lyrics of a song:
# whisper.cpp's whisper-cli and a Whisper model. Optional: without them only the
# lyrics extraction is missing.
#
#   bash scripts/get-whisper.sh           # the model; checks for whisper-cli
#   bash scripts/get-whisper.sh --build-only   # only builds it (no model), what the components workflow uses
#   bash scripts/get-whisper.sh --build   # also builds whisper-cli (CPU) into bin/
#
# whisper-cli is looked for in bin/ first and then in the PATH (Arch has it in
# the package whisper.cpp). The model goes to models/whisper/. Safe to re-run:
# a file that is already there with the right size is not downloaded again.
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
MODEL_DIR="${ROOT}/models/whisper"
BUILD=0
BUILD_ONLY=0
[[ "${1:-}" == "--build" ]] && BUILD=1
# --build-only: just the program, no model or weights (what the components workflow needs: the models are never published)
[[ "${1:-}" == "--build-only" ]] && { BUILD=1; BUILD_ONLY=1; }

HF="https://huggingface.co"
# name | url | size in bytes (checked after the download)
MODELS=(
    "ggml-large-v3-turbo-q5_0.bin|${HF}/ggerganov/whisper.cpp/resolve/main/ggml-large-v3-turbo-q5_0.bin|574041195"
)
[[ "${BUILD_ONLY}" == 1 ]] && MODELS=()

[[ "${BUILD_ONLY}" == 1 ]] || mkdir -p "${MODEL_DIR}"
for entry in "${MODELS[@]+"${MODELS[@]}"}"; do
    IFS='|' read -r name url size <<<"${entry}"
    dst="${MODEL_DIR}/${name}"
    if [[ -f "${dst}" && "$(size_of "${dst}")" == "${size}" ]]; then
        echo "[get-whisper] ✓  ${name} is already there"
        continue
    fi
    echo "[get-whisper] Downloading ${name} ..."
    curl -fL "${url}" -o "${dst}.part"
    got="$(size_of "${dst}.part")"
    if [[ "${got}" != "${size}" ]]; then
        rm -f "${dst}.part"
        echo "[get-whisper] ✗  ${name}: expected ${size} bytes, got ${got}: nothing installed." >&2
        exit 1
    fi
    mv "${dst}.part" "${dst}"
    echo "[get-whisper] ✓  ${name}"
done

# A whisper-cli that is there but does not start (a package built against a
# library that was later updated, e.g. libopenvino) counts as missing.
# --build-only is the build of the components release: it has to make the pinned revision into BIN_DIR, so a whisper-cli the system has does not count
# (with it the build was skipped and nothing was packed).
candidates=("${BIN_DIR}/whisper-cli${EXE}")
[[ "${BUILD_ONLY}" == 1 ]] || candidates+=("$(command -v whisper-cli 2>/dev/null || true)")
for candidate in "${candidates[@]}"; do
    if [[ -n "${candidate}" && -x "${candidate}" ]] && "${candidate}" --help >/dev/null 2>&1; then
        echo "[get-whisper] ✓  whisper-cli found: ${candidate}"
        exit 0
    fi
done

if [[ "${BUILD}" == "1" ]]; then
    for tool in git cmake; do
        command -v "${tool}" >/dev/null || { echo "[get-whisper] ✗  ${tool} is needed to build whisper-cli" >&2; exit 1; }
    done
    SRC="${BUILD_ROOT}/third_party/whisper.cpp"
    # whisper.cpp is built from one pinned commit (WHISPER_CPP_REV overrides it), never from the head of a branch.
    REV="${WHISPER_CPP_REV:-231638a0717b7822784297e5980965ffcec05810}"
    REPO="${WHISPER_CPP_REPO:-https://github.com/ggml-org/whisper.cpp.git}"
    if [[ ! -d "${SRC}/.git" ]]; then git init -q "${SRC}"; git -C "${SRC}" remote add origin "${REPO}"; fi
    if [[ "$(git -C "${SRC}" rev-parse HEAD 2>/dev/null || true)" != "${REV}" ]]; then
        git -C "${SRC}" fetch -q --depth 1 origin "${REV}" || { echo "[get-whisper] ✗  cannot fetch ${REV} of whisper.cpp" >&2; exit 1; }
        git -C "${SRC}" checkout -q --detach FETCH_HEAD
    fi
    echo "[get-whisper] whisper.cpp at $(git -C "${SRC}" rev-parse --short HEAD)"
    # Linux, macOS and Windows (Git Bash with MSVC through the CMake generator). On macOS whisper.cpp uses Metal by itself, with its
    # shader inside the program; on Linux and Windows this is the CPU build.
    flags=(-DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF)
    [[ "$(uname -s)" == "Darwin" ]] && flags+=(-DGGML_METAL_EMBED_LIBRARY=ON)
    # PORTABLE=1 (published builds): the CPU code does not use the instructions of this machine (scripts/lib/portable-cpu.sh)
    . "${SCRIPT_DIR}/lib/portable-cpu.sh"; portable_ggml_flags; flags+=(${PORTABLE_FLAGS[@]+"${PORTABLE_FLAGS[@]}"})
    cmake -S "${SRC}" -B "${SRC}/build" "${flags[@]}"
    cmake --build "${SRC}/build" --config Release -j --target whisper-cli
    built=""
    for candidate in "${SRC}/build/bin/whisper-cli${EXE}" "${SRC}/build/bin/Release/whisper-cli${EXE}"; do
        [[ -x "${candidate}" ]] && { built="${candidate}"; break; }
    done
    [[ -n "${built}" ]] || { echo "[get-whisper] ✗  whisper-cli was not built under ${SRC}/build/bin" >&2; exit 1; }
    mkdir -p "${BIN_DIR}"
    install -m 0755 "${built}" "${BIN_DIR}/whisper-cli${EXE}"
    echo "[get-whisper] ✓  Built ${BIN_DIR}/whisper-cli${EXE}"
    exit 0
fi

echo "[get-whisper] ✗  whisper-cli is not installed. Install the package (Arch: sudo pacman -S whisper.cpp)" >&2
echo "[get-whisper]    or run: bash scripts/get-whisper.sh --build" >&2
exit 1
