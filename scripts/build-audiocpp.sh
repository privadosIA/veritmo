#!/usr/bin/env bash
# scripts/build-audiocpp.sh
#
# ─────────────────────────────────────────────────────────────────────────────
#  NOT executed by any plan.  Run manually:
#      bash scripts/build-audiocpp.sh
#
#  Idempotent — safe to re-run at any time.
# ─────────────────────────────────────────────────────────────────────────────
#
# What it does
#   1. Clones 0xShug0/audio.cpp (Apache-2.0) into third_party/ and pins it to AUDIOCPP_REF (the version the three music engines below
#      were measured with: openspec/changes/add-cpp-music-engines, design D1).
#   2. Verifies nvcc and picks a host compiler nvcc accepts.
#   3. Builds with cmake and the ggml backend of BACKEND (cuda by default), only the model families Veritmo uses (ACE Music V1 Flash,
#      YuE2 and Stable Audio 3: AUDIOCPP_MODEL_SET=custom) and with the package specs compiled in (AUDIOCPP_DEPLOYMENT_BUILD=ON), so a
#      single GGUF file loads with no sidecar files. The full build has 171 model families and 1650 targets; this one has about 570.
#   4. Installs bin/audiocpp/{audiocpp_cli,audiocpp_server} and one-line wrappers bin/audiocpp_cli and bin/audiocpp_server that set
#      LD_LIBRARY_PATH, so the orchestrator finds both programs on PATH.
#
# Models are NOT downloaded here: they are catalog entries (Models screen, Music tab) that go into models/music/.
#
# Environment
#   BACKEND      cuda (default), vulkan (the Vulkan SDK with glslc), metal (macOS only) or cpu.
#                Builds on Linux, macOS and Windows (Git Bash with MSVC through the CMake generator; the CMake lines of the components
#                workflow are in .github/workflows/components.yml).
#   NVCC_CCBIN   host compiler for nvcc (e.g. g++-13).  Rolling-release distros (CachyOS/Arch with GCC 16) need an older one than the
#                system default; when unset the script tries g++-13, g++-14 and g++-15 if the system compiler is GCC >= 16.
#   CUDA_ARCHS   semicolon-separated architectures (e.g. "89;120"); when unset it is read from nvidia-smi. The published builds set
#                "75;80;86;89;120".
#   AUDIOCPP_MODELS  the model families to build, separated by commas (default ace_music,yue2,stable_audio).
# ─────────────────────────────────────────────────────────────────────────────

set -euo pipefail

# ── Paths ────────────────────────────────────────────────────────────────────
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
# COMPONENTS_BUILD_ROOT puts the sources, the build folders and bin/ somewhere else (a persistent folder outside the workspace, as the Gitea
# trial runners do, so a second run reuses the build); unset, they are in this repository as always.
BUILD_ROOT="${COMPONENTS_BUILD_ROOT:-${PROJECT_ROOT}}"
REPO_DIR="${BUILD_ROOT}/third_party/audio.cpp"
BUILD_DIR="${REPO_DIR}/build"
BIN_DIR="${BUILD_ROOT}/bin"
LIB_DIR="${BIN_DIR}/audiocpp"
REPO_URL="https://github.com/0xShug0/audio.cpp.git"

# ── Centralized build flags ──────────────────────────────────────────────────
BACKEND="${BACKEND:-cuda}"
case "${BACKEND}" in
    cuda)   ACE_CMAKE_FLAGS=(-DENGINE_ENABLE_CUDA=ON) ;;
    vulkan) ACE_CMAKE_FLAGS=(-DENGINE_ENABLE_VULKAN=ON) ;;
    metal)  ACE_CMAKE_FLAGS=(-DENGINE_ENABLE_METAL=ON) ;;
    cpu)    ACE_CMAKE_FLAGS=() ;;
    *) echo "[build-audiocpp] ERROR: BACKEND=${BACKEND} is not one of cuda, vulkan, metal, cpu." >&2; exit 2 ;;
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
    command -v cl >/dev/null 2>&1 || { echo "[build-audiocpp] ERROR: BACKEND=vulkan on Windows builds with Ninja in the MSVC environment: run it as  bash scripts/with-msvc.sh bash scripts/build-audiocpp.sh" >&2; exit 1; }
    GENERATOR="Ninja"
    ACE_CMAKE_FLAGS+=(-G Ninja)
