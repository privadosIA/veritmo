#!/usr/bin/env bash
# scripts/study-voice-conversion/rvc/train.sh: trains an RVC v2 voice from a folder of recordings (outside the product, to measure what training takes).
#
#   bash scripts/study-voice-conversion/rvc/train.sh --dataset ~/private/my-voice --name my-voice --out ~/private/rvc-out \
#        [--epochs 200] [--save-every 50] [--batch 6] [--sr 40k] [--gpu 0] [--seed N] [--dry-run]
#
# The recordings and the outputs (the model `weights/<name>.pth`, its index in `indices/`, the logs) must be OUTSIDE the repository (the script refuses
# otherwise). Time and peak memory: wrap it in measure.sh. The last line printed is the JSON of the times of each step.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../lib.sh"

dataset="" name="" out="" epochs=200 save=50 batch=6 sr=40k gpu=0 seed="" dry=0
while [[ $# -gt 0 ]]; do
    case "$1" in
        --dataset) dataset="$2"; shift 2 ;; --name) name="$2"; shift 2 ;; --out) out="$2"; shift 2 ;;
        --epochs) epochs="$2"; shift 2 ;; --save-every) save="$2"; shift 2 ;; --batch) batch="$2"; shift 2 ;; --sr) sr="$2"; shift 2 ;;
        --gpu) gpu="$2"; shift 2 ;; --seed) seed="$2"; shift 2 ;; --dry-run) dry=1; shift ;;
        -h|--help) vc_usage; exit 0 ;;
        *) die "unknown option: $1 (see --help)" ;;
    esac
done
[[ -n "$dataset" && -n "$name" && -n "$out" ]] || die "--dataset, --name and --out are needed (see --help)"
[[ -d "$dataset" ]] || die "no such folder: $dataset"
[[ "$name" =~ ^[A-Za-z0-9_-]+$ ]] || die "--name: letters, digits, - and _ only"
[[ "$gpu" =~ ^[0-9]+$ && "$epochs" =~ ^[0-9]+$ && "$save" =~ ^[0-9]+$ && "$batch" =~ ^[0-9]+$ ]] || die "--gpu, --epochs, --save-every and --batch are numbers"
dataset="$(cd "$dataset" && pwd -P)"; mkdir -p "$out"; out="$(cd "$out" && pwd -P)"
outside_repo "the recordings" "$dataset"
outside_repo "the output folder" "$out"

w="${WEIGHTS_ROOT}/rvc"
if [[ "$dry" == 0 ]]; then ensure_image rvc; ensure_weights rvc; w="$(weights_dir rvc)"; fi
args=(run --rm --name "voice-rvc-train" --gpus "device=${gpu}" --shm-size "${VC_SHM:-8g}" --user "$(id -u):$(id -g)" -e HOME=/tmp -e NUMBA_CACHE_DIR=/tmp/numba
    -v "${w}:/weights:ro" -v "${dataset}:/data:ro" -v "${out}:/out")
[[ -z "${VC_MEMORY:-}" ]] || args+=(--memory "$VC_MEMORY" --memory-swap "$VC_MEMORY")
args+=(--network none)
inner=(train --dataset /data --name "$name" --epochs "$epochs" --save-every "$save" --batch "$batch" --sr "$sr")
[[ -z "$seed" ]] || inner+=(--seed "$seed")
if [[ "$dry" == 1 ]]; then printf '%q ' "$DOCKER" "${args[@]}" "$(image_of rvc)" "${inner[@]}"; echo; exit 0; fi
"$DOCKER" "${args[@]}" "$(image_of rvc)" "${inner[@]}"
