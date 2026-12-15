#!/usr/bin/env bash
# scripts/study-lipsync/lib.sh: what the run.sh of every model shares (sourced, not run).
#
# A model = one image (`<model>/Dockerfile`, pinned commit, CUDA 12.8 so the RTX 5060 cards run) + its run.sh. The image is built the first
# time; the weights are fetched the first time too, into LIPSYNC_WEIGHTS (never into the repository), at the revisions pinned in
# `<model>/fetch.py`; the model then runs with no network (--online lifts that).
#
# Environment: LIPSYNC_WEIGHTS (default ~/.cache/veritmo-lipsync), VERITMO_DOCKER (docker or a compatible CLI), LIPSYNC_SHM (default 8g), LIPSYNC_MEMORY (cap of the container, none by default).

STUDY_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
REPO_ROOT="$(cd "${STUDY_DIR}/../.." && pwd -P)"
DOCKER="${VERITMO_DOCKER:-docker}"
WEIGHTS_ROOT="${LIPSYNC_WEIGHTS:-${HOME}/.cache/veritmo-lipsync}"
IMAGE_TAG=1

die() { echo "[lipsync] ✗  $*" >&2; exit 1; }
say() { echo "[lipsync] $*" >&2; }

image_of() { echo "veritmo-study/lipsync-$1:${IMAGE_TAG}"; }

need_docker() { command -v "$DOCKER" >/dev/null 2>&1 || die "$DOCKER is not installed (Docker with the NVIDIA container toolkit is needed)"; }

abs_file() { # path -> absolute path of an existing file
    [[ -f "$1" ]] || die "no such file: $1"
    echo "$(cd "$(dirname "$1")" && pwd -P)/$(basename "$1")"
}

# the weights folder must stay out of the repository: they are tens of GB and are never committed
weights_dir() { # model -> folder of its weights (created)
    mkdir -p "${WEIGHTS_ROOT}/$1" || die "cannot create ${WEIGHTS_ROOT}/$1"
    local real; real="$(cd "${WEIGHTS_ROOT}/$1" && pwd -P)"
    case "${real}/" in "${REPO_ROOT}/"*) die "LIPSYNC_WEIGHTS (${WEIGHTS_ROOT}) is inside the repository: the weights are never kept in it" ;; esac
    echo "$real"
}

ensure_image() { # model
    need_docker
    local img; img="$(image_of "$1")"
    if ! "$DOCKER" image inspect "$img" >/dev/null 2>&1; then
        say "building ${img} (first time; the Dockerfile says how long it takes) ..."
        "$DOCKER" build -t "$img" -f "${STUDY_DIR}/$1/Dockerfile" "${STUDY_DIR}" || die "the build of ${img} failed"
    fi
}

ensure_weights() { # model: fetch inside the image when the pins changed or nothing was fetched yet. The fetch needs the network.
    local w; w="$(weights_dir "$1")"
    "$DOCKER" run --rm --user "$(id -u):$(id -g)" -e HOME=/tmp -v "${w}:/weights" "$(image_of "$1")" fetch || die "the download of the weights of $1 failed"
}

# lipsync_run MODEL INPUT_KIND ARGS...   (INPUT_KIND: image | video)
lipsync_run() {
    local model="$1" kind="$2"; shift 2
    local input="" audio="" out="" gpu=0 seed="" online=0 extra=() prompt=""
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --image) [[ "$kind" == image ]] || die "$model takes a video (--video): it fixes the mouth of an existing clip"; input="$2"; shift 2 ;;
            --video) [[ "$kind" == video ]] || die "$model takes one portrait (--image) and makes the video itself"; input="$2"; shift 2 ;;
            --audio) audio="$2"; shift 2 ;;
            --out) out="$2"; shift 2 ;;
            --gpu) gpu="$2"; shift 2 ;;
            --seed) seed="$2"; shift 2 ;;
            --prompt) prompt="$2"; shift 2 ;;
            --online) online=1; shift ;;
            --) shift; extra=("$@"); break ;;
            -h|--help) sed -n '2,/^set /p' "$0" | grep '^#' | sed 's/^# \{0,1\}//'; exit 0 ;;
            *) die "unknown option: $1 (see --help)" ;;
        esac
    done
    [[ -n "$input" && -n "$audio" && -n "$out" ]] || die "--${kind}, --audio and --out are needed (see --help)"
    [[ "$gpu" =~ ^[0-9]+$ ]] || die "--gpu is the number of the card"
    [[ -z "$seed" || "$seed" =~ ^[0-9]+$ ]] || die "--seed is a number"
    input="$(abs_file "$input")"; audio="$(abs_file "$audio")"
    mkdir -p "$(dirname "$out")"
    local outdir outname; outdir="$(cd "$(dirname "$out")" && pwd -P)"; outname="$(basename "$out")"
    [[ "$outname" == *.mp4 ]] || die "--out must end in .mp4"

    ensure_image "$model"
    ensure_weights "$model"
    local w; w="$(weights_dir "$model")"

    local args=(run --rm --name "lipsync-${model}" --gpus "device=${gpu}" --shm-size "${LIPSYNC_SHM:-8g}"
        --user "$(id -u):$(id -g)" -e HOME=/tmp -e HF_HUB_OFFLINE=1 -e TRANSFORMERS_OFFLINE=1
        -v "${w}:/weights:ro" -v "${input}:/in/input.${input##*.}:ro" -v "${audio}:/in/audio.${audio##*.}:ro" -v "${outdir}:/out")
    # LIPSYNC_MEMORY (for example 48g) caps the container, page cache it causes included, with no swap: it dies alone before it can starve the host
    [[ -z "${LIPSYNC_MEMORY:-}" ]] || args+=(--memory "$LIPSYNC_MEMORY" --memory-swap "$LIPSYNC_MEMORY")
    # the weights are already here: with no network, anything the code still tries to download fails loudly instead of fetching an unpinned file
    [[ "$online" == 1 ]] || args+=(--network none)
    local inner=(run --input "/in/input.${input##*.}" --audio "/in/audio.${audio##*.}" --out "/out/${outname}")
    [[ -z "$seed" ]] || inner+=(--seed "$seed")
    [[ -z "$prompt" ]] || inner+=(--prompt "$prompt")
    [[ ${#extra[@]} -eq 0 ]] || inner+=(-- "${extra[@]}")
    say "$model on card ${gpu}: ${input##*/} + ${audio##*/} -> ${out}"
    "$DOCKER" "${args[@]}" "$(image_of "$model")" "${inner[@]}"
}
