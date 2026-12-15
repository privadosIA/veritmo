#!/usr/bin/env bash
# Inside the image: `fetch` downloads the weights; `run --input IMG --audio WAV --out MP4 [--seed N] [--prompt TEXT] [-- extra args of the script]`.
set -euo pipefail
cmd="${1:-}"; shift || true
case "$cmd" in
    fetch) exec python /opt/fetch.py ;;
    run) ;;
    *) echo "usage: fetch | run --input F --audio F --out F" >&2; exit 2 ;;
esac

input="" audio="" out="" prompt="A person is singing into a microphone, mouth moving with the lyrics, expressive face, natural head movement, soft stage lighting." extra=()
while [[ $# -gt 0 ]]; do
    case "$1" in
        --input) input="$2"; shift 2 ;; --audio) audio="$2"; shift 2 ;; --out) out="$2"; shift 2 ;;
        --prompt) prompt="$2"; shift 2 ;;
        --seed) echo "[longcat] the script has no seed option: --seed is ignored" >&2; shift 2 ;;
        --) shift; extra=("$@"); break ;;
        *) echo "unknown: $1" >&2; exit 2 ;;
    esac
done

W=/weights
# one 93-frame segment is 3.7 s at 25 fps and each next one adds 80 frames: as many segments as the audio needs
dur="$(ffprobe -v error -show_entries format=duration -of csv=p=0 "$audio")"
segments="$(python - "$dur" <<'PY'
import math, sys
d = float(sys.argv[1])
print(max(1, math.ceil((d * 25 - 93) / 80) + 1))
PY
)"
echo "[longcat] audio ${dur}s -> ${segments} segment(s), INT8, 8 steps (distilled), 480p" >&2

tmp="$(mktemp -d)"
python - "$input" "$audio" "$prompt" "$tmp/input.json" <<'PY'
import json, sys
img, wav, prompt, path = sys.argv[1:5]
json.dump({"prompt": prompt, "cond_image": img, "cond_audio": {"person1": wav}}, open(path, "w"))
PY

cd /opt/LongCat-Video
torchrun --nproc_per_node=1 run_demo_avatar_single_audio_to_video.py \
    --checkpoint_dir "$W/LongCat-Video-Avatar-1.5" --model_type avatar-v1.5 --stage_1 ai2v \
    --input_json "$tmp/input.json" --output_dir "$tmp/out" --resolution 480p \
    --num_segments "$segments" --use_distill --use_int8 "${extra[@]}"

# one segment saves ai2v_demo_1.mp4; more save the last cumulative video_continue_N.mp4
video="$(find "$tmp/out" -name 'video_continue_*.mp4' | sort -V | tail -1)"
[[ -n "$video" ]] || video="$(find "$tmp/out" -name 'ai2v_demo_1.mp4' | head -1)"
[[ -n "$video" ]] || { echo "[longcat] no video was written" >&2; exit 1; }
cp "$video" "$out"
echo "[longcat] wrote $out"
