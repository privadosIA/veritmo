#!/usr/bin/env bash
# scripts/lock-components.sh
#
# Records which components release this version of Veritmo was tested with: one line in components.lock, the tag and the SHA-256 of
# that release's components.json (docs/RELEASING.md). The installer of a later change reads it, downloads the components.json of that tag
# and refuses it if its hash is not the one written here.
#
#   bash scripts/lock-components.sh components-2026.12.1            # fetches components.json from the public release
#   bash scripts/lock-components.sh components-2026.12.1 file.json  # a components.json you already have (it must be the release's)
#
# COMPONENTS_REPO=owner/name changes the repository (default privadosIA/veritmo).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TAG="${1:-}"; FILE="${2:-}"
[[ "$TAG" =~ ^components-[0-9]{4}\.[0-9]{2}\.[0-9]+$ ]] || { sed -n '2,/^set /p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//' >&2; exit 2; }
REPO="${COMPONENTS_REPO:-privadosIA/veritmo}"

TMP="$(mktemp -d "${TMPDIR:-/tmp}/lock-components.XXXXXX")"
trap 'rm -rf "$TMP"' EXIT
if [[ -z "$FILE" ]]; then
    FILE="$TMP/components.json"
    curl -fsSL "https://github.com/${REPO}/releases/download/${TAG}/components.json" -o "$FILE" \
        || { echo "lock-components: cannot download components.json of ${TAG} from ${REPO}" >&2; exit 1; }
fi
[[ -s "$FILE" ]] || { echo "lock-components: $FILE is empty or missing" >&2; exit 1; }
# the file must be the manifest of that very release
grep -q "\"release\": \"${TAG}\"" "$FILE" || { echo "lock-components: $FILE is not the components.json of ${TAG}" >&2; exit 1; }

if command -v sha256sum >/dev/null 2>&1; then SUM="$(sha256sum "$FILE" | cut -d' ' -f1)"; else SUM="$(shasum -a 256 "$FILE" | cut -d' ' -f1)"; fi
{
    echo "# The components release this version of Veritmo was tested with: its tag and the SHA-256 of its components.json."
    echo "# Written by scripts/lock-components.sh (docs/RELEASING.md); read by the installer."
    echo "${TAG} ${SUM}"
} > "$ROOT/components.lock"
echo "lock-components: components.lock -> ${TAG} ${SUM}"
