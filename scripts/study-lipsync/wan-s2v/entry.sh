#!/usr/bin/env bash
# Inside the image: `fetch` downloads the weights; `run --input IMG --audio WAV --out MP4 [--seed N] [--prompt TEXT] [-- extra args of generate.py]`.
set -euo pipefail
cmd="${1:-}"; shift || true
case "$cmd" in
    fetch) exec python /opt/fetch.py ;;
    run) ;;
    *) echo "usage: fetch | run --input F --audio F --out F" >&2; exit 2 ;;
esac

input="" audio="" out="" seed="" size="832*480"
prompt="A person is singing into a microphone, mouth moving with the lyrics, expressive face, natural head movement, soft stage lighting."
extra=()
while [[ $# -gt 0 ]]; do
    case "$1" in
        --input) input="$2"; shift 2 ;; --audio) audio="$2"; shift 2 ;; --out) out="$2"; shift 2 ;;
        --prompt) prompt="$2"; shift 2 ;; --seed) seed="$2"; shift 2 ;;
        --) shift; extra=("$@"); break ;;
        *) echo "unknown: $1" >&2; exit 2 ;;
    esac
done

# 14B on a 16 GB card: the model is moved to the CPU between stages (--offload_model), the weights are converted to bf16 as they load and the
# text encoder stays on the CPU. 480p (832*480); pass `-- --size 1024*704` for the size of its README. The number of clips follows the audio.
cd /opt/Wan2.2
args=(--task s2v-14B --size "$size" --ckpt_dir /weights/Wan2.2-S2V-14B --offload_model True --convert_model_dtype --t5_cpu
      --prompt "$prompt" --image "$input" --audio "$audio" --save_file "$out")
[[ -z "$seed" ]] || args+=(--base_seed "$seed")
python generate.py "${args[@]}" "${extra[@]}"
[[ -s "$out" ]] || { echo "[wan-s2v] no video was written" >&2; exit 1; }
echo "[wan-s2v] wrote $out"
