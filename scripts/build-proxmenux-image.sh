#!/usr/bin/env bash
# scripts/build-proxmenux-image.sh
#
# Builds the catalog image (deploy/proxmenux/Dockerfile) from the Linux archive of a release, and looks inside it with check-image.sh.
#
#   bash scripts/build-proxmenux-image.sh --archive veritmo-vX.Y.Z-linux-x64.tar.gz --tag name:tag [--keep "id id..."]
#
# The image holds no engines: the components/ folder of the archive is left out. --keep leaves inside the archives of the named components (only
# for a version whose components release does not publish them yet).
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ARCHIVE=""; TAG=""; KEEP=""
while [[ $# -gt 0 ]]; do
    case "$1" in
        --archive) ARCHIVE="${2:?}"; shift 2 ;;
        --tag) TAG="${2:?}"; shift 2 ;;
        --keep) KEEP="${2:?}"; shift 2 ;;
        *) sed -n '2,/^set /p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//' >&2; exit 2 ;;
    esac
done
[[ -f "$ARCHIVE" && -n "$TAG" ]] || { echo "build-proxmenux-image: --archive <file> and --tag <name> are needed" >&2; exit 2; }

CTX="$(mktemp -d "${TMPDIR:-/tmp}/proxmenux-image.XXXXXX")"
trap 'rm -rf "$CTX"' EXIT
mkdir -p "$CTX/veritmo"
tar -xzf "$ARCHIVE" -C "$CTX/veritmo" --strip-components=1
if [[ -d "$CTX/veritmo/components" ]]; then
    for f in "$CTX/veritmo/components"/*; do
        name="$(basename "$f")"; keep=""
        [[ "$name" == components.json && -n "$KEEP" ]] && keep=1
        for id in $KEEP; do [[ "$name" == "$id"-linux-* ]] && keep=1; done
        [[ -n "$keep" ]] || rm -rf "$f"
    done
    rmdir "$CTX/veritmo/components" 2>/dev/null || true
fi
cp "$ROOT/deploy/proxmenux/entrypoint.sh" "$CTX/"
VERSION="$(basename "$ARCHIVE" | sed -n 's/^veritmo-\(.*\)-linux-x64\.tar\.gz$/\1/p')"
docker build -f "$ROOT/deploy/proxmenux/Dockerfile" --build-arg VERSION="${VERSION:-dev}" -t "$TAG" "$CTX"
bash "$ROOT/scripts/check-image.sh" "$TAG"
