#!/usr/bin/env bash
# scripts/study-lipsync/measure.sh: runs a command and measures it: wall time, peak video memory of the card, peak memory of the containers.
#
#   bash scripts/study-lipsync/measure.sh --gpu 0 --json out/longcat.measure.json [--video out/longcat.mp4] -- \
#        bash scripts/study-lipsync/longcat/run.sh --image portrait.png --audio vocals.wav --out out/longcat.mp4 --gpu 0
#
# --gpu is the card to watch (the same you give the model); --video is the output, to note its resolution and length (needs ffprobe on this machine).
# Video memory is what nvidia-smi says the card uses (the whole card, so run nothing else on it), as the benchmark of the setup does; RAM is what
# `docker stats` says the lipsync-* containers use. Both are sampled every --interval seconds (default 1), so a peak shorter than that is missed.
# The first run of a model also builds its image and downloads its weights: measure a second run, or the time is that of the build.
# Prints a JSON object and writes it to --json. The exit status is the one of the command.
set -uo pipefail

gpu=0 json="" video="" interval=1
while [[ $# -gt 0 ]]; do
    case "$1" in
        --gpu) gpu="$2"; shift 2 ;;
        --json) json="$2"; shift 2 ;;
        --video) video="$2"; shift 2 ;;
        --interval) interval="$2"; shift 2 ;;
        -h|--help) sed -n '2,/^set /p' "$0" | grep '^#' | sed 's/^# \{0,1\}//'; exit 0 ;;
        --) shift; break ;;
        *) echo "[measure] ✗  unknown option: $1 (see --help; the command goes after --)" >&2; exit 2 ;;
    esac
done
[[ $# -gt 0 ]] || { echo "[measure] ✗  no command given (after --)" >&2; exit 2; }
[[ "$gpu" =~ ^[0-9]+$ ]] || { echo "[measure] ✗  --gpu is the number of the card" >&2; exit 2; }
DOCKER="${VERITMO_DOCKER:-docker}"

have_smi=0; command -v nvidia-smi >/dev/null 2>&1 && have_smi=1
vram() { nvidia-smi -i "$gpu" --query-gpu=memory.used --format=csv,noheader,nounits 2>/dev/null | head -1 | tr -d ' '; }

# MiB from "12.3GiB / 31GiB" (the first number of docker stats' MemUsage), summed over the lipsync-* containers
ram_mib() {
    local ids; ids="$("$DOCKER" ps -q --filter name=lipsync- 2>/dev/null)" || return 0
    [[ -n "$ids" ]] || { echo 0; return 0; }
    # shellcheck disable=SC2086
    "$DOCKER" stats --no-stream --format '{{.MemUsage}}' $ids 2>/dev/null | LC_ALL=C awk '
        { v = $1; u = v; gsub(/[0-9.]/, "", u); sub(/[A-Za-z]+$/, "", v)
          m = (u == "GiB" || u == "GB") ? 1024 : (u == "MiB" || u == "MB") ? 1 : (u == "KiB" || u == "kB" || u == "KB") ? 1/1024 : (u == "TiB") ? 1048576 : 1/1048576
          s += v * m }
        END { printf "%d\n", s }'
}

base_vram=0; [[ $have_smi == 1 ]] && base_vram="$(vram)"; base_vram="${base_vram:-0}"
gpu_name=""; [[ $have_smi == 1 ]] && gpu_name="$(nvidia-smi -i "$gpu" --query-gpu=name --format=csv,noheader 2>/dev/null | head -1)"

peaks="$(mktemp)"; echo "$base_vram 0" > "$peaks"
sampler() {
    local pv=$base_vram pr=0 v r
    while :; do
        if [[ $have_smi == 1 ]]; then v="$(vram)"; [[ "${v:-0}" =~ ^[0-9]+$ ]] && (( v > pv )) && pv=$v; fi
        r="$(ram_mib)"; [[ "${r:-0}" =~ ^[0-9]+$ ]] && (( r > pr )) && pr=$r
        echo "$pv $pr" > "$peaks"
        sleep "$interval"
    done
}

start="${EPOCHREALTIME:-$SECONDS}"
sampler & sampler_pid=$!
"$@"; status=$?
end="${EPOCHREALTIME:-$SECONDS}"
kill "$sampler_pid" 2>/dev/null; wait "$sampler_pid" 2>/dev/null
read -r peak_vram peak_ram < "$peaks"; rm -f "$peaks"

res="" dur=""
if [[ -n "$video" && -f "$video" ]] && command -v ffprobe >/dev/null 2>&1; then
    res="$(ffprobe -v error -select_streams v:0 -show_entries stream=width,height -of csv=s=x:p=0 "$video" 2>/dev/null)"
    dur="$(ffprobe -v error -show_entries format=duration -of csv=p=0 "$video" 2>/dev/null)"
fi

out="$(python3 - "$start" "$end" "$status" "$gpu" "$gpu_name" "$base_vram" "$peak_vram" "$peak_ram" "$have_smi" "$res" "$dur" "$*" <<'PY'
import json, sys
start, end, status, gpu, gpu_name, base, peak_v, peak_r, smi, res, dur, cmd = sys.argv[1:13]
smi = smi == "1"
start, end = start.replace(",", "."), end.replace(",", ".")  # EPOCHREALTIME follows the decimal separator of the locale
print(json.dumps({
    "command": cmd,
    "exit_status": int(status),
    "wall_seconds": round(float(end) - float(start), 1),
    "gpu": int(gpu), "gpu_name": gpu_name or None,
    "baseline_vram_mb": int(base) if smi else None,
    "peak_vram_mb": int(peak_v) if smi else None,
    "peak_vram_over_baseline_mb": (int(peak_v) - int(base)) if smi else None,
    "peak_ram_mb": int(peak_r),
    "resolution": res or None,
    "output_seconds": round(float(dur), 2) if dur else None,
}, indent=2))
PY
)"
echo "$out"
[[ -z "$json" ]] || { mkdir -p "$(dirname "$json")"; printf '%s\n' "$out" > "$json"; }
exit "$status"
