#!/usr/bin/env bash
# scripts/study-lipsync/latentsync/run.sh: LatentSync 1.5: fixes the mouth of an existing clip so it sings the given audio.
#
#   bash scripts/study-lipsync/latentsync/run.sh --video clip.mp4 --audio vocals.wav --out out/latentsync.mp4 [--gpu 0] [--seed 1247] [--online] [-- extra args]
#
# The first run builds the image and downloads the weights (about 6 GB) into LIPSYNC_WEIGHTS, never into the repository.
# Needs Docker with the NVIDIA container toolkit; 8 GB of video memory is enough. The clip is the Wan 2.2 5B one of the singer, with a face in view.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../lib.sh"
lipsync_run latentsync video "$@"
