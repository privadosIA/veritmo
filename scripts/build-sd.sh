#!/usr/bin/env bash
# scripts/build-sd.sh
#
# ─────────────────────────────────────────────────────────────────────────────
#  NOT executed by this plan.  Run manually:
#      bash scripts/build-sd.sh
#
#  Idempotent — safe to re-run at any time.
# ─────────────────────────────────────────────────────────────────────────────
#
# What it does
#   1. Clones leejet/stable-diffusion.cpp (recursive) into third_party/ and pins it
#      to SD_REF (the version this project was measured with).
#   2. Verifies nvcc >= 12.8 (sm_120 / Blackwell requires it).
#   3. Builds with cmake  -DSD_CUDA=ON -DCMAKE_BUILD_TYPE=Release  (BACKEND=cuda, the default;
#      BACKEND=vulkan|metal|cpu pick another backend, see below). Never the deprecated -DSD_CUBLAS flag.
#   4. Copies the resulting binary to bin/sd.
#
# Centralized flag constants (single source of truth — see design.md):
#   SD_CMAKE_FLAGS  = ( -DSD_CUDA=ON  -DCMAKE_BUILD_TYPE=Release )
#   SD_BIN_TARGET   = bin/sd
#
#   If the exact flags change, update them HERE and in design.md only.
# ─────────────────────────────────────────────────────────────────────────────

set -euo pipefail

# ── Paths ────────────────────────────────────────────────────────────────────
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
# COMPONENTS_BUILD_ROOT puts the sources, the build folders and bin/ somewhere else (a persistent folder outside the workspace, as the Gitea
# trial runners do, so a second run reuses the build); unset, they are in this repository as always.
BUILD_ROOT="${COMPONENTS_BUILD_ROOT:-${PROJECT_ROOT}}"
REPO_DIR="${BUILD_ROOT}/third_party/stable-diffusion.cpp"
# SD_VARIANT builds a second, separate sd next to the first (its own sources and build folder, installed as bin/sd-<variant>): `ideogram` is the one
# that runs Ideogram 4.6 dev, which arrived in stable-diffusion.cpp after the commit bin/sd is pinned to (see SD_REF below). The first sd is not touched.
SD_VARIANT="${SD_VARIANT:-}"
SD_NAME="sd"
if [[ -n "${SD_VARIANT}" ]]; then
    REPO_DIR="${REPO_DIR}-${SD_VARIANT}"
    SD_NAME="sd-${SD_VARIANT}"
fi
BIN_DIR="${BUILD_ROOT}/bin"
REPO_URL="https://github.com/leejet/stable-diffusion.cpp.git"

# ── Backend and build flags (see design.md) ──────────────────────────────────
# BACKEND picks the ggml backend sd is built with:
#   cuda    -DSD_CUDA=ON            the default: what this project was measured with (nvcc >= 12.8 needed)
#   vulkan  -DSD_VULKAN=ON          AMD, Intel and NVIDIA cards through Vulkan (the Vulkan SDK, with glslc, needed); experimental
#   metal   -DSD_METAL=ON           Apple Silicon (macOS only)
#   cpu     -DSD_CUDA=OFF           no GPU: renders are then very slow (what scripts/install.sh --cpu-sd asks for)
# SD_CUDA=OFF, from before BACKEND existed, still means BACKEND=cpu when BACKEND is not set.
# NVCC_CCBIN names the host compiler for nvcc, as in build-acestep.sh.
# CUDA_ARCHS (e.g. "75;80;86;89;120") sets -DCMAKE_CUDA_ARCHITECTURES for a build meant to run on several cards (the published
# builds do); unset, it is read from nvidia-smi: every distinct card of this machine, so two different ones both work.
# It builds on Linux, macOS and Windows (from Git Bash, with MSVC through the CMake generator); on Windows the CMake lines the
# components workflow uses are in .github/workflows/components.yml.
BACKEND="${BACKEND:-}"
if [[ -z "${BACKEND}" ]]; then
    if [[ "${SD_CUDA:-ON}" == "OFF" ]]; then BACKEND=cpu; else BACKEND=cuda; fi
