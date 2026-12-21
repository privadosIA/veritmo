#!/usr/bin/env bash
# scripts/get-services.sh
#
# Builds the .NET services the music screens use and puts them in bin/services/<name>, where the server starts
# them from the Environment screen:
#
#   heartmula   HeartMuLa.Net.Server    (song generator)
#   diffrhythm2 diffrhythm2-service     (song generator) and the diffrhythm2 executable (MuQ-MuLan: "muq" in "Take it from a video or audio")
#   lionclap    lionclap-service        (LAION-CLAP, the sound classifier of "Take it from a video or audio")
#   videovision videovision-service     (the person mask and the depth of the video-edit tools; runs on the CPU, no CUDA)
#   musetalk    musetalk-service        (EXPERIMENTAL lip sync of the singer's shots, MuseTalk; poor quality, off unless asked for; needs ~11 GB of GPU, see docs/LIPSYNC.md)
#   triposr     triposr-service         (3D model from one picture, TripoSR; the same HTTP contract as the docker/model3d container, which stays as the other backend)
#   stable-fast-3d  stablefast3d-service (3D model from one picture, Stable Fast 3D; the same contract, the other engine of that container)
#   chatbox     chatbox-service         (OPTIONAL voices cloned from a reference clip, Chatterbox and Qwen3-TTS, as a choice beside Piper; built only with --only chatbox; see docs/CHATBOX_VOICES.md)
#
#   bash scripts/get-services.sh                       # all of them but musetalk and chatbox (only with --only musetalk / --only chatbox), for an NVIDIA GPU
#   VERITMO_CHATBOX_SRC=~/Proyectos/chatbox bash scripts/get-services.sh --only chatbox   # the Chatbox voices (its checkout; default: ../chatbox)
#   bash scripts/get-services.sh --only lionclap       # one of them (or several: --only lionclap,videovision)
#   bash scripts/get-services.sh --cpu                 # CPU build (no CUDA libraries)
#   bash scripts/get-services.sh --no-share            # keep a separate copy of every library (see below)
#   bash scripts/get-services.sh --share-only          # build nothing: share the libraries of the services already in bin/services
#   bash scripts/get-services.sh --framework-dependent # do not put the .NET runtime in each service (it then needs dotnet installed)
#   bash scripts/get-services.sh --only stable-fast-3d --accept-licence stability-community   # Stable Fast 3D (see below)
#   bash scripts/get-services.sh --publish-dir out --rid linux-x64   # for the components release: see below
#   VERITMO_SERVICES_SRC=~/src bash scripts/get-services.sh # where the repositories are (default: the folder above this one)
#
# Local builds are self-contained: each service carries the .NET runtime (about 70 MB more) and starts through its own executable, so no .NET has to be
# installed to run it (the SDK is still needed to build). --framework-dependent builds them as before, and the server then starts them with dotnet.
#
# --publish-dir <dir> [--rid linux-x64|win-x64|osx-arm64] is what the components release uses (docs/COMPONENTS.md): each service is published
# self-contained (the .NET runtime travels in each service: nobody has to install one) and WITHOUT the native libtorch, in <dir>/<name>, about 110 to
# 135 MB each (about 50 MB as a .tar.gz), and <dir>/torch-packages.txt lists the NuGet packages that hold the libtorch of each backend (the installer
# fetches them from nuget.org). Nothing goes to bin/services, nothing is shared here (each archive is its own file: the installer links the identical
# files of the services on the user's disk, see internal/setup/share.go), and the script refuses to publish a file of libtorch or of the CUDA
# libraries. Stable Fast 3D is never published this way (its licence has conditions): it stays a local build. --rid defaults to this system's.
#
# Stable Fast 3D is under the Stability AI Community License (https://stability.ai/community-license-agreement): free for research and non-commercial use and
# for commercial use under US$1M of yearly revenue (registering with Stability AI), a licence from Stability AI above that. It is built only when you say you
# read it and agree: --accept-licence stability-community. Asked for with --only and without that, nothing is built and the exit is 1; in a build of every
# service it is skipped (the others are built) and the script says so.
#
# The source of the ports (heartmula, diffrhythm2, lion-clap, video-vision, musetalk, triposr, stable-fast-3d and the musicgen-core they share) is in dotnet/ of this
# repository (revisions in dotnet/REVISIONS.txt); VERITMO_SERVICES_SRC uses other checkouts instead. The CUDA libraries are the same
# files in the three big services, so after building the script keeps each of them once and makes the other copies hard links to it
# (measured: 12.3 of 18.8 GB; see share_libraries). The weights are not touched: they live in models/music/ (models/video/ for video-vision and models/musetalk/ for musetalk; the musetalk ones are made with scripts/export-lipsync-models.sh, they are not downloaded). Needs the .NET SDK 10 or newer. Safe to re-run.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
# shellcheck source=lib/licence-stability.sh
source "${SCRIPT_DIR}/lib/licence-stability.sh"
if [[ -n "${VERITMO_SERVICES_SRC:-}" ]]; then SRC="${VERITMO_SERVICES_SRC}"; else SRC="${ROOT}/dotnet"; fi
OUT="${ROOT}/bin/services"
BACKEND="cuda-linux"
ONLY=""
ACCEPTED=""
SHARE=1
SHARE_ONLY=0
PUBLISH_DIR=""
RID=""
SELF_CONTAINED=1

