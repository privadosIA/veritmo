#!/usr/bin/env bash
# Inside the image: `fetch` downloads the weights; `run --vocals F --voice F --out F [--seed N] [-- extra args of my_inference.py]`.
set -euo pipefail
cmd="${1:-}"; shift || true
case "$cmd" in
    fetch) exec python /opt/fetch.py ;;
    run) ;;
    *) echo "usage: fetch | run --vocals F --voice F --out F" >&2; exit 2 ;;
esac
vocals="" voice="" out="" seed="" extra=()
while [[ $# -gt 0 ]]; do
    case "$1" in
        --vocals) vocals="$2"; shift 2 ;; --voice) voice="$2"; shift 2 ;; --out) out="$2"; shift 2 ;;
        --seed) seed="$2"; shift 2 ;;
        --) shift; extra=("$@"); break ;;
        *) echo "unknown: $1" >&2; exit 2 ;;
    esac
done
cd /opt/YingMusic-SVC
ln -sfn /weights/checkpoints checkpoints
# its script writes ./outputs/<expname>/ and hardcodes the first 25 s of the reference; the vocals are the source, so no separation step is run
# (its source is "a vocals-only file"). Its snapshot is the one fetched, offline.
[[ -z "$seed" ]] || export PYTHONHASHSEED="$seed"
python my_inference.py --source "$vocals" --target "$voice" --diffusion-steps 100 --checkpoint /weights/model/YingMusic-SVC-full.pt \
    --expname study --cuda 0 --fp16 True --config ./configs/YingMusic-SVC.yml "${extra[@]}"
res="$(ls -t outputs/study/*.wav 2>/dev/null | head -1 || true)"
[[ -n "$res" && -s "$res" ]] || { echo "[yingmusic] no output was written (see the log above)" >&2; exit 1; }
cp "$res" "$out"
echo "[yingmusic] wrote $out"