fi
case "${BACKEND}" in
    cuda)   SD_CMAKE_FLAGS=(-DSD_CUDA=ON) ;;
    vulkan) SD_CMAKE_FLAGS=(-DSD_VULKAN=ON) ;;
    metal)  SD_CMAKE_FLAGS=(-DSD_METAL=ON) ;;
    cpu)    SD_CMAKE_FLAGS=(-DSD_CUDA=OFF) ;;
    *) echo "[build-sd] ERROR: BACKEND=${BACKEND} is not one of cuda, vulkan, metal, cpu." >&2; exit 2 ;;
esac
# On macOS ggml turns Metal on by itself: a CPU build says so, or it would not be one.
if [[ "${BACKEND}" == "cpu" && "$(uname -s)" == "Darwin" ]]; then SD_CMAKE_FLAGS+=(-DGGML_METAL=OFF); fi
SD_CMAKE_FLAGS+=(-DCMAKE_BUILD_TYPE=Release)
# PORTABLE=1 (published builds): the CPU code does not use the instructions of this machine (scripts/lib/portable-cpu.sh)
. "${SCRIPT_DIR}/lib/portable-cpu.sh"
portable_ggml_flags; SD_CMAKE_FLAGS+=(${PORTABLE_FLAGS[@]+"${PORTABLE_FLAGS[@]}"})
# NVCC_CCBIN: the host compiler nvcc uses (e.g. g++-14): nvcc 12.8 accepts GCC up to 14, and a recent distribution has a newer one by default
if [[ "${BACKEND}" == "cuda" && -n "${NVCC_CCBIN:-}" ]]; then
    SD_CMAKE_FLAGS+=("-DCMAKE_CUDA_HOST_COMPILER=${NVCC_CCBIN}")
fi
# Unset, the architectures are those of EVERY card of this machine (a 4070 and a 5060 give "89;120"), as build-acestep.sh does.
ARCHS="${CUDA_ARCHS:-}"
if [[ "${BACKEND}" == "cuda" && -z "${ARCHS}" ]] && command -v nvidia-smi &>/dev/null; then
    ARCHS="$(nvidia-smi --query-gpu=compute_cap --format=csv,noheader 2>/dev/null | tr -d '. \r' | grep -E '^[0-9]+$' | sort -un | paste -sd';' - || true)"
fi
if [[ "${BACKEND}" == "cuda" && -n "${ARCHS}" ]]; then
    echo "[build-sd] CUDA architectures: ${ARCHS}"
    SD_CMAKE_FLAGS+=("-DCMAKE_CUDA_ARCHITECTURES=${ARCHS}")
fi

# The system: Windows from Git Bash or MSYS (programs end in .exe), macOS, Linux.
case "$(uname -s)" in
    MINGW*|MSYS*|CYGWIN*) EXE=".exe" ;;
    *) EXE="" ;;
esac
GENERATOR=""
if [[ -n "${EXE}" && "${BACKEND}" == "vulkan" ]]; then
    # On Windows the Visual Studio generator cannot configure the nested project that builds the Vulkan shader generator inside MSBuild ("The C
    # compiler identification is unknown"): Ninja, in the MSVC environment, can. scripts/with-msvc.sh puts cl on the PATH.
    command -v cl >/dev/null 2>&1 || { echo "[build-sd] ERROR: BACKEND=vulkan on Windows builds with Ninja in the MSVC environment: run it as  bash scripts/with-msvc.sh bash scripts/build-sd.sh" >&2; exit 1; }
    GENERATOR="Ninja"
    SD_CMAKE_FLAGS+=(-G Ninja)
fi
if [[ "${BACKEND}" == "metal" && "$(uname -s)" != "Darwin" ]]; then
    echo "[build-sd] ERROR: BACKEND=metal builds on macOS only." >&2; exit 2
fi

# ── 1. Clone / pin (idempotent) ──────────────────────────────────────────────
# sd is built from SD_REF (master-949, the version every benchmark in benchmarks/ was
# measured with), not from "whatever upstream has now": master-1010 (012c7f8) makes LTX 2.3
# write an all-white clip (the raw video that sd saves is already 255 in every frame, the
# renders and the other animation engines are fine). Raising it is a deliberate change: set
# the new commit here, rebuild, and run `python3 scripts/benchmark.py --keep --only ltx`,
# then look at the clip (the benchmark only checks that the run ends, not what it drew).
SD_REF="${SD_REF:-7867f6da4af741d4d9d5fbd6c7f1197dfb8c6e39}"
# The ideogram variant is pinned to master-1218 (1f84309), the commit that merged "feat: add Ideogram 4.6 dev support" (PR #2565, 2026-12-09).
if [[ "${SD_VARIANT}" == "ideogram" ]]; then
    SD_REF="${SD_REF_IDEOGRAM:-1f843098c1f25f432846aa7e4fc11011b53ff51c}"
