#!/usr/bin/env bash
# scripts/study-lipsync/longcat/run.sh: LongCat-Video-Avatar 1.5 (INT8, 8 steps): one portrait + the vocal stem -> a singing video.
#
#   bash scripts/study-lipsync/longcat/run.sh --image portrait.png --audio vocals.wav --out out/longcat.mp4 [--gpu 0] [--prompt "..."] [--online] [-- extra args]
#
# The first run builds the image (long: it compiles flash-attn) and downloads the weights (about 42 GB) into LIPSYNC_WEIGHTS, never into the repository.
# Needs Docker with the NVIDIA container toolkit. It has no seed option. 480p, 25 fps. Measured 2026-12-09: loading it takes more than 58 GB of RAM (it did not fit a 62 GB machine), so run it with LIPSYNC_MEMORY set.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../lib.sh"
lipsync_run longcat image "$@"
