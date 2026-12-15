#!/usr/bin/env bash
# scripts/study-lipsync/wan-s2v/run.sh: Wan 2.2 S2V 14B: one portrait + the vocal stem -> a video (speech and singing).
#
#   bash scripts/study-lipsync/wan-s2v/run.sh --image portrait.png --audio vocals.wav --out out/wan-s2v.mp4 [--gpu 0] [--seed 1] [--prompt "..."] [--online] [-- extra args of generate.py]
#
# The first run builds the image and downloads the weights (about 48 GB) into LIPSYNC_WEIGHTS, never into the repository.
# Needs Docker with the NVIDIA container toolkit. 14B: it does NOT run on a 16 GB card (measured 2026-12-09: the official generate.py loads the ~28 GB bf16 model onto the GPU and fails with CUDA out of memory).
# generate.py saves the video with its own audio track; the size is 832*480 unless you pass `-- --size 1024*704`.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../lib.sh"
lipsync_run wan-s2v image "$@"