fi
if [[ "${BACKEND}" == "metal" && "$(uname -s)" != "Darwin" ]]; then
    echo "[build-audiocpp] ERROR: BACKEND=metal builds on macOS only." >&2; exit 2
fi
# On macOS ggml turns Metal on by itself: a CPU build says so, or it would not be one.
if [[ "${BACKEND}" == "cpu" && "$(uname -s)" == "Darwin" ]]; then ACE_CMAKE_FLAGS+=(-DENGINE_ENABLE_METAL=OFF); fi
ACE_CMAKE_FLAGS+=(-DCMAKE_BUILD_TYPE=Release -DAUDIOCPP_MODEL_SET=custom "-DAUDIOCPP_MODELS=${AUDIOCPP_MODELS:-ace_music,yue2,stable_audio}" -DAUDIOCPP_DEPLOYMENT_BUILD=ON)
# PORTABLE=1 (published builds): the CPU code does not use the instructions of this machine (scripts/lib/portable-cpu.sh)
. "${SCRIPT_DIR}/lib/portable-cpu.sh"
portable_ggml_flags; ACE_CMAKE_FLAGS+=(${PORTABLE_FLAGS[@]+"${PORTABLE_FLAGS[@]}"})
# audio.cpp has its own switch for the CPU code of this machine (its default is ON)
if [[ "${PORTABLE:-0}" == 1 ]]; then ACE_CMAKE_FLAGS+=(-DENGINE_ENABLE_NATIVE_CPU=OFF); fi
ACE_PROGRAMS=(audiocpp_cli audiocpp_server)

# ── 1. Clone / pin (idempotent) ──────────────────────────────────────────────
# The runtime is built from AUDIOCPP_REF, not from "whatever upstream has now": the request options, model families and output naming this
# project relies on were measured on that version (openspec/changes/add-cpp-music-engines, design D1). Raising it is a deliberate change: set
# the new commit here, rebuild, and run the generators' tests and the parity examples of that change.
AUDIOCPP_REF="${AUDIOCPP_REF:-7c0253d24a754f77484c2930a1b84e2e1435d3e8}"

# A folder that is there with no repository in it holds only what a restored build cache put back (build/): git refuses to clone over it, so the clone is
# made next to it, the cache is brought in and the two are swapped. A machine with no cache never gets here.
if [[ -e "${REPO_DIR}" && ! -d "${REPO_DIR}/.git" ]]; then
    echo "[build-audiocpp] ${REPO_DIR} holds no repository (a restored build cache): cloning around it."
    mkdir -p "$(dirname "${REPO_DIR}")"
    tmp_clone="${REPO_DIR}.clone"; rm -rf "${tmp_clone}"
    git clone --recurse-submodules "${REPO_URL}" "${tmp_clone}"
    if [[ -d "${REPO_DIR}/build" ]]; then mv "${REPO_DIR}/build" "${tmp_clone}/build"; fi
    rm -rf "${REPO_DIR}"
    mv "${tmp_clone}" "${REPO_DIR}"
fi

if [[ -d "${REPO_DIR}/.git" ]]; then
    echo "[build-audiocpp] Repo already present at ${REPO_DIR} — fetching."
    git -C "${REPO_DIR}" fetch --tags --force origin
else
    echo "[build-audiocpp] Cloning ${REPO_URL} (recursive) …"
    mkdir -p "$(dirname "${REPO_DIR}")"
    git clone --recurse-submodules "${REPO_URL}" "${REPO_DIR}"