while [[ $# -gt 0 ]]; do
    case "$1" in
        --cpu) BACKEND="cpu"; shift ;;
        --only) ONLY="${2:?--only needs a name}"; shift 2 ;;
        --accept-licence) ACCEPTED="${2:?--accept-licence needs the licence id}"; shift 2 ;;
        --accept-licence=*) ACCEPTED="${1#--accept-licence=}"; shift ;;
        --no-share) SHARE=0; shift ;;
        --share-only) SHARE_ONLY=1; shift ;;
        --publish-dir) PUBLISH_DIR="${2:?--publish-dir needs a folder}"; shift 2 ;;
        --framework-dependent) SELF_CONTAINED=0; shift ;;
        --rid) RID="${2:?--rid needs linux-x64, win-x64 or osx-arm64}"; shift 2 ;;
        -h|--help) sed -n '2,40p' "$0"; exit 0 ;;
        *) echo "unknown option '$1' (try --help)" >&2; exit 2 ;;
    esac
done

# share_libraries: the native libraries (the CUDA build of TorchSharp: libtorch, cuBLAS, cuDNN...) and, in a self-contained build, the .NET runtime
# (the same CoreCLR, base class library and ASP.NET Core in every service) are the same files in the services, so a file of 16 KiB or more that is
# byte-identical (cmp) to the first copy found, in the order of the paths, becomes a hard link to it. Measured on 2026-11-15 on this machine: 18.8 GB of
# the libraries, 12.3 GB of them identical; and on 2026-12-10, for the runtime of the five services of the release: 610 MB become 152 MB. Safe to
# repeat and to run by itself: every build goes into <name>.new and then replaces the folder, so a link is never written through
# (a service that is rebuilt gets new files and is linked again); a file that differs is left alone; a volume that cannot link
# (links need one volume) leaves the copies as they are.
share_libraries() {
    [[ -d "${OUT}" ]] || return 0
    local -A first=()
    local path size key canon saved=0 linked=0
    while IFS= read -r -d '' path; do
        size="$(stat -c %s "${path}")"
        key="${path##*/}:${size}"
        if [[ -z "${first[${key}]:-}" ]]; then first[${key}]="${path}"; continue; fi
        canon="${first[${key}]}"
        [[ "$(stat -c %i "${canon}")" == "$(stat -c %i "${path}")" ]] && continue
        if cmp -s "${canon}" "${path}"; then
            if ! ln -f "${canon}" "${path}" 2>/dev/null; then
                echo "[get-services] the libraries could not be linked (a hard link needs one volume): the copies stay as they are" >&2
                return 0
            fi
            saved=$((saved + size)); linked=$((linked + 1))
        fi
    done < <(find "${OUT}" -mindepth 2 -type f -size +16383c -print0 | sort -z)
    if (( linked > 0 )); then
        echo "[get-services] ✓  ${linked} identical libraries are kept once: $(( saved / 1000000 )) MB saved"
    else
        echo "[get-services] the libraries are already shared (or there is nothing to share)"
    fi
}

