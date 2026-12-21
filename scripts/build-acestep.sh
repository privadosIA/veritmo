#!/usr/bin/env bash
# scripts/build-acestep.sh
#
# ─────────────────────────────────────────────────────────────────────────────
#  NOT executed by any plan.  Run manually:
#      bash scripts/build-acestep.sh
#
#  Idempotent — safe to re-run at any time.
# ─────────────────────────────────────────────────────────────────────────────
#
# What it does
#   1. Clones ServeurpersoCom/acestep.cpp (recursive) into third_party/ and pins it
#      to ACESTEP_REF (the version this project was measured with).
#   2. Verifies nvcc and picks a host compiler nvcc accepts.
#   3. Builds with cmake  -DGGML_CUDA=ON -DCMAKE_BUILD_TYPE=Release  (BACKEND=cuda, the default)
#      for the compute capabilities of the installed GPUs. BACKEND=vulkan|metal|cpu pick another backend.
#   4. Installs bin/acestep/{ace-lm,ace-synth,ace-server} with the ggml shared libraries
#      they link, and one-line wrappers bin/ace-lm, bin/ace-synth and bin/ace-server that set
#      LD_LIBRARY_PATH, so the orchestrator finds both programs on PATH.
#
# Models are NOT downloaded here: install a music bundle from the Models
# screen (Music tab) or  POST /api/downloads {"id": "<catalog id>"}  into
# models/music/.
#
# Environment
#   BACKEND      cuda (default), vulkan (the Vulkan SDK with glslc; experimental), metal (macOS only) or cpu.
#                Builds on Linux, macOS and Windows (Git Bash with MSVC through the CMake generator; the CMake lines
#                of the components workflow are in .github/workflows/components.yml).
#   NVCC_CCBIN   host compiler for nvcc (e.g. g++-13).  Rolling-release
#                distros (CachyOS/Arch with GCC 16) need an older one than the
#                system default; when unset the script tries g++-13, g++-14
#                and g++-15 if the system compiler is GCC >= 16.
#   CUDA_ARCHS   semicolon-separated architectures (e.g. "89;120"); when unset
#                it is read from nvidia-smi. The published builds set "75;80;86;89;120".
# ─────────────────────────────────────────────────────────────────────────────

set -euo pipefail

# ── Paths ────────────────────────────────────────────────────────────────────
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
# COMPONENTS_BUILD_ROOT puts the sources, the build folders and bin/ somewhere else (a persistent folder outside the workspace, as the Gitea
# trial runners do, so a second run reuses the build); unset, they are in this repository as always.
BUILD_ROOT="${COMPONENTS_BUILD_ROOT:-${PROJECT_ROOT}}"
REPO_DIR="${BUILD_ROOT}/third_party/acestep.cpp"
BUILD_DIR="${REPO_DIR}/build"
BIN_DIR="${BUILD_ROOT}/bin"
LIB_DIR="${BIN_DIR}/acestep"
REPO_URL="https://github.com/ServeurpersoCom/acestep.cpp.git"

# ── Centralized build flags ──────────────────────────────────────────────────
BACKEND="${BACKEND:-cuda}"
case "${BACKEND}" in
    cuda)   ACE_CMAKE_FLAGS=(-DGGML_CUDA=ON) ;;
    vulkan) ACE_CMAKE_FLAGS=(-DGGML_VULKAN=ON) ;;
    metal)  ACE_CMAKE_FLAGS=(-DGGML_METAL=ON) ;;
    cpu)    ACE_CMAKE_FLAGS=() ;;
    *) echo "[build-acestep] ERROR: BACKEND=${BACKEND} is not one of cuda, vulkan, metal, cpu." >&2; exit 2 ;;
esac
# The system: Windows from Git Bash or MSYS (programs end in .exe and the libraries are .dll), macOS (.dylib), Linux (.so).
case "$(uname -s)" in
    MINGW*|MSYS*|CYGWIN*) EXE=".exe"; SHLIB="dll" ;;
    Darwin) EXE=""; SHLIB="dylib" ;;
    *) EXE=""; SHLIB="so" ;;
esac
GENERATOR=""
if [[ -n "${EXE}" && "${BACKEND}" == "vulkan" ]]; then
    # On Windows the Visual Studio generator cannot configure the nested project that builds the Vulkan shader generator inside MSBuild ("The C
    # compiler identification is unknown"): Ninja, in the MSVC environment, can. scripts/with-msvc.sh puts cl on the PATH.
    command -v cl >/dev/null 2>&1 || { echo "[build-acestep] ERROR: BACKEND=vulkan on Windows builds with Ninja in the MSVC environment: run it as  bash scripts/with-msvc.sh bash scripts/build-acestep.sh" >&2; exit 1; }
    GENERATOR="Ninja"
    ACE_CMAKE_FLAGS+=(-G Ninja)
fi
if [[ "${BACKEND}" == "metal" && "$(uname -s)" != "Darwin" ]]; then
    echo "[build-acestep] ERROR: BACKEND=metal builds on macOS only." >&2; exit 2
