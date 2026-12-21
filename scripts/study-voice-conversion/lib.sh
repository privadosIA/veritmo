#!/usr/bin/env bash
# scripts/study-voice-conversion/lib.sh: what the run.sh of every engine shares (sourced, not run). Study only (docs/VOICE_CONVERSION_STUDY.md).
#
# An engine = one image (`<engine>/Dockerfile`, code at a pinned commit, CUDA 12.8 so the RTX 5060 cards run) + its run.sh. The image is built the first
# time. The weights are fetched the first time too (`<engine>/fetch.py`, every repository at a pinned revision) into VC_WEIGHTS, never into the
# repository; the engine then runs with no network (--online lifts that). Inputs and outputs are mounted from the host: nothing is copied into an image.
#
# Environment: VC_WEIGHTS (default ~/.cache/veritmo-voice-study), VERITMO_DOCKER (docker or a compatible CLI), VC_SHM (default 8g),
# VC_MEMORY (cap of the container, swap included, none by default: a model that asks for more than the host has dies alone instead of hanging the machine).

STUDY_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
REPO_ROOT="$(cd "${STUDY_DIR}/../.." && pwd -P)"
DOCKER="${VERITMO_DOCKER:-docker}"
WEIGHTS_ROOT="${VC_WEIGHTS:-${HOME}/.cache/veritmo-voice-study}"
IMAGE_TAG=1

die() { echo "[voice-study] ✗  $*" >&2; exit 1; }
say() { echo "[voice-study] $*" >&2; }

image_of() { echo "veritmo-study/voice-$1:${IMAGE_TAG}"; }

need_docker() { command -v "$DOCKER" >/dev/null 2>&1 || die "$DOCKER is not installed (Docker with the NVIDIA container toolkit is needed)"; }

abs_file() { # path -> absolute path of an existing file
    [[ -f "$1" ]] || die "no such file: $1"
    echo "$(cd "$(dirname "$1")" && pwd -P)/$(basename "$1")"
}

# the folders of weights, voices and recordings stay out of the repository: weights are tens of GB, and a recording of a voice is never committed
outside_repo() { # label path
    local real; real="$(cd "$(dirname "$2")" 2>/dev/null && pwd -P)/$(basename "$2")"
    case "${real}" in "${REPO_ROOT}/"*) die "$1 ($2) is inside the repository: it is never kept in it" ;; esac
}

weights_dir() { # engine -> folder of its weights (created)
    mkdir -p "${WEIGHTS_ROOT}/$1" || die "cannot create ${WEIGHTS_ROOT}/$1"
    local real; real="$(cd "${WEIGHTS_ROOT}/$1" && pwd -P)"
    case "${real}/" in "${REPO_ROOT}/"*) die "VC_WEIGHTS (${WEIGHTS_ROOT}) is inside the repository: the weights are never kept in it" ;; esac
    echo "$real"
}

ensure_image() { # engine
    need_docker
    local img; img="$(image_of "$1")"
    if ! "$DOCKER" image inspect "$img" >/dev/null 2>&1; then
        say "building ${img} (first time; the Dockerfile says how long it takes) ..."
        "$DOCKER" build -t "$img" -f "${STUDY_DIR}/$1/Dockerfile" "${STUDY_DIR}" || die "the build of ${img} failed"
    fi
}

# fetch inside the image when the pins changed or nothing was fetched yet. This is the one step that needs the network.
ensure_weights() { # engine
    local w; w="$(weights_dir "$1")"
    "$DOCKER" run --rm --user "$(id -u):$(id -g)" -e HOME=/tmp -v "${w}:/weights" "$(image_of "$1")" fetch || die "the download of the weights of $1 failed"
}

# vc_usage ENGINE VOICE_KIND: the help text of a run.sh (the header comment of the script that sourced this file)
vc_usage() { sed -n '2,/^set /p' "$0" | grep '^#' | sed 's/^# \{0,1\}//'; }

