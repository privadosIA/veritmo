#!/usr/bin/env bash
# scripts/check-docs.sh
#
# Checks every relative Markdown link and #anchor in README.md and docs/*.md.
# Exits 0 when all resolve, 1 (naming the file and the link) when a target file
# or heading does not exist. External links (http, https, mailto) are not fetched.
#
#   bash scripts/check-docs.sh [root]      # root defaults to the project directory

set -uo pipefail
export LC_ALL="${LC_ALL:-C.UTF-8}"

ROOT="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
cd "$ROOT" || exit 2

# headings FILE: the GitHub-style anchors of a file, one per line (code fences skipped,
# duplicates numbered -1, -2 like the renderers do).
headings() {
    awk '
        /^```/ || /^~~~/ { fence = !fence; next }
        fence { next }
        /^#+[ \t]/ {
            h = $0
            sub(/^#+[ \t]+/, "", h)
            gsub(/[ \t]+#+[ \t]*$/, "", h)
            gsub(/`/, "", h)
            gsub(/\[([^]]*)\]\([^)]*\)/, "\\1", h)   # [text](url) -> text
            h = tolower(h)
            gsub(/[^[:alnum:] _-]/, "", h)
            gsub(/ /, "-", h)
            n = seen[h]++
            print (n ? h "-" n : h)
        }
    ' "$1"
}

# links FILE: "line<TAB>target" for every inline link outside code fences and spans.
links() {
    awk '
        /^```/ || /^~~~/ { fence = !fence; next }
        fence { next }
        {
            line = $0
            gsub(/`[^`]*`/, "", line)               # inline code is not a link
            while (match(line, /\]\([^) ]+[^)]*\)/)) {
                t = substr(line, RSTART + 2, RLENGTH - 3)
                sub(/[ \t]+".*$/, "", t)              # [x](url "title")
                print NR "\t" t
                line = substr(line, RSTART + RLENGTH)
            }
        }
    ' "$1"
}

bad=0
files=(README.md docs/*.md)
for f in "${files[@]}"; do
    [[ -f "$f" ]] || continue
    dir="$(dirname "$f")"
    while IFS=$'\t' read -r ln target; do
        case "$target" in
            http://*|https://*|mailto:*|"") continue ;;
        esac
        path="${target%%#*}"
        anchor=""
        [[ "$target" == *"#"* ]] && anchor="${target#*#}"
        if [[ -z "$path" ]]; then dest="$f"; else dest="$dir/$path"; fi
        if [[ ! -e "$dest" ]]; then
            echo "$f:$ln: broken link '$target' (no such file: $dest)"
            bad=1
            continue
        fi
        if [[ -n "$anchor" && "$dest" == *.md ]]; then
            if ! headings "$dest" | grep -qxF -- "$anchor"; then
                echo "$f:$ln: broken link '$target' (no heading '#$anchor' in $dest)"
                bad=1
            fi
        fi
    done < <(links "$f")
done

# The routes a skill names must exist: every `METHOD /api/path` in .claude/skills/*/SKILL.md has its path and its method in
# internal/server/openapi.yaml (the path as written there, with its {parameters}).
OPENAPI="${OPENAPI:-internal/server/openapi.yaml}"
if [[ -f "$OPENAPI" ]]; then
    for skill in .claude/skills/*/SKILL.md; do
        [[ -f "$skill" ]] || continue
        while IFS=$'\t' read -r ln method route; do
            found="$(awk -v route="$route" -v method="$(echo "$method" | tr 'A-Z' 'a-z')" '
                $0 == "  " route ":" { inroute = 1; next }
                /^  \// { inroute = 0 }
                inroute && $0 == "    " method ":" { print "yes"; exit }
            ' "$OPENAPI")"
            if [[ "$found" != "yes" ]]; then
                echo "$skill:$ln: the skill names '$method $route', which is not in $OPENAPI"
                bad=1
            fi
        done < <(grep -nE '`(GET|POST|PUT|PATCH|DELETE) /api/[A-Za-z0-9_{}./-]+' "$skill" | sed -E 's/^([0-9]+):.*/\1/' | sort -un | while read -r n; do
            sed -n "${n}p" "$skill" | grep -oE '`(GET|POST|PUT|PATCH|DELETE) /api/[A-Za-z0-9_{}./-]+' | tr -d '`' | while read -r m r; do printf '%s\t%s\t%s\n' "$n" "$m" "$r"; done
        done)
    done
fi

# The memory table of docs/INSTALL.md is generated from internal/capability/table.json: it must be the generated one. Only where the
# document has the markers and the checker is (a small tree of a test, or a tree without Go, has neither or cannot run it).
if [[ -f scripts/check-capability-table.sh ]] && grep -q 'capability-table:begin' docs/INSTALL.md 2>/dev/null && command -v go >/dev/null 2>&1; then
    bash scripts/check-capability-table.sh "$ROOT" >&2 || bad=1
