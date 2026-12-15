#!/usr/bin/env bash
# scripts/check-components.sh
#
# Looks inside an archive of a components release BEFORE it is uploaded and fails when it holds what no published archive may hold.
#
#   bash scripts/check-components.sh <archive.tar.gz|archive.zip> [--notice LICENSES/<file>]...
#
# --notice names the licence file the archive must carry for the program it holds (the manifest's licence.notice; the workflow gives
# one per notice of the entry and one more per library it includes). The archive is refused when it holds
#   - what scripts/lib/path-rules.awk refuses (the same rules as scripts/check-image.sh): model files, a .bin over 10 MB, a file over
#     300 MB that is not a library (a program with the code of five generations of NVIDIA cards, like `sd` with CUDA, weighs about 240 MB),
#     Stable Fast 3D, Chrome for Testing;
#   - no LICENSES/ folder, an empty one, or a notice named with --notice that is not in it;
#   - an NVIDIA library that is not in the redistributable list of the CUDA Toolkit EULA (Attachment A: the CUDA runtime, cuBLAS, cuFFT,
#     cuSPARSE, cuSOLVER, cuRAND, NPP, nvJPEG, NVRTC, NVVM, nvJitLink, CUPTI, NVTX; cuDNN, NCCL, the driver and the rest are not), or one
#     of them without LICENSES/NVIDIA-CUDA-EULA.txt next to it. See docs/COMPONENTS.md.
#
# It prints the offending paths and exits 1; 0 when the archive is clean; 2 on a usage error or an archive it cannot read (it fails closed).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MODEL_BIN_BYTES="${MODEL_BIN_BYTES:-10485760}"
BIG_FILE_BYTES="${BIG_FILE_BYTES:-314572800}"   # 300 MB for a components archive (scripts/check-image.sh keeps 200 MB for the images)

usage() { sed -n '2,/^set /p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//'; }
ARCHIVE=""; NOTICES=()
while [[ $# -gt 0 ]]; do
    case "$1" in
        --notice) NOTICES+=("${2:?--notice needs a path}"); shift 2 ;;
        -h|--help) usage; exit 0 ;;
        -*) echo "check-components: unknown option '$1'" >&2; usage >&2; exit 2 ;;
        *) [[ -z "$ARCHIVE" ]] || { usage >&2; exit 2; }; ARCHIVE="$1"; shift ;;
    esac
done
[[ -n "$ARCHIVE" ]] || { usage >&2; exit 2; }
[[ -f "$ARCHIVE" ]] || { echo "check-components: $ARCHIVE is not a file" >&2; exit 2; }

WORK="$(mktemp -d "${TMPDIR:-/tmp}/check-components.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT
TREE="$WORK/tree"; mkdir -p "$TREE"
case "$ARCHIVE" in
    *.tar.gz|*.tgz|*.tar) tar -xf "$ARCHIVE" -C "$TREE" || { echo "check-components: cannot read $ARCHIVE" >&2; exit 2; } ;;
    *.zip)
        if command -v unzip >/dev/null 2>&1; then unzip -q "$ARCHIVE" -d "$TREE" || { echo "check-components: cannot read $ARCHIVE" >&2; exit 2; }
        else tar -xf "$ARCHIVE" -C "$TREE" || { echo "check-components: cannot read $ARCHIVE (no unzip, and tar cannot read zip here)" >&2; exit 2; }; fi ;;
    *) echo "check-components: $ARCHIVE is neither .tar.gz nor .zip" >&2; exit 2 ;;
esac

BAD="$WORK/bad.txt"; : > "$BAD"
NAME="$(basename "$ARCHIVE")"

# the files, "size<TAB>path", with the paths relative to the archive
LIST="$WORK/files.txt"
( cd "$TREE" && find . -type f -exec wc -c {} + ) | awk '$2 != "total" { size = $1; path = $0; sub(/^ *[0-9]+ \.\//, "", path); printf "%s\t%s\n", size, path }' > "$LIST" \
    || { echo "check-components: cannot list $ARCHIVE" >&2; exit 2; }
[[ -s "$LIST" ]] || { echo "check-components: $ARCHIVE is empty" >&2; exit 2; }

# 1. the rules shared with check-image.sh (libraries of any system may be large; Chrome is never allowed here)
awk -v label="$NAME" -v modelbin="$MODEL_BIN_BYTES" -v big="$BIG_FILE_BYTES" -v chrome=0 \
    -v libre='[.](so([.][0-9]+)*|a|dll|lib|dylib)$' -f "$ROOT/scripts/lib/path-rules.awk" "$LIST" >> "$BAD" \
    || { echo "check-components: cannot analyse $ARCHIVE" >&2; exit 2; }

# 2. the licences
if ! awk -F'\t' '$2 ~ /^LICENSES\// && $1 + 0 > 0 { found = 1 } END { exit !found }' "$LIST"; then
    echo "  $NAME: has no LICENSES/ folder with the licence of the programs inside" >> "$BAD"
fi
for notice in "${NOTICES[@]+"${NOTICES[@]}"}"; do
    if ! awk -F'\t' -v n="$notice" '$2 == n && $1 + 0 > 0 { found = 1 } END { exit !found }' "$LIST"; then
        echo "  $NAME: the notice $notice is not in the archive (or is empty)" >> "$BAD"
    fi
done

# 3. NVIDIA's libraries: only the redistributable ones of the CUDA EULA, with the EULA's text beside them
allowed='^(cudart|cufftw?|cublas|cublaslt|nvblas|cusparse|cusolver|cusolvermg|curand|npp[a-z]*|nvjpeg|nvrtc|nvrtc-builtins|nvvm|nvjitlink|libdevice|cupti|nvtoolsext|nvtx3interop)([^a-z]|$)'
nvidia='^(cuda|cudnn|cufile|cutensor|cusparselt|cudla|nccl|nvinfer|nvonnx|nvml|nvcuda|nvidia|nvfatbin|nvptx|nvcomp|nvcuvid|nvencodeapi|nvpl)'
have_nvidia=0
while IFS=$'\t' read -r _ path; do
    [[ "$path" == LICENSES/* ]] && continue   # the texts of the licences are not libraries
    base="$(basename "$path" | tr 'A-Z' 'a-z')"; base="${base#lib}"
    if [[ "$base" =~ $allowed ]]; then
        have_nvidia=1
    elif [[ "$base" =~ $nvidia ]]; then
        echo "  $NAME: /$path (NVIDIA library that the CUDA EULA does not list as redistributable)" >> "$BAD"
    fi
done < "$LIST"
if [[ "$have_nvidia" == 1 ]] && ! awk -F'\t' '$2 == "LICENSES/NVIDIA-CUDA-EULA.txt" && $1 + 0 > 0 { found = 1 } END { exit !found }' "$LIST"; then
    echo "  $NAME: holds NVIDIA libraries but no LICENSES/NVIDIA-CUDA-EULA.txt" >> "$BAD"
fi

if [[ -s "$BAD" ]]; then
    echo "check-components: $ARCHIVE holds what a published archive may not ($(wc -l < "$BAD" | tr -d ' ') problems):" >&2
    cat "$BAD" >&2
    exit 1
fi
echo "check-components: $ARCHIVE is clean ($(wc -l < "$LIST" | tr -d ' ') files)."