fi
# On macOS ggml turns Metal on by itself: a CPU build says so, or it would not be one.
if [[ "${BACKEND}" == "cpu" && "$(uname -s)" == "Darwin" ]]; then ACE_CMAKE_FLAGS+=(-DGGML_METAL=OFF); fi
ACE_CMAKE_FLAGS+=(-DCMAKE_BUILD_TYPE=Release)
# PORTABLE=1 (published builds): the CPU code does not use the instructions of this machine (scripts/lib/portable-cpu.sh)
. "${SCRIPT_DIR}/lib/portable-cpu.sh"
portable_ggml_flags; ACE_CMAKE_FLAGS+=(${PORTABLE_FLAGS[@]+"${PORTABLE_FLAGS[@]}"})
ACE_PROGRAMS=(ace-lm ace-synth ace-server)

# ── 1. Clone / pin (idempotent) ──────────────────────────────────────────────
# The engine is built from ACESTEP_REF, not from "whatever upstream has now":
# the request fields, model names and output naming this project relies on were
# measured on that version (upstream's own docs have been wrong about them
# before). Raising it is a deliberate change: set the new commit here, rebuild,
# and run the smoke test (go test ./internal/music/music).
ACESTEP_REF="${ACESTEP_REF:-d881ad2c080bac65cc73cb3bbcc831f79462b98b}"

# A folder that is there with no repository in it holds only what a restored build cache put back (build/): git refuses to clone over it, so the clone is
# made next to it, the cache is brought in and the two are swapped. A machine with no cache never gets here.
if [[ -e "${REPO_DIR}" && ! -d "${REPO_DIR}/.git" ]]; then
    echo "[build-acestep] ${REPO_DIR} holds no repository (a restored build cache): cloning around it."
    mkdir -p "$(dirname "${REPO_DIR}")"
    tmp_clone="${REPO_DIR}.clone"; rm -rf "${tmp_clone}"
    git clone --recurse-submodules "${REPO_URL}" "${tmp_clone}"
    if [[ -d "${REPO_DIR}/build" ]]; then mv "${REPO_DIR}/build" "${tmp_clone}/build"; fi
    rm -rf "${REPO_DIR}"
    mv "${tmp_clone}" "${REPO_DIR}"
fi

if [[ -d "${REPO_DIR}/.git" ]]; then
    echo "[build-acestep] Repo already present at ${REPO_DIR} — fetching."
    git -C "${REPO_DIR}" fetch --tags --force origin
else
    echo "[build-acestep] Cloning ${REPO_URL} (recursive) …"
    mkdir -p "$(dirname "${REPO_DIR}")"
    git clone --recurse-submodules "${REPO_URL}" "${REPO_DIR}"
fi
echo "[build-acestep] Pinning to ${ACESTEP_REF}"
git -C "${REPO_DIR}" checkout --detach "${ACESTEP_REF}"
git -C "${REPO_DIR}" submodule update --init --recursive

# ── 2. The toolchain of the backend (nvcc and a host compiler it accepts, for CUDA) ──
if [[ "${BACKEND}" == "vulkan" ]]; then
    if ! command -v glslc &>/dev/null && [[ -z "${VULKAN_SDK:-}" ]]; then
        echo "[build-acestep] ERROR: BACKEND=vulkan needs the Vulkan SDK (glslc on PATH, or VULKAN_SDK set)." >&2
        exit 1
    fi
    echo "[build-acestep] BACKEND=vulkan (experimental: no card has run this build yet)"
elif [[ "${BACKEND}" == "cuda" ]]; then
    if ! command -v nvcc &>/dev/null; then
        echo "[build-acestep] ERROR: 'nvcc' not found in PATH." >&2
        echo "[build-acestep]        Install the CUDA Toolkit and put nvcc on PATH." >&2
        exit 1
    fi
    echo "[build-acestep] $(nvcc --version | tail -n1)"

    CCBIN="${NVCC_CCBIN:-}"
    if [[ -z "${CCBIN}" ]]; then
        GCC_MAJOR="$(gcc -dumpversion 2>/dev/null | cut -d. -f1 || echo 0)"
        if (( GCC_MAJOR >= 16 )); then
            for candidate in g++-13 g++-14 g++-15; do
                if command -v "${candidate}" &>/dev/null; then CCBIN="${candidate}"; break; fi
            done
            if [[ -z "${CCBIN}" ]]; then
                echo "[build-acestep] ERROR: GCC ${GCC_MAJOR} is too new for nvcc and no g++-13/14/15 was found." >&2
                echo "[build-acestep]        Install an older GCC and re-run with NVCC_CCBIN=g++-13." >&2
                exit 1
            fi
        fi
    fi
    if [[ -n "${CCBIN}" ]]; then
        echo "[build-acestep] nvcc host compiler: ${CCBIN}"
        ACE_CMAKE_FLAGS+=("-DCMAKE_CUDA_HOST_COMPILER=${CCBIN}")
    fi
