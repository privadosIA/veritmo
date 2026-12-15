#!/usr/bin/env bash
# scripts/export-lipsync-models.sh
#
# Makes the ONNX models of the EXPERIMENTAL lip sync (MuseTalk, see docs/LIPSYNC.md) in models/musetalk. They are made, not downloaded: nobody hosts them, and the
# training data of the UNet (HDTF) carries a licence risk that the person who makes them takes (dotnet/musetalk/THIRD_PARTY.md).
#
#   bash scripts/export-lipsync-models.sh                     # fetch the weights (about 4 GB), export them (a minute), write models/musetalk
#   bash scripts/export-lipsync-models.sh --out <dir>         # another folder (never inside dotnet/musetalk)
#   bash scripts/export-lipsync-models.sh --weights <dir>     # use PyTorch weights already there (the layout of the study: musetalkV15/, sd-vae/, whisper/)
#
# Python 3.11 is used here, once, and only here: the service that uses the models needs no Python. The environments (two: PyTorch, and the face
# models' converter) go in ~/.cache/veritmo-lipsync-export, never in the repository. Everything is fetched at the revisions pinned in
# dotnet/musetalk/tools/README.md and the files of MediaPipe are checked against their SHA-256. Safe to re-run: what is there is kept.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
SRC="${VERITMO_SERVICES_SRC:-${ROOT}/dotnet}/musetalk"
OUT="${ROOT}/models/musetalk"
WEIGHTS=""
WORK="${HOME}/.cache/veritmo-lipsync-export"

while [[ $# -gt 0 ]]; do
    case "$1" in
        --out) OUT="$2"; shift 2 ;;
        --weights) WEIGHTS="$2"; shift 2 ;;
        -h|--help) sed -n '2,13p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; exit 0 ;;
        *) echo "[export-lipsync-models] unknown option: $1" >&2; exit 2 ;;
    esac
done
[[ -n "${WEIGHTS}" ]] || WEIGHTS="${WORK}/weights"

say() { echo "[export-lipsync-models] $*"; }
die() { echo "[export-lipsync-models] ✗  $*" >&2; exit 1; }

[[ -f "${SRC}/tools/export_onnx.py" ]] || die "${SRC}/tools/export_onnx.py is not there (dotnet/musetalk is missing; or set VERITMO_SERVICES_SRC)"
PY="$(command -v python3.11 || true)"
[[ -n "${PY}" ]] || die "Python 3.11 is needed once, for the export (the pins of the tools are for that version): install python3.11 and run this again"
out_real="$(mkdir -p "${OUT}" && cd "${OUT}" && pwd -P)"
case "${out_real}/" in "$(cd "${SRC}" && pwd -P)/"*) die "--out (${OUT}) is inside the repository copy: the models are never kept in it" ;; esac

mkdir -p "${WORK}"
venv() { # venv <name> <requirements>
    if [[ ! -x "${WORK}/$1/bin/python" ]]; then
        say "making the $1 environment (Python 3.11) ..."
        "${PY}" -m venv "${WORK}/$1"
        "${WORK}/$1/bin/pip" install -q -r "$2"
    fi
}

# 1. the PyTorch weights, at pinned revisions (the UNet of MuseTalk 1.5, the VAE of Stable Diffusion, Whisper tiny)
if [[ ! -f "${WEIGHTS}/musetalkV15/unet.pth" || ! -d "${WEIGHTS}/sd-vae" || ! -d "${WEIGHTS}/whisper" ]]; then
    venv torch "${SRC}/tools/requirements-torch.txt"
    say "fetching the weights into ${WEIGHTS} (about 4 GB) ..."
    WEIGHTS="${WEIGHTS}" "${WORK}/torch/bin/python" - <<'PYEOF'
import os
from huggingface_hub import snapshot_download
w = os.environ["WEIGHTS"]
for repo, rev, sub, allow in [
    ("TMElyralab/MuseTalk", "b32b9e5e6dcb70f4c9206ca35d094a6e9eec5975", ".", ["musetalkV15/*", "LICENSE.txt", "NOTICE"]),
    ("stabilityai/sd-vae-ft-mse", "31f26fdeee1355a5c34592e401dd41e45d25a493", "sd-vae", ["config.json", "diffusion_pytorch_model.bin"]),
    ("openai/whisper-tiny", "169d4a4341b33bc18d8881c4b69c2e104e1cc0af", "whisper", ["config.json", "pytorch_model.bin", "preprocessor_config.json"]),
]:
    snapshot_download(repo, revision=rev, local_dir=os.path.join(w, sub), allow_patterns=allow)
PYEOF
fi

# 2. MediaPipe's face models (Apache-2.0), checked against the SHA-256 recorded in tools/README.md
fetch() { # fetch <url> <sha256> <file>
    [[ -f "$3" ]] || curl -fsSL "$1" -o "$3"
    echo "$2  $3" | sha256sum -c --quiet - || { rm -f "$3"; die "$3 does not match its recorded SHA-256"; }
}
fetch "https://storage.googleapis.com/mediapipe-models/face_landmarker/face_landmarker/float16/latest/face_landmarker.task" \
    64184e229b263107bc2b804c6625db1341ff2bb731874b0bcc2fe6544e0bc9ff "${WORK}/face_landmarker.task"
fetch "https://storage.googleapis.com/mediapipe-assets/face_detection_full_range.tflite" \
    3698b18f063835bc609069ef052228fbe86d9c9a6dc8dcb7c7c2d69aed2b181b "${WORK}/face_detection_full_range.tflite"

# 3. the export (each model is run through ONNX Runtime and compared with its source; it fails under the cosine thresholds)
venv torch "${SRC}/tools/requirements-torch.txt"
venv face "${SRC}/tools/requirements-face.txt"
say "exporting the face models ..."
"${WORK}/face/bin/python" "${SRC}/tools/export_onnx.py" --only face --face-task "${WORK}/face_landmarker.task" --face-full-range-tflite "${WORK}/face_detection_full_range.tflite" --out "${OUT}"
say "exporting the VAE, Whisper and the UNet ..."
"${WORK}/torch/bin/python" "${SRC}/tools/export_onnx.py" --only vae,whisper,unet --weights "${WEIGHTS}" --out "${OUT}"
say "Done: ${OUT}. Start the service from the Environment screen (it checks the files against models.json)."
