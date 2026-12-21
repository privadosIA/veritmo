#!/usr/bin/env bash
# Inside the image: `fetch` downloads the weights; `run --vocals F --voice F --out F [--seed N] [-- extra]`.
set -euo pipefail
cmd="${1:-}"; shift || true
case "$cmd" in
    fetch) exec python /opt/fetch.py ;;
    run) ;;
    *) echo "usage: fetch | run --vocals F --voice F --out F [--seed N]" >&2; exit 2 ;;
esac

vocals="" voice="" out="" seed="" shifted="True" extra=()
while [[ $# -gt 0 ]]; do
    case "$1" in
        --vocals) vocals="$2"; shift 2 ;; --voice) voice="$2"; shift 2 ;; --out) out="$2"; shift 2 ;;
        --seed) seed="$2"; shift 2 ;;
        --) shift; extra=("$@"); break ;;
        *) echo "unknown: $1" >&2; exit 2 ;;
    esac
done
[[ ${#extra[@]} -eq 0 ]] || shifted="${extra[0]}"   # `-- False` turns the pitch shift of the source off (the script's own `shifted_src`)

cd /opt/Amphion
mkdir -p ckpts && ln -sfn /weights/Vevo2 ckpts/Vevo2
# The reference script (infer_vevo2_fm.py, style-preserved VC/SVC) has its input paths written in its `__main__`: this driver calls its two functions
# with the arguments instead, and stops its snapshot_download from going to the network (the files are in /weights already). Nothing of the code is edited.
python - "$vocals" "$voice" "$out" "${seed:-}" "$shifted" <<'PY'
import sys, random
import numpy as np
import torch
vocals, voice, out, seed, shifted = sys.argv[1:6]
if seed:
    random.seed(int(seed)); np.random.seed(int(seed)); torch.manual_seed(int(seed)); torch.cuda.manual_seed_all(int(seed))
import models.svc.vevo2.infer_vevo2_fm as m
m.snapshot_download = lambda **kw: "/weights/Vevo2"
m.inference_pipeline = m.load_inference_pipeline()
m.vevo2_fm(vocals, voice, out, shifted_src=(shifted == "True"))
print("[vevo2] wrote", out)
PY
