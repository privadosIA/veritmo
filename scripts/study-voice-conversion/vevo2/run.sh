#!/usr/bin/env bash
# scripts/study-voice-conversion/vevo2/run.sh: Vevo2, flow-matching-only path (style-preserved singing voice conversion): the vocals sung with the
# voice of a 10 to 30 s recording. Weights: CC BY-NC-ND 4.0, non-commercial only, fetched into VC_WEIGHTS, never into the repository.
#
#   bash scripts/study-voice-conversion/vevo2/run.sh --vocals vocals.wav --voice recording.wav --out out/vevo2.wav [--gpu 0] [--seed N] [--dry-run] [-- False]
#
# After `--`, `False` turns off the pitch shift of the source that the reference script applies by default (`shifted_src`).
# The first run builds the image and downloads about 11 GB of weights plus Whisper medium; the next ones run with no network.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../lib.sh"
vc_run vevo2 recording "$@"
