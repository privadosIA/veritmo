#!/usr/bin/env bash
# scripts/measure-environment.sh
#
# Measures what makes the reading of the machine slow on a server with an NVIDIA card (the environment report that /setup/ and the dashboard ask for, and the
# wait before the first phase of a run). Run it on the server, in the container if that is where Veritmo runs:
#
#   VERITMO_TOKEN=<key> bash scripts/measure-environment.sh [http://127.0.0.1:4666]
#
# It prints: (1) whether the driver's persistence mode is on, (2) how long each nvidia-smi query takes, three times, (3) the report four times, with the time of
# each part (the Server-Timing header of GET /api/environment): the first reading, the next ones at once, and after two seconds. To see every call of nvidia-smi
# that a run makes (and what each took), start the server with VERITMO_LOG_SMI=1 and read its log while a run starts.
set -euo pipefail
URL="${1:-http://127.0.0.1:4666}"
TOKEN="${VERITMO_TOKEN:-}"
now() { date +%s.%N; }
span() { awk -v a="$1" -v b="$2" 'BEGIN {printf "%.2f", b - a}'; }

echo "== 1. persistence mode (it should be Enabled: with it off, every nvidia-smi wakes the driver)"
if command -v nvidia-smi >/dev/null 2>&1; then
    nvidia-smi --query-gpu=index,name,persistence_mode --format=csv,noheader 2>&1 || true
else
    echo "nvidia-smi is not here: nothing to measure on the card"
fi

if command -v nvidia-smi >/dev/null 2>&1; then
    echo
    echo "== 2. each nvidia-smi query, three times (seconds)"
    for q in "--version" "--query-gpu=index,name,memory.total,driver_version --format=csv,noheader" "--query-gpu=index,uuid --format=csv,noheader" \
             "--query-gpu=index,name,memory.free,memory.total --format=csv,noheader,nounits" "--query-compute-apps=pid,used_memory --format=csv,noheader,nounits"; do
        line=""
        for _ in 1 2 3; do t0="$(now)"; nvidia-smi $q >/dev/null 2>&1 || true; line+=" $(span "$t0" "$(now)")"; done
        printf '  %-95s%s\n' "nvidia-smi $q" "$line"
    done
fi

echo
echo "== 3. GET $URL/api/environment (total seconds, then the part of each: milliseconds, the longest first)"
hdr=()
[[ -z "$TOKEN" ]] || hdr=(-H "Authorization: Bearer $TOKEN")
for n in 1 2 3 4; do
    [[ "$n" != 4 ]] || sleep 2
    t0="$(now)"
    timing="$(curl -s -o /dev/null -D - "${hdr[@]}" "$URL/api/environment" | tr -d '\r' | awk 'tolower($1) == "server-timing:" {sub(/^[^:]*: */, ""); print}')"
    printf '  reading %d%s: %s s\n    %s\n' "$n" "$([[ "$n" == 4 ]] && echo " (after 2 s)")" "$(span "$t0" "$(now)")" "${timing:-no Server-Timing: is this an old version?}"
done
