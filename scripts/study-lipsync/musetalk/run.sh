#!/usr/bin/env bash
# scripts/study-lipsync/musetalk/run.sh: MuseTalk 1.5: fixes the mouth region of an existing clip so it sings the given audio.
#
#   bash scripts/study-lipsync/musetalk/run.sh --video clip.mp4 --audio vocals.wav --out out/musetalk.mp4 [--gpu 0] [--online] [-- extra args]
#
# The first run builds the image (it compiles mmcv: long, and the one step that may fail) and downloads the weights (about 4 GB) into
# LIPSYNC_WEIGHTS, never into the repository. Needs Docker with the NVIDIA container toolkit; small in video memory. The clip should be 25 fps.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../lib.sh"
lipsync_run musetalk video "$@"