fi

# A SECURITY.md says how to report misuse (a licence that Veritmo passes on to whoever installs a model asks for a way to report suspected violations): it
# has the "Reporting misuse" section and the issue template it points to.
if [[ -f SECURITY.md ]]; then
    if ! grep -qE '^## Reporting misuse[[:space:]]*$' SECURITY.md; then
        echo "SECURITY.md: it has no 'Reporting misuse' section"
        bad=1
    fi
    if [[ ! -f .github/ISSUE_TEMPLATE/report-misuse.yml ]]; then
        echo "SECURITY.md: the issue template .github/ISSUE_TEMPLATE/report-misuse.yml is missing"
        bad=1
    fi
fi

# The H3 outputs that are shown (docs/MODEL_LICENCES.md, "H3 outputs shown"): a document that embeds or links one of the listed files has the credit within
# five lines, and with CHECK_H3_RENDERS=1 every listed file was rendered on or after the day MiniMax granted the use of H3 (2026-12-09).
H3_FROM="2026-12-09"
if [[ -f docs/MODEL_LICENCES.md ]] && grep -q '^## H3 outputs shown' docs/MODEL_LICENCES.md; then
    while IFS=$'\t' read -r f when; do
        [[ -n "$f" ]] || continue
        if [[ "${CHECK_H3_RENDERS:-0}" == "1" && "$when" < "$H3_FROM" ]]; then
            echo "docs/MODEL_LICENCES.md: $f was rendered on $when, before MiniMax granted the use of H3 ($H3_FROM): render it again and write the date"
            bad=1
        fi
        for doc in README.md docs/*.md; do
            [[ -f "$doc" && "$doc" != docs/MODEL_LICENCES.md ]] || continue
            grep -nF "$f" "$doc" 2>/dev/null | while IFS=: read -r ln _; do
                start=$(( ln > 5 ? ln - 5 : 1 ))
                if ! sed -n "${start},$((ln + 5))p" "$doc" | grep -qiE 'used under a licen[cs]e from MiniMax|con licencia de MiniMax'; then
                    echo "$doc:$ln: it shows $f, made with MiniMax H3, without the credit \"Made with MiniMax H3, used under a licence from MiniMax\" within five lines"
                    touch "$ROOT/.check-docs-h3-bad.$$"
                fi
            done
        done
    done < <(awk '/^## H3 outputs shown/ {on=1; next} /^## / {on=0} on && /^\| `/ { n=split($0, c, "|"); f=c[2]; gsub(/[ `]/, "", f); w=c[4]; gsub(/ /, "", w); print f "\t" w }' docs/MODEL_LICENCES.md)
    if compgen -G "$ROOT/.check-docs-h3-bad.*" >/dev/null; then rm -f "$ROOT"/.check-docs-h3-bad.*; bad=1; fi
fi

# The pictures, videos, songs and 3D models a repository shows (README.md, docs/, the examples) carry no private data in their metadata: a file made by Veritmo carries its recipe
# (change embed-generation-recipe), and that never names a directory, a user or a host, but a file made elsewhere or by hand may. Strip it with `veritmo strip`.
mapfile -t media < <(find . -path ./.git -prune -o -path ./node_modules -prune -o -type f \( -iname '*.png' -o -iname '*.mp4' -o -iname '*.jpg' -o -iname '*.jpeg' -o -iname '*.webp' \
    -o -iname '*.mov' -o -iname '*.webm' -o -iname '*.mkv' -o -iname '*.mp3' -o -iname '*.wav' -o -iname '*.flac' -o -iname '*.ogg' -o -iname '*.opus' -o -iname '*.glb' \) \
    \( -path './docs/*' -o -path './README*' -o -path './examples/*' \) -print 2>/dev/null)
private_re='/home/[A-Za-z0-9_.-]+|/mnt/[A-Za-z0-9_.-]+|/Users/[A-Za-z0-9_.-]+|[Cc]:\\Users\\|192\.168\.[0-9]+\.[0-9]+|10\.[0-9]+\.[0-9]+\.[0-9]+:[0-9]+|[A-Za-z0-9-]+\.lan([^A-Za-z]|$)'
me="$(id -un 2>/dev/null || true)"
for f in "${media[@]}"; do
    hit="$(LC_ALL=C grep -a -o -m1 -E "$private_re" "$f" 2>/dev/null | head -1 || true)"
    if [[ -z "$hit" && ${#me} -gt 3 ]]; then
        hit="$(LC_ALL=C grep -a -o -m1 -F -- "/$me/" "$f" 2>/dev/null | head -1 || true)"
    fi
    if [[ -n "$hit" ]]; then
        echo "$f: its metadata names '$hit' (a directory, user or host of a machine): take it out with 'veritmo strip $f'"
        bad=1
    fi
done

if (( bad )); then exit 1; fi
echo "docs: every relative link resolves."