fi
echo "[build-audiocpp] Pinning to ${AUDIOCPP_REF}"
git -C "${REPO_DIR}" checkout --detach "${AUDIOCPP_REF}"
git -C "${REPO_DIR}" submodule update --init --recursive

# ── 2. The toolchain of the backend (nvcc and a host compiler it accepts, for CUDA) ──
if [[ "${BACKEND}" == "vulkan" ]]; then
    if ! command -v glslc &>/dev/null && [[ -z "${VULKAN_SDK:-}" ]]; then
        echo "[build-audiocpp] ERROR: BACKEND=vulkan needs the Vulkan SDK (glslc on PATH, or VULKAN_SDK set)." >&2
        exit 1
    fi
    echo "[build-audiocpp] BACKEND=vulkan (experimental: no card has run this build yet)"
elif [[ "${BACKEND}" == "cuda" ]]; then
    if ! command -v nvcc &>/dev/null; then
        echo "[build-audiocpp] ERROR: 'nvcc' not found in PATH." >&2
        echo "[build-audiocpp]        Install the CUDA Toolkit and put nvcc on PATH." >&2
        exit 1
    fi
    echo "[build-audiocpp] $(nvcc --version | tail -n1)"

    CCBIN="${NVCC_CCBIN:-}"
    if [[ -z "${CCBIN}" ]]; then
        GCC_MAJOR="$(gcc -dumpversion 2>/dev/null | cut -d. -f1 || echo 0)"
        if (( GCC_MAJOR >= 16 )); then
            for candidate in g++-13 g++-14 g++-15; do
                if command -v "${candidate}" &>/dev/null; then CCBIN="${candidate}"; break; fi
            done
            if [[ -z "${CCBIN}" ]]; then
                echo "[build-audiocpp] ERROR: GCC ${GCC_MAJOR} is too new for nvcc and no g++-13/14/15 was found." >&2
                echo "[build-audiocpp]        Install an older GCC and re-run with NVCC_CCBIN=g++-13." >&2
                exit 1
            fi
        fi
    fi
    if [[ -n "${CCBIN}" ]]; then
        echo "[build-audiocpp] nvcc host compiler: ${CCBIN}"
        ACE_CMAKE_FLAGS+=("-DCMAKE_CUDA_HOST_COMPILER=${CCBIN}")
    fi
else
    echo "[build-audiocpp] BACKEND=${BACKEND}"
fi

# Apple clang has no OpenMP of its own and audio.cpp asks CMake for it (ENGINE_ENABLE_OPENMP is ON by default): libomp from Homebrew, linked
# statically like demucs does (scripts/get-demucs.sh), so the published program does not depend on a Homebrew path at run time. Without
# libomp.a the build goes on with OpenMP off: slower host code, but it builds.
if [[ "$(uname -s)" == "Darwin" ]]; then
    LIBOMP="$(brew --prefix libomp 2>/dev/null || true)"
    if [[ -n "${LIBOMP}" && -f "${LIBOMP}/lib/libomp.a" ]]; then
        ompflags="-Xpreprocessor -fopenmp -I${LIBOMP}/include"
        ACE_CMAKE_FLAGS+=("-DOpenMP_C_FLAGS=${ompflags}" "-DOpenMP_CXX_FLAGS=${ompflags}" -DOpenMP_C_LIB_NAMES=omp -DOpenMP_CXX_LIB_NAMES=omp
                          "-DOpenMP_omp_LIBRARY=${LIBOMP}/lib/libomp.a")
        echo "[build-audiocpp] OpenMP: libomp (static) from ${LIBOMP}"
    else
        ACE_CMAKE_FLAGS+=(-DENGINE_ENABLE_OPENMP=OFF)
        echo "[build-audiocpp] OpenMP: libomp.a not found (brew install libomp): building without OpenMP"
    fi
fi

