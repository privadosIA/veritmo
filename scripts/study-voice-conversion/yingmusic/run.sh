#!/usr/bin/env bash
# scripts/study-voice-conversion/yingmusic/run.sh: YingMusic-SVC, original code, FOR LISTENING COMPARISON ONLY (never ported, never in the product):
# the vocals sung with the voice of a recording (it uses the first 25 s of it). Weights CC BY-NC 4.0; the code says it is built on Seed-VC (GPL-3.0).
#
#   bash scripts/study-voice-conversion/yingmusic/run.sh --vocals vocals.wav --voice recording.wav --out out/yingmusic.wav [--gpu 0] [--dry-run] [-- extra]
#
# The first run builds the image and downloads about 6 GB into VC_WEIGHTS; the next ones run with no network.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../lib.sh"
vc_run yingmusic recording "$@"
