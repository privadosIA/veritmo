#!/usr/bin/env bash
# Tests of scripts/check-capability-table.sh: the table of docs/INSTALL.md must be the one the program prints.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

sandbox
ROOT="$T_DIR/root"; mkdir -p "$ROOT/docs"
for t in cat dirname diff; do ln -sf "$(PATH="$T_REAL_PATH" command -v "$t")" "$T_BIN/$t"; done
# a program that prints a fixed table, as `veritmo machine --table-markdown` does
cat >"$T_BIN/fake-veritmo" <<'P'
#!/usr/bin/env bash
if [[ "$2" == --tiers-markdown ]]; then
    printf '%s\n' '| Tier | Name |' '|---|---|' '| 2 | Decent (Apañao) |'
else
    printf '%s\n' '| What | Peak VRAM | 8 GB |' '|---|---|---|' '| Pictures: SD 1.5 | 4 GB | yes |' '| Video: Wan 5B | 6 GB | yes |'
fi
P
chmod +x "$T_BIN/fake-veritmo"
doc() { # the figure of the Wan row
    cat >"$ROOT/docs/INSTALL.md" <<DOC
# Install

Some text.

<!-- capability-table:begin -->
| What | Peak VRAM | 8 GB |
|---|---|---|
| Pictures: SD 1.5 | 4 GB | yes |
| Video: Wan 5B | $1 | yes |
<!-- capability-table:end -->

More text.
DOC
}
export VERITMO="$T_BIN/fake-veritmo"

doc "6 GB"
out="$(bash "$TEST_REPO/scripts/check-capability-table.sh" "$ROOT" 2>&1)"; st=$?
assert_status "a document equal to the generated table passes" 0 "$st"
assert_contains "says it is up to date" "$out" "up to date"

doc "7 GB"
out="$(bash "$TEST_REPO/scripts/check-capability-table.sh" "$ROOT" 2>&1)"; st=$?
assert_status "one figure changed without regenerating fails" 1 "$st"
assert_contains "shows the generated row" "$out" "generated: | Video: Wan 5B | 6 GB"
assert_contains "shows the document row" "$out" "document:  | Video: Wan 5B | 7 GB"

printf '# Install\n\nno table here\n' >"$ROOT/docs/INSTALL.md"
out="$(bash "$TEST_REPO/scripts/check-capability-table.sh" "$ROOT" 2>&1)"; st=$?
assert_status "a document without the markers cannot be checked" 2 "$st"

rm "$ROOT/docs/INSTALL.md"
out="$(bash "$TEST_REPO/scripts/check-capability-table.sh" "$ROOT" 2>&1)"; st=$?
assert_status "a missing document cannot be checked" 2 "$st"
# --- the tiers of the README ---------------------------------------------------------------------------------------------------------
doc "6 GB"
readme() { # the name of tier 2
    cat >"$ROOT/README.md" <<DOC
# Veritmo

<!-- machine-tiers:begin -->
| Tier | Name |
|---|---|
| 2 | $1 |
<!-- machine-tiers:end -->
DOC
}
readme "Decent (Apañao)"
out="$(bash "$TEST_REPO/scripts/check-capability-table.sh" "$ROOT" 2>&1)"; st=$?
assert_status "both documents up to date" 0 "$st"
assert_contains "the README is checked" "$out" "machine tiers: README.md is up to date"
readme "Solid (Majo)"
out="$(bash "$TEST_REPO/scripts/check-capability-table.sh" "$ROOT" 2>&1)"; st=$?
assert_status "an anchor changed without regenerating the README fails" 1 "$st"
assert_contains "shows the generated row" "$out" "generated: | 2 | Decent (Apañao) |"
assert_contains "and the document's" "$out" "document:  | 2 | Solid (Majo) |"
doc "7 GB"; readme "Decent (Apañao)"
out="$(bash "$TEST_REPO/scripts/check-capability-table.sh" "$ROOT" 2>&1)"; st=$?
assert_status "the INSTALL.md table out of date still fails when the README is fine" 1 "$st"
printf '# Veritmo\n\n<!-- machine-tiers:begin -->\n<!-- machine-tiers:end -->\n' >"$ROOT/README.md"; doc "6 GB"
out="$(bash "$TEST_REPO/scripts/check-capability-table.sh" "$ROOT" 2>&1)"; st=$?
assert_status "empty tiers markers cannot be checked" 2 "$st"

cleanup_sandbox
pass_summary