# ── 3. Architectures, configure & build ──────────────────────────────────────
ARCHS="${CUDA_ARCHS:-}"
[[ "${BACKEND}" == "cuda" ]] || ARCHS=""
if [[ "${BACKEND}" == "cuda" && -z "${ARCHS}" ]] && command -v nvidia-smi &>/dev/null; then
    ARCHS="$(nvidia-smi --query-gpu=compute_cap --format=csv,noheader | tr -d '. ' | sort -un | paste -sd';' -)"
fi
if [[ -n "${ARCHS}" ]]; then
    echo "[build-audiocpp] CUDA architectures: ${ARCHS}"
    ACE_CMAKE_FLAGS+=("-DCMAKE_CUDA_ARCHITECTURES=${ARCHS}")
fi

# A build folder configured with another generator (the Visual Studio one of an earlier run, or Ninja of this one) cannot be reused: start it again.
if [[ -f "${BUILD_DIR}/CMakeCache.txt" ]]; then
    cached="$(sed -n 's/^CMAKE_GENERATOR:INTERNAL=//p' "${BUILD_DIR}/CMakeCache.txt" | head -n1)"
    if { [[ "${GENERATOR}" == "Ninja" ]] && [[ "${cached}" != "Ninja" ]]; } || { [[ "${GENERATOR}" != "Ninja" ]] && [[ "${cached}" == "Ninja" ]]; }; then
        echo "[build-audiocpp] the build folder was configured with ${cached}: starting it again"
        rm -rf "${BUILD_DIR}"
    fi
fi
mkdir -p "${BUILD_DIR}"
echo "[build-audiocpp] cmake configure: ${ACE_CMAKE_FLAGS[*]}"
cmake -S "${REPO_DIR}" -B "${BUILD_DIR}" "${ACE_CMAKE_FLAGS[@]}"

JOBS="$(nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo "${NUMBER_OF_PROCESSORS:-4}")"
echo "[build-audiocpp] cmake build (-j${JOBS}) …"
case "${VERITMO_LANG:-${LC_ALL:-${LANG:-}}}" in
    es*) echo "[build-audiocpp] Compilando: de unos minutos a decenas de minutos, y no está colgado: el ventilador te lo confirmará." ;;
    *) echo "[build-audiocpp] Compiling: a few minutes to tens of minutes, and it is not stuck: your fan will confirm it." ;;
esac
cmake --build "${BUILD_DIR}" --config Release --target "${ACE_PROGRAMS[@]}" -j "${JOBS}"

# ── 4. Install programs, libraries and wrappers ──────────────────────────────
mkdir -p "${LIB_DIR}"
for prog in "${ACE_PROGRAMS[@]}"; do
    # (a multi-config generator, MSVC on Windows, puts the programs in a Release/ folder)
    built=""
    for candidate in "${BUILD_DIR}/bin/${prog}${EXE}" "${BUILD_DIR}/bin/Release/${prog}${EXE}" "${BUILD_DIR}/${prog}${EXE}" "${BUILD_DIR}/Release/${prog}${EXE}"; do
        if [[ -x "${candidate}" ]]; then built="${candidate}"; break; fi
    done
    if [[ -z "${built}" ]]; then
        echo "[build-audiocpp] ERROR: ${BUILD_DIR}/${prog}${EXE} was not built." >&2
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
# Generated by scripts/build-audiocpp.sh
HERE="\$(cd "\$(dirname "\${BASH_SOURCE[0]}")" && pwd)/audiocpp"
export LD_LIBRARY_PATH="\${HERE}\${LD_LIBRARY_PATH:+:\${LD_LIBRARY_PATH}}"
export DYLD_LIBRARY_PATH="\${HERE}\${DYLD_LIBRARY_PATH:+:\${DYLD_LIBRARY_PATH}}"
exec "\${HERE}/${prog}${EXE}" "\$@"
WRAP
    chmod +x "${BIN_DIR}/${prog}"
done

echo "[build-audiocpp] ✓  Installed ${BIN_DIR}/audiocpp_cli and audiocpp_server (programs in ${LIB_DIR})"
echo "[build-audiocpp]    Next: install the GGUF files of an engine into models/music/ (Models screen, Music tab)."
