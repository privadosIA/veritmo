#!/usr/bin/env bash
# scripts/fetch-components.sh
#
# Downloads a components release into a folder: its components.json and every archive of it that the release itself publishes, checking the SHA-256
# and the size each one has in the manifest, and the manifest against the hash components.lock records. It is what the release workflow
# (.github/workflows/release-binaries.yml) does before packing the archives that carry the programs (scripts/package-release.sh --components).
#
#   bash scripts/fetch-components.sh <components-YYYY.MM.N> <out-dir> [--system linux|windows|macos] [--arch x64|arm64]
#
# --system and --arch limit it to the archives of that system (default: all). COMPONENTS_REPO=owner/name changes the repository (default
# privadosIA/veritmo); COMPONENTS_BASE=<address> replaces https://github.com/<repo>/releases/download.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TAG="${1:-}"; OUT="${2:-}"; shift 2 2>/dev/null || true
[[ "$TAG" =~ ^components-[0-9]{4}\.[0-9]{2}\.[0-9]+$ && -n "$OUT" ]] || { sed -n '2,/^set /p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//' >&2; exit 2; }
SYSTEM=""; ARCH=""
while [[ $# -gt 0 ]]; do
    case "$1" in
        --system) SYSTEM="${2:?}"; shift 2 ;;
        --arch) ARCH="${2:?}"; shift 2 ;;
        *) echo "[fetch-components] unknown option: $1" >&2; exit 2 ;;
    esac
done
REPO="${COMPONENTS_REPO:-privadosIA/veritmo}"
BASE="${COMPONENTS_BASE:-https://github.com/${REPO}/releases/download}"
BASE="${BASE%/}/${TAG}"
sha256_of() { { sha256sum "$1" 2>/dev/null || shasum -a 256 "$1"; } | cut -d' ' -f1; }

mkdir -p "$OUT"
curl -fsSL --retry 3 "${BASE}/components.json" -o "$OUT/components.json" || { echo "[fetch-components] cannot download ${BASE}/components.json" >&2; exit 1; }
grep -q "\"release\": \"${TAG}\"" "$OUT/components.json" || { echo "[fetch-components] components.json is not the manifest of ${TAG}" >&2; exit 1; }

# the manifest must be the one the lock names (when it names one)
LOCKED="$(grep -E "^${TAG} [0-9a-f]{64}$" "$ROOT/components.lock" 2>/dev/null | cut -d' ' -f2 || true)"
if [[ -n "$LOCKED" && "$(sha256_of "$OUT/components.json")" != "$LOCKED" ]]; then
    echo "[fetch-components] the components.json of ${TAG} does not match the hash in components.lock" >&2; exit 1
fi

# name, sha256 and size of each archive the release publishes (its address starts with this release's), one per line
LIST="$(python3 -I - "$OUT/components.json" "$BASE/" "$SYSTEM" "$ARCH" <<'PYEOF'
import json, sys
path, base, system, arch = sys.argv[1:5]
for e in json.load(open(path)).get("components", []):
    url = e.get("url", "")
    if not url.startswith(base):
        continue
    if (system and e.get("system") != system) or (arch and e.get("arch") != arch):
        continue
    print(url[len(base):], e["sha256"], e.get("size", 0))
PYEOF
)"
[[ -n "$LIST" ]] || { echo "[fetch-components] ${TAG} publishes no archive for ${SYSTEM:-any system} ${ARCH}" >&2; exit 1; }
while read -r name want size; do
    [[ "$name" != */* && "$name" != .* ]] || { echo "[fetch-components] a name that is not a plain file name: $name" >&2; exit 1; }
    echo "[fetch-components] ${name}"
    curl -fsSL --retry 3 "${BASE}/${name}" -o "$OUT/$name" || { echo "[fetch-components] cannot download ${name}" >&2; exit 1; }
    got="$(sha256_of "$OUT/$name")"
    [[ "$got" == "$want" ]] || { rm -f "$OUT/$name"; echo "[fetch-components] ${name} does not match the SHA-256 of the manifest (${got} instead of ${want})" >&2; exit 1; }
    if [[ "$size" -gt 0 ]]; then
        [[ "$(wc -c <"$OUT/$name" | tr -d ' ')" == "$size" ]] || { rm -f "$OUT/$name"; echo "[fetch-components] ${name} has not the size of the manifest" >&2; exit 1; }
    fi
done <<<"$LIST"
echo "[fetch-components] ${TAG}: $(echo "$LIST" | wc -l | tr -d ' ') archives in $OUT"
