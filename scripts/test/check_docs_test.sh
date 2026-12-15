#!/usr/bin/env bash
# Tests of scripts/check-docs.sh on small trees.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
CHECK="$TEST_REPO/scripts/check-docs.sh"

tree() { # writes files given as "path<<<content" args
    local spec p c
    for spec in "$@"; do
        p="${spec%%<<<*}"; c="${spec#*<<<}"
        _inside "$T_DIR/tree/$p"
        mkdir -p "$(dirname "$T_DIR/tree/$p")"
        printf '%b' "$c" >"$T_DIR/tree/$p"
    done
}
run() { out="$(bash "$CHECK" "$T_DIR/tree" 2>&1)"; st=$?; }

# --- a clean tree ----------------------------------------------------------------
sandbox
tree 'README.md<<<# Title\n\nSee [install](docs/INSTALL.md#the-setup), [cli](docs/CLI.md), [self](#title), ![shot](docs/img.png), [web](https://example.com/x) and [mail](mailto:a@b.c).\n' \
     'docs/INSTALL.md<<<# Install\n\n## The setup\n\n## Ñandú y café\n\nBack to [readme](../README.md#title) and [cafe](#ñandú-y-café).\n' \
     'docs/CLI.md<<<# CLI\n\n## Repeated\n\n## Repeated\n\n[second](#repeated-1)\n' \
     'docs/img.png<<<x'
run
assert_status "clean tree" 0 "$st"
assert_contains "clean message" "$out" "every relative link resolves"
cleanup_sandbox

# --- a missing file -----------------------------------------------------------------
sandbox
tree 'README.md<<<# Title\n\n[nope](docs/NOPE.md)\n' 'docs/A.md<<<# A\n'
run
assert_status "missing file" 1 "$st"
assert_contains "names the file and the link" "$out" "README.md:3: broken link 'docs/NOPE.md'"
cleanup_sandbox

# --- a missing heading -----------------------------------------------------------------
sandbox
tree 'README.md<<<# Title\n\n[x](docs/A.md#not-there)\n' 'docs/A.md<<<# A\n\n## Real\n'
run
assert_status "missing heading" 1 "$st"
assert_contains "names the heading" "$out" "no heading '#not-there'"
cleanup_sandbox

# --- a missing image and a link in the same file as the anchor ---------------------------
sandbox
tree 'README.md<<<# Title\n\n![shot](docs/gone.png) and [here](#missing-here)\n' 'docs/A.md<<<# A\n'
run
assert_status "missing image and same-file anchor" 1 "$st"
assert_contains "image" "$out" "docs/gone.png"
assert_contains "same-file anchor" "$out" "#missing-here"
cleanup_sandbox

# --- code is not checked ------------------------------------------------------------------
sandbox
tree 'README.md<<<# Title\n\n```md\n[fenced](docs/NOPE.md)\n# Not a heading [x](nope.md)\n```\n\nInline `[code](nope.md)` too.\n\n[ok](#title)\n'
run
assert_status "links in code are ignored" 0 "$st"
cleanup_sandbox

# --- the real repository --------------------------------------------------------------------
out="$(bash "$CHECK" "$TEST_REPO" 2>&1)"; st=$?
assert_status "the repository's own docs" 0 "$st"


# --- reporting misuse: a SECURITY.md needs its section and its issue template ----------------
sandbox
tree 'README.md<<<# Title\n' 'SECURITY.md<<<# Security\n\n## Reporting misuse\n\nOpen the template.\n' '.github/ISSUE_TEMPLATE/report-misuse.yml<<<name: x\n'
run
assert_status "a SECURITY.md with its section and its template" 0 "$st"
cleanup_sandbox
sandbox
tree 'README.md<<<# Title\n' 'SECURITY.md<<<# Security\n\n## Reporting a vulnerability\n' '.github/ISSUE_TEMPLATE/report-misuse.yml<<<name: x\n'
run
assert_status "a SECURITY.md without the section" 1 "$st"
assert_contains "names the missing section" "$out" "Reporting misuse"
cleanup_sandbox
sandbox
tree 'README.md<<<# Title\n' 'SECURITY.md<<<# Security\n\n## Reporting misuse\n'
run
assert_status "a SECURITY.md without the template" 1 "$st"
assert_contains "names the missing template" "$out" "report-misuse.yml"
cleanup_sandbox

# --- the H3 outputs shown: the credit within five lines, and the render dates on demand ---------
LIC='docs/MODEL_LICENCES.md<<<# Licences\n\n## H3 outputs shown\n\n| File | Where | Rendered on |\n|---|---|---|\n| `shot.mp4` | README | 2026-11-27 |\n\n## Every model of the catalog\n'
sandbox
tree 'README.md<<<# Title\n\n<video src="docs/media/shot.mp4"></video>\n' "$LIC"
run
assert_status "an H3 clip shown without the credit" 1 "$st"
assert_contains "names the file" "$out" "shot.mp4"
cleanup_sandbox
sandbox
tree 'README.md<<<# Title\n\n<video src="docs/media/shot.mp4"></video>\n\n*Made with MiniMax H3, used under a licence from MiniMax.*\n' "$LIC" 'docs/media/shot.mp4<<<x'
run
assert_status "an H3 clip shown with the credit" 0 "$st"
out="$(CHECK_H3_RENDERS=1 bash "$CHECK" "$T_DIR/tree" 2>&1)"; st=$?
assert_status "an old render date fails when asked for" 1 "$st"
assert_contains "names the date" "$out" "2026-11-27"
cleanup_sandbox

# --- the media a repository shows carry no private data in their metadata --------------------------
sandbox
tree 'README.md<<<# Title\n\n![shot](docs/a.png)\n' 'docs/a.png<<<\x89PNG....tEXtparameters\0made in /home/someone/models/x.gguf'
run
assert_status "a picture whose metadata names a directory" 1 "$st"
assert_contains "names the file and the veritmo strip fix" "$out" "veritmo strip"
cleanup_sandbox
sandbox
tree 'README.md<<<# Title\n\n![shot](docs/a.png)\n' 'docs/a.png<<<\x89PNG....tEXtparameters\0a cat, Steps: 8, Model: x.gguf'
run
assert_status "a picture with only its parameters" 0 "$st"
cleanup_sandbox

pass_summary
