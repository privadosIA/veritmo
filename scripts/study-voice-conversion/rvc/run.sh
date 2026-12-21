#!/usr/bin/env bash
# scripts/study-voice-conversion/rvc/run.sh: RVC inference: the vocals sung with the voice of a trained model (`--voice model.pth`, optionally its `--index`).
# The model is the person's own and stays outside the repository; the base files (HuBERT, RMVPE) come from the Hugging Face repository pinned in fetch.py.
#
#   bash scripts/study-voice-conversion/rvc/run.sh --vocals vocals.wav --voice model.pth [--index model.index] --out out/rvc.wav [--gpu 0] [--dry-run] [-- --pitch 0]
#
# After `--`: options of infer/cli.py (--pitch semitones, --protect, --rms-mix-rate, --f0-method). Training: rvc/train.sh.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../lib.sh"
vc_run rvc model "$@"
