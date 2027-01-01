#!/usr/bin/env bash
# ─────────────────────────────────────────────────────────────────────────────
# build-kimodo.sh — the engine of the written movements of the figure (optional)
#
# Builds kimodo.cpp (Apache-2.0), pinned to one commit, and installs in bin/:
#   kmd-generate     loads the text encoder and the motion model once and makes a motion per request
#   kmd-encode       turns a sentence into its embedding (used on the processor when the card is too small)
#   kimodo-embedded  Veritmo's own: makes the motions from that embedding (scripts/kimodo/)
# The weights are not downloaded here: install them from the Models screen (each has a licence to accept).
#
# Variables:
#   BACKEND      vulkan (default) or cpu. kimodo.cpp has no CUDA path. The CPU build has not been measured.
#   PORTABLE=1   the CPU code does not use the instructions of this machine (published builds)
#   KIMODO_REF   another commit of kimodo.cpp
# Needs: git, cmake ≥ 3.25, a C++23 compiler; for Vulkan, glslc and the Vulkan and SPIR-V headers.
# ─────────────────────────────────────────────────────────────────────────────

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
BUILD_ROOT="${COMPONENTS_BUILD_ROOT:-${PROJECT_ROOT}}"
REPO_DIR="${BUILD_ROOT}/third_party/kimodo.cpp"
BUILD_DIR="${REPO_DIR}/build"
BIN_DIR="${BUILD_ROOT}/bin"
REPO_URL="https://github.com/localai-org/kimodo.cpp.git"
PROGRAMS=(kmd-generate kmd-encode kimodo-embedded)

BACKEND="${BACKEND:-vulkan}"
case "${BACKEND}" in
    vulkan) FLAGS=(-DKIMODO_ENABLE_VULKAN=ON) ;;
    cpu)    FLAGS=(-DKIMODO_ENABLE_VULKAN=OFF) ;;
    cuda|metal) echo "[build-kimodo] ERROR: kimodo.cpp has no ${BACKEND} build: use BACKEND=vulkan or BACKEND=cpu." >&2; exit 2 ;;
    *) echo "[build-kimodo] ERROR: BACKEND=${BACKEND} is not one of vulkan, cpu." >&2; exit 2 ;;
esac
case "$(uname -s)" in
    MINGW*|MSYS*|CYGWIN*) EXE=".exe" ;;
    *) EXE="" ;;
esac
FLAGS+=(-DCMAKE_BUILD_TYPE=Release)
. "${SCRIPT_DIR}/lib/portable-cpu.sh"
portable_ggml_flags; FLAGS+=(${PORTABLE_FLAGS[@]+"${PORTABLE_FLAGS[@]}"})

# The engine is built from KIMODO_REF, not from whatever upstream has now: what the server asks of it and what it gives were measured on that commit.
# Raising it is a deliberate change: set the new commit here, rebuild and try it (go test ./internal/music/musicmotion/gestures).
KIMODO_REF="${KIMODO_REF:-75ed52d2d3ec767a9bac79d11060b65d99f61a89}"

if [[ -e "${REPO_DIR}" && ! -d "${REPO_DIR}/.git" ]]; then
    echo "[build-kimodo] ${REPO_DIR} holds no repository (a restored build cache): cloning around it."
    mkdir -p "$(dirname "${REPO_DIR}")"
    tmp_clone="${REPO_DIR}.clone"; rm -rf "${tmp_clone}"
    git clone --recurse-submodules "${REPO_URL}" "${tmp_clone}"
    if [[ -d "${REPO_DIR}/build" ]]; then mv "${REPO_DIR}/build" "${tmp_clone}/build"; fi
    rm -rf "${REPO_DIR}"
    mv "${tmp_clone}" "${REPO_DIR}"
fi
if [[ -d "${REPO_DIR}/.git" ]]; then
    echo "[build-kimodo] Repo already present at ${REPO_DIR} — fetching."
    git -C "${REPO_DIR}" fetch --tags --force origin
else
    echo "[build-kimodo] Cloning ${REPO_URL} (recursive) …"
    mkdir -p "$(dirname "${REPO_DIR}")"
    git clone --recurse-submodules "${REPO_URL}" "${REPO_DIR}"
fi
echo "[build-kimodo] Pinning to ${KIMODO_REF}"
git -C "${REPO_DIR}" checkout --detach "${KIMODO_REF}"
git -C "${REPO_DIR}" submodule update --init --recursive

if [[ "${BACKEND}" == "vulkan" ]] && ! command -v glslc &>/dev/null && [[ -z "${VULKAN_SDK:-}" ]]; then
    echo "[build-kimodo] ERROR: BACKEND=vulkan needs the Vulkan SDK (glslc on PATH, or VULKAN_SDK set) and the SPIR-V headers." >&2
    exit 1
fi

mkdir -p "${BUILD_DIR}"
echo "[build-kimodo] cmake configure: ${FLAGS[*]}"
cmake -S "${SCRIPT_DIR}/kimodo" -B "${BUILD_DIR}" -DKIMODO_SOURCE_DIR="${REPO_DIR}" "${FLAGS[@]}"
JOBS="$(nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo "${NUMBER_OF_PROCESSORS:-4}")"
echo "[build-kimodo] cmake build (-j${JOBS}) …"
cmake --build "${BUILD_DIR}" --config Release -j "${JOBS}" --target "${PROGRAMS[@]}"

mkdir -p "${BIN_DIR}"
for prog in "${PROGRAMS[@]}"; do
    built=""
    for candidate in "${BUILD_DIR}/${prog}${EXE}" "${BUILD_DIR}/kimodo/${prog}${EXE}" "${BUILD_DIR}/Release/${prog}${EXE}" "${BUILD_DIR}/kimodo/Release/${prog}${EXE}"; do
        if [[ -x "${candidate}" ]]; then built="${candidate}"; break; fi
    done
    if [[ -z "${built}" ]]; then
        echo "[build-kimodo] ERROR: ${prog}${EXE} was not built under ${BUILD_DIR}." >&2
        exit 1
    fi
    cp -f "${built}" "${BIN_DIR}/${prog}${EXE}"
done

echo "[build-kimodo] ✓  Installed ${BIN_DIR}/kmd-generate, kmd-encode and kimodo-embedded"
echo "[build-kimodo]    Next: install the motion model and its text encoder from the Models screen."
