#!/usr/bin/env bash
# scripts/study-lipsync/syncnet.sh: the lip-sync score of any output video, with SyncNet in its own container.
#
#   bash scripts/study-lipsync/syncnet.sh --video out/latentsync.mp4 [--json out/latentsync.sync.json] [--gpu 0] [--online]
#
# Prints {"lse_c": ..., "lse_d": ..., "av_offset_frames": ..., "tracks": N}: LSE-C is the confidence (higher is better; real footage is around
# 7-9), LSE-D the distance (lower is better; around 6-7), the offset the frames the audio is out of step (0 is perfect). The video must have
# its audio track and one face in view. The first run builds the image and downloads two files (145 MB) into LIPSYNC_WEIGHTS.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

video="" json="" gpu=0 online=0
while [[ $# -gt 0 ]]; do
    case "$1" in
        --video) video="$2"; shift 2 ;;
        --json) json="$2"; shift 2 ;;
        --gpu) gpu="$2"; shift 2 ;;
        --online) online=1; shift ;;
        -h|--help) sed -n '2,/^set /p' "$0" | grep '^#' | sed 's/^# \{0,1\}//'; exit 0 ;;
        *) die "unknown option: $1 (see --help)" ;;
    esac
done
[[ -n "$video" ]] || die "--video is needed (see --help)"
[[ "$gpu" =~ ^[0-9]+$ ]] || die "--gpu is the number of the card"
video="$(abs_file "$video")"

ensure_image syncnet
ensure_weights syncnet
w="$(weights_dir syncnet)"
args=(run --rm --name lipsync-syncnet --gpus "device=${gpu}" --shm-size 2g --user "$(id -u):$(id -g)" -e HOME=/tmp -e HF_HUB_OFFLINE=1
    -v "${w}:/weights:ro" -v "${video}:/in/video.${video##*.}:ro")
[[ "$online" == 1 ]] || args+=(--network none)
status=0
res="$("$DOCKER" "${args[@]}" "$(image_of syncnet)" eval --video "/in/video.${video##*.}")" || status=$?
line="$(printf '%s\n' "$res" | grep '^LIPSYNC_RESULT ' | tail -1 | sed 's/^LIPSYNC_RESULT //')"
[[ -n "$line" ]] || die "SyncNet gave no result (exit ${status})"
echo "$line"
[[ -z "$json" ]] || { mkdir -p "$(dirname "$json")"; printf '%s\n' "$line" > "$json"; }
exit "$status"
