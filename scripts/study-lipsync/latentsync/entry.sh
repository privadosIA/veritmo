#!/usr/bin/env bash
# Inside the image: `fetch` downloads the weights; `run --input VIDEO --audio WAV --out MP4 [--seed N] [-- extra args of scripts.inference]`.
set -euo pipefail
cmd="${1:-}"; shift || true
case "$cmd" in
    fetch) exec python /opt/fetch.py ;;
    run) ;;
    *) echo "usage: fetch | run --input F --audio F --out F" >&2; exit 2 ;;
esac

input="" audio="" out="" seed="1247" extra=()
while [[ $# -gt 0 ]]; do
    case "$1" in
        --input) input="$2"; shift 2 ;; --audio) audio="$2"; shift 2 ;; --out) out="$2"; shift 2 ;;
        --seed) seed="$2"; shift 2 ;;
        --prompt) echo "[latentsync] it takes no prompt: --prompt is ignored" >&2; shift 2 ;;
        --) shift; extra=("$@"); break ;;
        *) echo "unknown: $1" >&2; exit 2 ;;
    esac
done

cd /opt/LatentSync
ln -sfn /weights/checkpoints checkpoints
# the values of its inference.sh (20 steps, guidance 1.5)
python -m scripts.inference --unet_config_path configs/unet/stage2.yaml --inference_ckpt_path checkpoints/latentsync_unet.pt \
    --inference_steps 20 --guidance_scale 1.5 --seed "$seed" \
    --video_path "$input" --audio_path "$audio" --video_out_path "$out" "${extra[@]}"
[[ -s "$out" ]] || { echo "[latentsync] no video was written" >&2; exit 1; }
echo "[latentsync] wrote $out"