else
    echo "[build-acestep] BACKEND=${BACKEND}"
fi

# ── 3. Architectures, configure & build ──────────────────────────────────────
ARCHS="${CUDA_ARCHS:-}"
[[ "${BACKEND}" == "cuda" ]] || ARCHS=""
if [[ "${BACKEND}" == "cuda" && -z "${ARCHS}" ]] && command -v nvidia-smi &>/dev/null; then
    ARCHS="$(nvidia-smi --query-gpu=compute_cap --format=csv,noheader | tr -d '. ' | sort -un | paste -sd';' -)"
fi
if [[ -n "${ARCHS}" ]]; then
    echo "[build-acestep] CUDA architectures: ${ARCHS}"
    ACE_CMAKE_FLAGS+=("-DCMAKE_CUDA_ARCHITECTURES=${ARCHS}")
fi

# A build folder configured with another generator (the Visual Studio one of an earlier run, or Ninja of this one) cannot be reused: start it again.
if [[ -f "${BUILD_DIR}/CMakeCache.txt" ]]; then
    cached="$(sed -n 's/^CMAKE_GENERATOR:INTERNAL=//p' "${BUILD_DIR}/CMakeCache.txt" | head -n1)"
    if { [[ "${GENERATOR}" == "Ninja" ]] && [[ "${cached}" != "Ninja" ]]; } || { [[ "${GENERATOR}" != "Ninja" ]] && [[ "${cached}" == "Ninja" ]]; }; then
        echo "[build-acestep] the build folder was configured with ${cached}: starting it again"
        rm -rf "${BUILD_DIR}"
    fi
fi
mkdir -p "${BUILD_DIR}"
echo "[build-acestep] cmake configure: ${ACE_CMAKE_FLAGS[*]}"
cmake -S "${REPO_DIR}" -B "${BUILD_DIR}" "${ACE_CMAKE_FLAGS[@]}"

JOBS="$(nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo "${NUMBER_OF_PROCESSORS:-4}")"
echo "[build-acestep] cmake build (-j${JOBS}) …"
case "${VERITMO_LANG:-${LC_ALL:-${LANG:-}}}" in
    es*) echo "[build-acestep] Compilando: de unos minutos a decenas de minutos, y no está colgado: el ventilador te lo confirmará." ;;
    *) echo "[build-acestep] Compiling: a few minutes to tens of minutes, and it is not stuck: your fan will confirm it." ;;
esac
cmake --build "${BUILD_DIR}" --config Release -j "${JOBS}"

# ── 4. Install programs, libraries and wrappers ──────────────────────────────
mkdir -p "${LIB_DIR}"
for prog in "${ACE_PROGRAMS[@]}"; do
    # (a multi-config generator, MSVC on Windows, puts the programs in a Release/ folder)
    built=""
    for candidate in "${BUILD_DIR}/${prog}${EXE}" "${BUILD_DIR}/Release/${prog}${EXE}"; do
        if [[ -x "${candidate}" ]]; then built="${candidate}"; break; fi
    done
    if [[ -z "${built}" ]]; then
        echo "[build-acestep] ERROR: ${BUILD_DIR}/${prog}${EXE} was not built." >&2
        exit 1
    fi
    cp -f "${built}" "${LIB_DIR}/${prog}${EXE}"
done
# The programs link ggml dynamically; copy the libraries beside them (versioned .so files on Linux).
shopt -s nullglob
libs=("${BUILD_DIR}"/libggml*."${SHLIB}"* "${BUILD_DIR}"/libggml*"${SHLIB}" "${BUILD_DIR}"/ggml*.dll "${BUILD_DIR}"/Release/ggml*.dll "${BUILD_DIR}"/bin/ggml*.dll "${BUILD_DIR}"/bin/Release/ggml*.dll)
shopt -u nullglob
# one by one: the patterns overlap (a .so matches two of them) and cp warns when a source is named twice
for lib in "${libs[@]+"${libs[@]}"}"; do cp -fP "$lib" "${LIB_DIR}/"; done

for prog in "${ACE_PROGRAMS[@]}"; do
    cat > "${BIN_DIR}/${prog}" <<WRAP
#!/usr/bin/env bash
# Generated by scripts/build-acestep.sh
HERE="\$(cd "\$(dirname "\${BASH_SOURCE[0]}")" && pwd)/acestep"
export LD_LIBRARY_PATH="\${HERE}\${LD_LIBRARY_PATH:+:\${LD_LIBRARY_PATH}}"
export DYLD_LIBRARY_PATH="\${HERE}\${DYLD_LIBRARY_PATH:+:\${DYLD_LIBRARY_PATH}}"
exec "\${HERE}/${prog}${EXE}" "\$@"
WRAP
    chmod +x "${BIN_DIR}/${prog}"
done

echo "[build-acestep] ✓  Installed ${BIN_DIR}/ace-lm, ace-synth and ace-server (programs in ${LIB_DIR})"
echo "[build-acestep]    Next: install a music bundle into models/music/ (Models screen, Music tab)."