# vc_run ENGINE VOICE_KIND ARGS...   (VOICE_KIND: recording | model, only to word the errors)
#   --vocals F   the vocals to convert (a WAV)         --voice F   the recording (or the RVC model .pth)
#   --out F      the converted WAV                      --gpu N     the card (default 0)
#   --seed N     where the engine has one               --online    let the container reach the network
#   --dry-run    print the command and run nothing      --           the rest goes to the engine's own script
vc_run() {
    local engine="$1" kind="$2"; shift 2
    local vocals="" voice="" out="" gpu=0 seed="" online=0 dry=0 extra=() index=""
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --vocals) vocals="$2"; shift 2 ;;
            --voice) voice="$2"; shift 2 ;;
            --index) index="$2"; shift 2 ;;
            --out) out="$2"; shift 2 ;;
            --gpu) gpu="$2"; shift 2 ;;
            --seed) seed="$2"; shift 2 ;;
            --online) online=1; shift ;;
            --dry-run) dry=1; shift ;;
            --) shift; extra=("$@"); break ;;
            -h|--help) vc_usage; exit 0 ;;
            *) die "unknown option: $1 (see --help)" ;;
        esac
    done
    [[ -n "$vocals" && -n "$voice" && -n "$out" ]] || die "--vocals, --voice (the ${kind}) and --out are needed (see --help)"
    [[ "$gpu" =~ ^[0-9]+$ ]] || die "--gpu is the number of the card"
    [[ -z "$seed" || "$seed" =~ ^[0-9]+$ ]] || die "--seed is a number"
    [[ -z "$index" || "$engine" == rvc ]] || die "--index is only for rvc"
    vocals="$(abs_file "$vocals")"; voice="$(abs_file "$voice")"
    [[ -z "$index" ]] || index="$(abs_file "$index")"
    outside_repo "the voice (${kind})" "$voice"
    outside_repo "the vocals" "$vocals"
    mkdir -p "$(dirname "$out")"
    local outdir outname; outdir="$(cd "$(dirname "$out")" && pwd -P)"; outname="$(basename "$out")"
    [[ "$outname" == *.wav ]] || die "--out must end in .wav"
    outside_repo "the output" "$outdir/$outname"

    local w; w="${WEIGHTS_ROOT}/${engine}"
    if [[ "$dry" == 0 ]]; then ensure_image "$engine"; ensure_weights "$engine"; w="$(weights_dir "$engine")"; fi

    local args=(run --rm --name "voice-${engine}" --gpus "device=${gpu}" --shm-size "${VC_SHM:-8g}"
        --user "$(id -u):$(id -g)" -e HOME=/tmp -e NUMBA_CACHE_DIR=/tmp/numba -e HF_HUB_OFFLINE=1 -e TRANSFORMERS_OFFLINE=1
        -v "${w}:/weights:ro" -v "${vocals}:/in/vocals.${vocals##*.}:ro" -v "${voice}:/in/voice.${voice##*.}:ro" -v "${outdir}:/out")
    [[ -z "$index" ]] || args+=(-v "${index}:/in/voice.index:ro")
    [[ -z "${VC_MEMORY:-}" ]] || args+=(--memory "$VC_MEMORY" --memory-swap "$VC_MEMORY")
    [[ "$online" == 1 ]] || args+=(--network none)
    local inner=(run --vocals "/in/vocals.${vocals##*.}" --voice "/in/voice.${voice##*.}" --out "/out/${outname}")
    [[ -z "$index" ]] || inner+=(--index /in/voice.index)
    [[ -z "$seed" ]] || inner+=(--seed "$seed")
    [[ ${#extra[@]} -eq 0 ]] || inner+=(-- "${extra[@]}")
    if [[ "$dry" == 1 ]]; then
        printf '%q ' "$DOCKER" "${args[@]}" "$(image_of "$engine")" "${inner[@]}"; echo
        return 0
    fi
    say "$engine on card ${gpu}: ${vocals##*/} + ${voice##*/} -> ${out}"
    "$DOCKER" "${args[@]}" "$(image_of "$engine")" "${inner[@]}"
}
