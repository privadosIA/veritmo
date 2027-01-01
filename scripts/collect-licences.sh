#!/usr/bin/env bash
# scripts/collect-licences.sh
#
# Gathers into one folder the licence texts of everything of other people's that travels inside the program: the fonts, the libraries and drawings embedded
# in it, Go itself and every Go module compiled in. It FAILS when one is missing, so a release or an image cannot be made without it
# (scripts/package-release.sh and the Dockerfile call it; internal/architecture runs it in the tests).
#
#   bash scripts/collect-licences.sh --out <dir> [--tags <build tags>]     GOOS and GOARCH of the environment say for which system
#
# A new font, minified library or other file of another party under internal/ has to be declared below with its licence; one that is not declared fails.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT=""; TAGS=""
while [[ $# -gt 0 ]]; do
    case "$1" in
        --out) OUT="${2:?}"; shift 2 ;;
        --tags) TAGS="${2-}"; shift 2 ;;
        -h|--help) sed -n '2,/^set /p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//'; exit 0 ;;
        *) echo "collect-licences: unknown option '$1'" >&2; exit 2 ;;
    esac
done
[[ -n "$OUT" ]] || { echo "collect-licences: --out is needed" >&2; exit 2; }
cd "$HERE"
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"
MISSING=0
missing() { echo "collect-licences: $*" >&2; MISSING=1; }
# take SOURCE DEST: copies a licence text to $OUT/DEST
take() {
    [[ -s "$1" ]] || { missing "$1 is not there or is empty"; return 0; }
    mkdir -p "$(dirname "$OUT/$2")"
    cp "$1" "$OUT/$2"
}

# --- the fonts: <family>-<weight>.woff2 has <family>.LICENSE.txt beside it ----------------------------------------------------------
FONTS=internal/music/musicmotion/fonts
for f in "$FONTS"/*.woff2; do
    family="$(basename "$f" .woff2 | sed -E 's/-[0-9]+$//')"
    take "$FONTS/$family.LICENSE.txt" "fonts/$family.txt"
done

# --- the other files of other parties: the file and the text that goes with it -------------------------------------------------------
DECLARED=(
    "internal/setup/web/fonts/geist-latin-wght-normal.woff2|internal/setup/web/fonts/OFL-Geist.txt|fonts/geist.txt"
    "internal/setup/web/fonts/plus-jakarta-sans-latin-wght-normal.woff2|internal/setup/web/fonts/OFL-PlusJakartaSans.txt|fonts/plus-jakarta-sans.txt"
    "internal/music/musicmotion/looks/three.min.js|internal/music/musicmotion/looks/three.LICENSE.txt|three.js.txt"
    "internal/music/musicmotion/looks/drawings.json|internal/music/musicmotion/looks/drawings.LICENSE.txt|tabler-icons.txt"
    "internal/video/shadertrans/shaders.json|internal/video/shadertrans/LICENSE-hyperframes.txt|hyperframes-shaders.txt"
)
for d in "${DECLARED[@]}"; do
    IFS='|' read -r file text as <<<"$d"
    [[ -f "$file" ]] || continue   # a tree may not carry it
    take "$text" "$as"
done
while IFS= read -r file; do
    case "$file" in "$FONTS"/*) continue ;; */testdata/*) continue ;; esac
    known=0
    for d in "${DECLARED[@]}"; do [[ "${d%%|*}" == "$file" ]] && known=1; done
    (( known )) || missing "$file is of another party and no licence is declared for it (scripts/collect-licences.sh)"
done < <(find internal cmd -type f \( -name '*.woff' -o -name '*.woff2' -o -name '*.ttf' -o -name '*.otf' -o -name '*.min.js' -o -name '*.wasm' \) | sort)

# --- Go and the modules compiled in -------------------------------------------------------------------------------------------------
take scripts/lib/licences/Go-LICENSE.txt go/go.txt
# for each package compiled in, the folder of its module and its own: a module may carry licences of code it vendors beside that code
PKGS="$(go list -deps ${TAGS:+-tags "$TAGS"} -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}|{{.Module.Dir}}|{{.Dir}}{{end}}{{end}}' ./cmd/veritmo)"
[[ -n "$PKGS" ]] || missing "go list named no module"
# the folders to look in, each once: that of every package and those above it up to its module's (no associative arrays: macOS has bash 3.2)
DIRS="$(while IFS='|' read -r mod moddir dir; do
    [[ -n "$mod" ]] || continue
    while :; do
        printf '%s|%s|%s\n' "$mod" "$moddir" "$dir"
        [[ "$dir" == "$moddir" ]] && break
        dir="$(dirname "$dir")"
    done
done <<<"$PKGS" | sort -u)"
while IFS='|' read -r mod moddir dir; do
    [[ -n "$mod" ]] || continue
    rel="${dir#"$moddir"}"
    for f in "$dir"/*; do
        [[ -f "$f" ]] || continue
        case "$(basename "$f" | tr 'A-Z' 'a-z')" in
            *.go) ;;
            licen[cs]e* | copying* | notice* | patents* | *-license | *-license.*)
                to="$OUT/go/modules/${mod//\//_}$rel/$(basename "$f")"
                mkdir -p "$(dirname "$to")"
                rm -f "$to"   # the module cache is read only, and so would the copy be
                cp "$f" "$to"
                chmod u+w "$to" ;;
        esac
    done
done <<<"$DIRS"
while IFS= read -r mod; do
    [[ -n "$mod" ]] || continue
    ls "$OUT/go/modules/${mod//\//_}" 2>/dev/null | grep -qiE '^(licen[cs]e|copying)' || missing "the Go module $mod has no licence file"
done < <(cut -d'|' -f1 <<<"$PKGS" | sort -u)

(( MISSING == 0 )) || { echo "collect-licences: a licence is missing: nothing that carries this program may be published without it" >&2; exit 1; }
echo "collect-licences: $(find "$OUT" -type f | wc -l | tr -d ' ') licence texts in $OUT"