if [[ "${SHARE_ONLY}" == 1 ]]; then
    share_libraries
    exit 0
fi

# The licences that need an explicit yes: service name -> licence id. What the person is told is the same wherever the refusal comes from.
# (a function, not an associative array: macOS ships bash 3.2, which has none)
licence_of() { case "$1" in stable-fast-3d) echo "stability-community" ;; esac; }
# Extra MSBuild properties of a service: musetalk carries one ONNX Runtime provider, chosen at build time; with CUDA the publish also puts NVIDIA's runtime
# (cuDNN 9, CUDA 13, about 1.8 GB the first time, cached) beside it.
props_of() {
    case "$1" in
        musetalk|chatbox) if [[ "${BACKEND}" == cpu ]]; then echo "-p:OrtProvider=cpu"; else echo "-p:OrtProvider=cuda"; fi ;;
    esac
}
licence_message() { stability_licence_message "[get-services]"; }
accepted() { [[ "${ACCEPTED}" == "$(licence_of "$1")" ]]; }
# asked for by name, without the acceptance: nothing is built, not even the others named with it
for asked in ${ONLY//,/ }; do
    if [[ -n "$(licence_of "${asked}")" ]] && ! accepted "${asked}"; then
        echo "[get-services] ✗  ${asked} is not built: its licence has not been accepted." >&2
        licence_message
        exit 1
    fi
done

command -v dotnet >/dev/null || { echo "[get-services] dotnet is not installed (the .NET SDK 10 or newer is needed)" >&2; exit 1; }

# name | repository | project | extra project published into the same folder (optional)
SERVICES=(
    "heartmula|heartmula|src/HeartMuLa.Net.Server/HeartMuLa.Net.Server.csproj"
    "diffrhythm2|diffrhythm2|src/DiffRhythm2.Service/DiffRhythm2.Service.csproj|src/DiffRhythm2.Cli/DiffRhythm2.Cli.csproj"
    "lionclap|lion-clap|src/LionClap.Service/LionClap.Service.csproj"
    "videovision|video-vision|src/VideoVision.Service/VideoVision.Service.csproj"
    "musetalk|musetalk|src/MuseTalk.Service/MuseTalk.Service.csproj"
    "triposr|triposr|src/TripoSR.Service/TripoSR.Service.csproj"
    "stable-fast-3d|stable-fast-3d|src/StableFast3D.Service/StableFast3D.Service.csproj"
    "chatbox|chatbox|src/Chatbox.Service/Chatbox.Service.csproj"
)

# where the repository of a service is: the ports are in dotnet/ (or VERITMO_SERVICES_SRC); Chatbox is a program of its own, in its own checkout
# (VERITMO_CHATBOX_SRC, else the folder next to this repository)
repo_dir() {
    if [[ "$1" == chatbox ]]; then
        if [[ -n "${VERITMO_CHATBOX_SRC:-}" ]]; then echo "${VERITMO_CHATBOX_SRC}"; else echo "${ROOT}/../chatbox"; fi
    else
        echo "${SRC}/$2"
    fi
}

# --publish-dir: the services for a components release, self-contained and without libtorch.
if [[ -n "${PUBLISH_DIR}" ]]; then
    if [[ -z "${RID}" ]]; then
        case "$(uname -s)-$(uname -m)" in
            Linux-x86_64) RID=linux-x64 ;;
            Darwin-arm64) RID=osx-arm64 ;;
            MINGW*|MSYS*|CYGWIN*) RID=win-x64 ;;
            *) echo "[get-services] ✗  this system has no --rid here: give linux-x64, win-x64 or osx-arm64" >&2; exit 2 ;;
        esac
    fi
    case "${RID}" in linux-x64|win-x64|osx-arm64) ;; *) echo "[get-services] ✗  --rid ${RID}: use linux-x64, win-x64 or osx-arm64" >&2; exit 2 ;; esac
    for asked in ${ONLY//,/ }; do
        [[ "${asked}" == stable-fast-3d ]] && { echo "[get-services] ✗  stable-fast-3d is never published: its licence has conditions; it stays a local build." >&2; exit 2; }
        [[ "${asked}" == musetalk ]] && { echo "[get-services] ✗  musetalk is never published: it carries NVIDIA's CUDA runtime and its models are made by the user; it stays a local build." >&2; exit 2; }
        [[ "${asked}" == chatbox ]] && { echo "[get-services] ✗  chatbox is never published: it carries NVIDIA's CUDA runtime and its models are fetched by the person; it stays a local build." >&2; exit 2; }
    done
    mkdir -p "${PUBLISH_DIR}"
    published=0
    for entry in "${SERVICES[@]}"; do
        IFS='|' read -r name repo project extra <<<"${entry}"
        [[ "${name}" == stable-fast-3d ]] && continue
        [[ "${name}" == musetalk ]] && continue # its CUDA runtime is NVIDIA's and is never published: it is a local build
        [[ "${name}" == chatbox ]] && continue  # the same
        [[ -n "${ONLY}" && ",${ONLY}," != *",${name},"* ]] && continue
        csproj="${SRC}/${repo}/${project}"
        [[ -f "${csproj}" ]] || { echo "[get-services] ✗  ${name}: ${csproj} is not there" >&2; exit 1; }
        echo "[get-services] Publishing ${name} (${RID}, self-contained, no libtorch) ..."
        rm -rf "${PUBLISH_DIR}/${name}"
        dotnet publish "${csproj}" -c Release -r "${RID}" --self-contained true -p:TorchBackend=managed -o "${PUBLISH_DIR}/${name}" --nologo -v q
        if [[ -n "${extra:-}" ]]; then
            dotnet publish "${SRC}/${repo}/${extra}" -c Release -r "${RID}" --self-contained true -p:TorchBackend=managed -o "${PUBLISH_DIR}/${name}" --nologo -v q
        fi
        # nothing of libtorch or of NVIDIA's libraries may be in it (LibTorchSharp, the small wrapper of TorchSharp, is not libtorch)
        heavy="$(find "${PUBLISH_DIR}/${name}" -type f ! -iname '*libtorchsharp*' \( -iname 'libtorch*' -o -iname 'torch_*' -o -iname 'torch.dll' -o -iname 'c10*' -o -iname 'libc10*' -o -iname 'cublas*' -o -iname 'libcublas*' \
            -o -iname 'cudnn*' -o -iname 'libcudnn*' -o -iname 'cudart*' -o -iname 'libcudart*' -o -iname 'nvrtc*' -o -iname 'libnvrtc*' -o -iname 'libnccl*' \) | head -n 5)"
        if [[ -n "${heavy}" ]]; then
            echo "[get-services] ✗  ${name}: the published folder holds libtorch or CUDA libraries, which are fetched from NuGet and never published:" >&2
            echo "${heavy}" >&2
            exit 1
        fi
        echo "[get-services] ✓  ${name} -> ${PUBLISH_DIR}/${name} ($(du -sk "${PUBLISH_DIR}/${name}" | cut -f1) KB)"
        published=$((published + 1))
    done
    (( published > 0 )) || { echo "[get-services] nothing to publish: '${ONLY}' names none of heartmula, diffrhythm2, lionclap, videovision, triposr" >&2; exit 2; }
    ver="$(sed -n 's#.*<TorchSharpVersion>\([^<]*\)</TorchSharpVersion>.*#\1#p' "${SRC}/musicgen-core/Directory.Build.props" | head -n1)"
    [[ -n "${ver}" ]] || { echo "[get-services] ✗  no TorchSharpVersion in ${SRC}/musicgen-core/Directory.Build.props" >&2; exit 1; }
    cat >"${PUBLISH_DIR}/torch-packages.txt" <<LIST
# The NuGet packages that bring the libtorch of each backend (TorchSharp ${ver}); the installer fetches them from nuget.org and lays the
# native files of their runtimes/<rid>/native folders beside the service. The exact libtorch packages and their SHA-512 are in components.json.
# backend        package                    version
cpu              TorchSharp-cpu             ${ver}
cuda-linux       TorchSharp-cuda-linux      ${ver}
cuda-windows     TorchSharp-cuda-windows    ${ver}
LIST
    echo "[get-services] Done: ${published} service(s) in ${PUBLISH_DIR}, packages listed in ${PUBLISH_DIR}/torch-packages.txt"
    exit 0
fi

# Self-contained needs the runtime identifier of this system; with one that has none here the services stay framework-dependent.
LOCAL_RID=""
LOCAL_FLAGS=()
if [[ "${SELF_CONTAINED}" == 1 ]]; then
    case "$(uname -s)-$(uname -m)" in
        Linux-x86_64) LOCAL_RID=linux-x64 ;;
        Darwin-arm64) LOCAL_RID=osx-arm64 ;;
        MINGW*|MSYS*|CYGWIN*) LOCAL_RID=win-x64 ;;
        *) echo "[get-services] no runtime identifier for this system: the services are built framework-dependent" >&2 ;;
    esac
    [[ -n "${LOCAL_RID}" ]] && LOCAL_FLAGS=(-r "${LOCAL_RID}" --self-contained true)
