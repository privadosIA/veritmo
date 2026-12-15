#!/usr/bin/env bash
# scripts/check-capability-table.sh
#
# Checks that the two tables the program generates from internal/capability/table.json are the ones in the documents:
#   - docs/INSTALL.md, "What runs with how much video memory", between <!-- capability-table:begin --> and <!-- capability-table:end -->
#     (`veritmo machine --table-markdown`);
#   - README.md, "What can your machine do?", the tiers, between <!-- machine-tiers:begin --> and <!-- machine-tiers:end -->
#     (`veritmo machine --tiers-markdown`).
# They are not written by hand: change the JSON, then regenerate them with
#
#   go run ./cmd/veritmo machine --table-markdown
#   go run ./cmd/veritmo machine --tiers-markdown
#
# and paste each output between its markers.
#
#   bash scripts/check-capability-table.sh [ROOT]     # ROOT: the project folder (default: this repository)
#
# VERITMO=<program> uses that program instead of `go run ./cmd/veritmo` (the tests use it). Exit 0 when both documents are up to date, 1 when
# one differs (the first differing rows are shown), 2 when it cannot be checked. A README without the tiers markers is not checked (a tree
# of a test, or a public export of an older version).
set -uo pipefail

ROOT="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"

generate() { # flag
    if [[ -n "${VERITMO:-}" ]]; then
        "$VERITMO" machine "$1" || { echo "check-capability-table: '$VERITMO machine $1' failed" >&2; return 1; }
    else
        command -v go >/dev/null 2>&1 || { echo "check-capability-table: go is needed to generate the tables (or set VERITMO)" >&2; return 1; }
        (cd "$ROOT" && go run ./cmd/veritmo machine "$1") || { echo "check-capability-table: could not generate the table ($1)" >&2; return 1; }
    fi
}

# check FILE MARKER FLAG LABEL: the block between the markers of FILE is what `veritmo machine FLAG` prints
check() {
    local file="$1" marker="$2" flag="$3" label="$4" got want
    got="$(awk -v m="$marker" '$0 ~ "<!-- " m ":end -->" {f=0} f {print} $0 ~ "<!-- " m ":begin -->" {f=1}' "$file")"
    [[ -n "$got" ]] || { echo "check-capability-table: no table between the $marker markers in $file" >&2; return 2; }
    want="$(generate "$flag")" || return 2
    [[ -n "$want" ]] || { echo "check-capability-table: the program printed no table ($flag)" >&2; return 2; }
    if [[ "$got" == "$want" ]]; then
        echo "$label: $(basename "$file") is up to date."
        return 0
    fi
    echo "$label: $file differs from internal/capability/table.json; first differences:" >&2
    diff <(printf '%s\n' "$want") <(printf '%s\n' "$got") | grep -E '^[<>]' | head -4 | cut -c1-200 | sed 's/^</  generated:/; s/^>/  document: /' >&2 || true
    echo "regenerate it: go run ./cmd/veritmo machine $flag, and paste it between the markers" >&2
    return 1
}

DOC="$ROOT/docs/INSTALL.md"
[[ -f "$DOC" ]] || { echo "check-capability-table: $DOC is not there" >&2; exit 2; }
status=0
check "$DOC" capability-table --table-markdown "capability table" || status=$?
README="$ROOT/README.md"
if [[ -f "$README" ]] && grep -q '<!-- machine-tiers:begin -->' "$README"; then
    rc=0; check "$README" machine-tiers --tiers-markdown "machine tiers" || rc=$?
    # the worst status wins: 2 (cannot be checked) over 1 (differs) over 0
    (( rc > status )) && status=$rc
fi
exit "$status"