fi

# A folder that is there with no repository in it holds only what a restored build cache put back (build/): git refuses to clone over it, so the clone is
# made next to it, the cache is brought in and the two are swapped. A machine with no cache never gets here.
if [[ -e "${REPO_DIR}" && ! -d "${REPO_DIR}/.git" ]]; then
    echo "[build-sd] ${REPO_DIR} holds no repository (a restored build cache): cloning around it."
    mkdir -p "$(dirname "${REPO_DIR}")"
    tmp_clone="${REPO_DIR}.clone"; rm -rf "${tmp_clone}"
    git clone "${REPO_URL}" "${tmp_clone}"
    if [[ -d "${REPO_DIR}/build" ]]; then mv "${REPO_DIR}/build" "${tmp_clone}/build"; fi
    rm -rf "${REPO_DIR}"
    mv "${tmp_clone}" "${REPO_DIR}"
fi

# The clone is NOT recursive: the submodules are those of SD_REF, not of the head of the repository. A recursive clone brings the ones the head has (thirdparty/cutlass,
# thirdparty/opus, with their own licences), the checkout of SD_REF, which does not have them, leaves them in the tree as untracked leftovers, and the packaging of
# sd finds their licences in it ("carries a licence that does not go into sd"). So: clone, check out the pin, clear what it does not track, and only then
# bring the submodules it does name.
ref=()
if [[ -d "${REPO_DIR}/.git" ]]; then
    echo "[build-sd] Repo already present at ${REPO_DIR} — fetching."
    git -C "${REPO_DIR}" fetch --tags --force origin
else
    echo "[build-sd] Cloning ${REPO_URL} …"
    mkdir -p "$(dirname "${REPO_DIR}")"
    # a variant borrows the objects of the first clone when it is there: it is a few hundred MB less to download
    if [[ -n "${SD_VARIANT}" && -d "${BUILD_ROOT}/third_party/stable-diffusion.cpp/.git" ]]; then ref=(--reference "${BUILD_ROOT}/third_party/stable-diffusion.cpp"); fi
    git clone ${ref[@]+"${ref[@]}"} "${REPO_URL}" "${REPO_DIR}"
