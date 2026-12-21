#!/usr/bin/env bash
# Inside the image:
#   fetch                                         downloads the base files
#   run --vocals F --voice MODEL.pth --out F [--index F] [--seed N] [-- extra args of infer/cli.py]
#   train --dataset DIR --name NAME [--epochs N] [--batch N] [--sr 40k] [--seed N]    (outputs go to /out/{weights,indices,logs})
set -euo pipefail
cmd="${1:-}"; shift || true
cd /opt/RVC
link_assets() {
    mkdir -p assets
    for d in hubert_base rmvpe pretrained_v2; do ln -sfn "/weights/assets/$d" "assets/$d"; done
}
case "$cmd" in
    fetch) exec python /opt/fetch.py ;;
    run)
        vocals="" voice="" out="" index="" extra=()
        while [[ $# -gt 0 ]]; do
            case "$1" in
                --vocals) vocals="$2"; shift 2 ;; --voice) voice="$2"; shift 2 ;; --out) out="$2"; shift 2 ;;
                --index) index="$2"; shift 2 ;;
                --seed) echo "[rvc] inference has no seed option: --seed is ignored" >&2; shift 2 ;;
                --) shift; extra=("$@"); break ;;
                *) echo "unknown: $1" >&2; exit 2 ;;
            esac
        done
        link_assets
        # one speaker model: the model is the file; with no index the retrieval part is off (--index-rate 0), as the cli asks
        idx=(--index-rate 0); [[ -z "$index" ]] || idx=(--index "$index" --index-rate 0.75)
        python -m infer.cli --model "$voice" --input "$vocals" --output "$out" --overwrite "${idx[@]}" "${extra[@]}"
        [[ -s "$out" ]] || { echo "[rvc] nothing was written" >&2; exit 1; }
        echo "[rvc] wrote $out" ;;
    train)
        link_assets
        mkdir -p /out/weights /out/indices /out/logs
        rm -rf assets/weights assets/indices logs
        ln -sfn /out/weights assets/weights; ln -sfn /out/indices assets/indices; ln -sfn /out/logs logs
        exec python /opt/train_driver.py "$@" ;;
    *) echo "usage: fetch | run ... | train ..." >&2; exit 2 ;;
esac
