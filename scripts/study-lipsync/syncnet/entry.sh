#!/usr/bin/env bash
# Inside the image: `fetch` downloads the two weight files; `eval --video MP4` prints one line `LIPSYNC_RESULT {json}` on stdout (the logs go to stderr).
set -euo pipefail
cmd="${1:-}"; shift || true
case "$cmd" in
    fetch) exec python /opt/fetch.py ;;
    eval) ;;
    *) echo "usage: fetch | eval --video F" >&2; exit 2 ;;
esac
video=""
while [[ $# -gt 0 ]]; do
    case "$1" in --video) video="$2"; shift 2 ;; *) echo "unknown: $1" >&2; exit 2 ;; esac
done

cd /opt/syncnet
mkdir -p data detectors/s3fd/weights
ln -sfn /weights/syncnet/auxiliary/syncnet_v2.model data/syncnet_v2.model
ln -sfn /weights/syncnet/auxiliary/sfd_face.pth detectors/s3fd/weights/sfd_face.pth

data="$(mktemp -d)"; ref=clip
# --min_track 50: the clips of the study are 4-8 s (100-200 frames); the default 100 would drop the short ones (LatentSync's own evaluation uses 50)
python run_pipeline.py --videofile "$video" --reference "$ref" --data_dir "$data" --min_track 50 >&2
if ! ls "$data/pycrop/$ref"/0*.avi >/dev/null 2>&1; then
    echo 'LIPSYNC_RESULT {"error": "no face track found in the video"}'
    exit 3
fi
python run_syncnet.py --videofile "$video" --reference "$ref" --data_dir "$data" 2>&1 >/dev/null | tee "$data/syncnet.log" >&2

# one block of three lines per face track; the score of the video is their mean (a singer has one track)
python - "$data/syncnet.log" <<'PY'
import json, re, sys
text = open(sys.argv[1]).read()
off = [int(x) for x in re.findall(r"AV offset:\s*(-?\d+)", text)]
dist = [float(x) for x in re.findall(r"Min dist:\s*(-?[\d.]+)", text)]
conf = [float(x) for x in re.findall(r"Confidence:\s*(-?[\d.]+)", text)]
if not (off and len(off) == len(dist) == len(conf)):
    print('LIPSYNC_RESULT ' + json.dumps({"error": "SyncNet printed no scores"}))
    sys.exit(4)
mean = lambda v: round(sum(v) / len(v), 3)
print('LIPSYNC_RESULT ' + json.dumps({"lse_c": mean(conf), "lse_d": mean(dist), "av_offset_frames": mean(off), "tracks": len(off)}))
PY