fi
echo "[build-sd] Pinning to ${SD_REF}"
git -C "${REPO_DIR}" checkout --detach "${SD_REF}"
# what an earlier run left (the submodules of another revision, a folder of a build that stopped half-way) is not part of this revision; the build folder is kept
git -C "${REPO_DIR}" clean -ffd -e build
if [[ ${#ref[@]} -gt 0 ]]; then
    git -C "${REPO_DIR}" -c submodule.alternateLocation=superproject -c submodule.alternateErrorStrategy=info submodule update --init --recursive
else
    git -C "${REPO_DIR}" submodule update --init --recursive
fi

# ── 2. Verify the toolchain of the backend ───────────────────────────────────
if [[ "${BACKEND}" == "cpu" ]]; then
    echo "[build-sd] BACKEND=cpu: CPU-only build, no GPU toolchain needed (renders will be very slow)."
elif [[ "${BACKEND}" == "vulkan" ]]; then
    if ! command -v glslc &>/dev/null && [[ -z "${VULKAN_SDK:-}" ]]; then
        echo "[build-sd] ERROR: BACKEND=vulkan needs the Vulkan SDK (glslc on PATH, or VULKAN_SDK set)." >&2
        exit 1
    fi
    echo "[build-sd] BACKEND=vulkan (experimental: no card has run this build yet)"
elif [[ "${BACKEND}" == "metal" ]]; then
    echo "[build-sd] BACKEND=metal"
else
    if ! command -v nvcc &>/dev/null; then
        echo "[build-sd] ERROR: 'nvcc' not found in PATH." >&2
        echo "[build-sd]        Install CUDA Toolkit >= 12.8 and ensure nvcc is on PATH." >&2
        exit 1
    fi

    # Extract "X.Y" from e.g. "Cuda compilation tools, release 12.8, V12.8.61"
    NVCC_VERSION="$(nvcc --version 2>/dev/null | sed -n 's/.*release \([0-9][0-9]*\.[0-9][0-9]*\).*/\1/p' | head -n1)"
    if [[ -z "${NVCC_VERSION}" ]]; then
        echo "[build-sd] ERROR: Could not parse nvcc version from: $(nvcc --version 2>&1)" >&2
        exit 1
    fi

    NVCC_MAJOR="${NVCC_VERSION%%.*}"
    NVCC_MINOR="${NVCC_VERSION#*.}"

    if (( NVCC_MAJOR < 12 )) || { (( NVCC_MAJOR == 12 )) && (( NVCC_MINOR < 8 )); }; then
        echo "[build-sd] ERROR: nvcc ${NVCC_VERSION} is too old." >&2
        echo "[build-sd]        sm_120 (NVIDIA Blackwell) requires CUDA Toolkit >= 12.8." >&2
        echo "[build-sd]        Upgrade your CUDA installation and re-run this script." >&2
        exit 1
    fi

    echo "[build-sd] nvcc ${NVCC_VERSION} ✓  (>= 12.8 required for sm_120 / Blackwell)"
fi

# ── 3. Configure & build ─────────────────────────────────────────────────────
BUILD_DIR="${REPO_DIR}/build"
# A build folder configured with another generator (the Visual Studio one of an earlier run, or Ninja of this one) cannot be reused: start it again.
if [[ -f "${BUILD_DIR}/CMakeCache.txt" ]]; then
    cached="$(sed -n 's/^CMAKE_GENERATOR:INTERNAL=//p' "${BUILD_DIR}/CMakeCache.txt" | head -n1)"
    if { [[ "${GENERATOR}" == "Ninja" ]] && [[ "${cached}" != "Ninja" ]]; } || { [[ "${GENERATOR}" != "Ninja" ]] && [[ "${cached}" == "Ninja" ]]; }; then
        echo "[build-sd] the build folder was configured with ${cached}: starting it again"
        rm -rf "${BUILD_DIR}"
    fi
fi
mkdir -p "${BUILD_DIR}"

echo "[build-sd] cmake configure: ${SD_CMAKE_FLAGS[*]}"
cmake -S "${REPO_DIR}" -B "${BUILD_DIR}" "${SD_CMAKE_FLAGS[@]}"

JOBS="$(nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo "${NUMBER_OF_PROCESSORS:-4}")"
echo "[build-sd] cmake build (-j${JOBS}) …"
case "${VERITMO_LANG:-${LC_ALL:-${LANG:-}}}" in
    es*) echo "[build-sd] Compilando: de unos minutos a decenas de minutos, y no está colgado: el ventilador te lo confirmará." ;;
    *) echo "[build-sd] Compiling: a few minutes to tens of minutes, and it is not stuck: your fan will confirm it." ;;
esac
cmake --build "${BUILD_DIR}" --config Release -j "${JOBS}"

# ── 4. Install binary ────────────────────────────────────────────────────────
mkdir -p "${BIN_DIR}"
# Upstream renamed the CLI target from `sd` to `sd-cli` (under build/bin/);
# accept either layout.
SD_BUILT=""
# (a multi-config generator, MSVC on Windows, puts it in a Release/ folder)
for candidate in "${BUILD_DIR}/bin/sd-cli${EXE}" "${BUILD_DIR}/bin/Release/sd-cli${EXE}" "${BUILD_DIR}/bin/sd${EXE}" "${BUILD_DIR}/bin/Release/sd${EXE}" "${BUILD_DIR}/sd${EXE}"; do
    if [[ -x "${candidate}" ]]; then SD_BUILT="${candidate}"; break; fi
done
if [[ -z "${SD_BUILT}" ]]; then
    echo "[build-sd] ERROR: built binary not found under ${BUILD_DIR} (looked for bin/sd-cli, bin/sd, sd)." >&2
    exit 1
fi
cp -f "${SD_BUILT}" "${BIN_DIR}/${SD_NAME}${EXE}"
chmod +x "${BIN_DIR}/${SD_NAME}${EXE}"

echo "[build-sd] ✓  Binary installed at ${BIN_DIR}/${SD_NAME}${EXE} (${BACKEND})"