fi

done_any=0
for entry in "${SERVICES[@]}"; do
    IFS='|' read -r name repo project extra <<<"${entry}"
    [[ -n "${ONLY}" && ",${ONLY}," != *",${name},"* ]] && continue
    # the experimental lip sync is built only when asked for by name: it downloads 1.8 GB of NVIDIA's runtime and nobody should get it by default
    if [[ -z "${ONLY}" && "${name}" == chatbox ]]; then
        echo "[get-services] -  chatbox is skipped: it is optional and built only with --only chatbox (see docs/CHATBOX_VOICES.md)."
        continue
    fi
    if [[ -z "${ONLY}" && "${name}" == musetalk ]]; then
        echo "[get-services] -  musetalk is skipped: it is experimental and built only with --only musetalk (see docs/LIPSYNC.md)."
        continue
    fi
    if [[ -n "$(licence_of "${name}")" ]] && ! accepted "${name}"; then
        echo "[get-services] -  ${name} is skipped: its licence has not been accepted." >&2
        licence_message
        continue
    fi
    csproj="$(repo_dir "${name}" "${repo}")/${project}"
    if [[ ! -f "${csproj}" ]]; then
        if [[ "${name}" == chatbox ]]; then
            echo "[get-services] ✗  chatbox: ${csproj} is not there (clone the Chatbox repository next to this one, or set VERITMO_CHATBOX_SRC to its folder)" >&2
        else
            echo "[get-services] ✗  ${name}: ${csproj} is not there (dotnet/ is incomplete; or set VERITMO_SERVICES_SRC)" >&2
        fi
        exit 1
    fi
    echo "[get-services] Building ${name} (${BACKEND}${LOCAL_RID:+, self-contained ${LOCAL_RID}}) ..."
    dotnet publish "${csproj}" -c Release ${LOCAL_FLAGS[@]+"${LOCAL_FLAGS[@]}"} -p:TorchBackend="${BACKEND}" $(props_of "${name}") -o "${OUT}/${name}.new" --nologo -v q
    if [[ -n "${extra:-}" ]]; then
        dotnet publish "$(repo_dir "${name}" "${repo}")/${extra}" -c Release ${LOCAL_FLAGS[@]+"${LOCAL_FLAGS[@]}"} -p:TorchBackend="${BACKEND}" -o "${OUT}/${name}.new" --nologo -v q
    fi
    rm -rf "${OUT}/${name}"
    mv "${OUT}/${name}.new" "${OUT}/${name}"
    echo "[get-services] ✓  ${name} -> ${OUT}/${name}"
    done_any=1
done

[[ "${done_any}" == 1 ]] || { echo "[get-services] nothing to build: '${ONLY}' names none of heartmula, diffrhythm2, lionclap, videovision, musetalk, triposr, stable-fast-3d, chatbox" >&2; exit 2; }
[[ "${SHARE}" == 1 ]] && share_libraries
case "${VERITMO_LANG:-${LC_ALL:-${LANG:-}}}" in
    es*) echo "[get-services] Hecho. Arráncalos desde la pantalla Entorno: son tímidos y no arrancan solos." ;;
    *) echo "[get-services] Done. Start them from the Environment screen: they are shy and do not start by themselves." ;;
esac
