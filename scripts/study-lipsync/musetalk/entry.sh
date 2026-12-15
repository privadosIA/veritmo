#!/usr/bin/env bash
# Inside the image: `fetch` downloads the weights; `run --input VIDEO --audio WAV --out MP4 [-- extra args of scripts.inference]`.
set -euo pipefail
cmd="${1:-}"; shift || true
case "$cmd" in
    fetch) exec python /opt/fetch.py ;;
    run) ;;
    *) echo "usage: fetch | run --input F --audio F --out F" >&2; exit 2 ;;
esac

input="" audio="" out="" extra=()
while [[ $# -gt 0 ]]; do
    case "$1" in
        --input) input="$2"; shift 2 ;; --audio) audio="$2"; shift 2 ;; --out) out="$2"; shift 2 ;;
        --seed) echo "[musetalk] it has no seed option (it is deterministic): --seed is ignored" >&2; shift 2 ;;
        --prompt) echo "[musetalk] it takes no prompt: --prompt is ignored" >&2; shift 2 ;;
        --) shift; extra=("$@"); break ;;
        *) echo "unknown: $1" >&2; exit 2 ;;
    esac
done

cd /opt/MuseTalk
ln -sfn /weights/models models
tmp="$(mktemp -d)"
printf 'task_0:\n video_path: "%s"\n audio_path: "%s"\n' "$input" "$audio" > "$tmp/task.yaml"
# its normal inference with the 1.5 weights (inference.sh v1.5 normal), in half precision to fit the 8 GB card; the video should be 25 fps
python -m scripts.inference --inference_config "$tmp/task.yaml" --result_dir "$tmp/res" \
    --unet_model_path models/musetalkV15/unet.pth --unet_config models/musetalkV15/musetalk.json \
    --version v15 --output_vid_name result.mp4 --fps 25 --use_float16 "${extra[@]}"
[[ -s "$tmp/res/v15/result.mp4" ]] || { echo "[musetalk] no video was written" >&2; exit 1; }
cp "$tmp/res/v15/result.mp4" "$out"
echo "[musetalk] wrote $out"
