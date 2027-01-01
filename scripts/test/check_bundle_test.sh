#!/usr/bin/env bash
# Tests of scripts/check-bundle.sh: a release carries dashboard-full and only it, built from the pinned commit.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

PIN="0123456789abcdef0123456789abcdef01234567"
mk() { # dir [version] -> a bundle with dashboard-full
    mkdir -p "$1/web/dashboard-full"; echo "<html></html>" >"$1/web/dashboard-full/index.html"; echo "${2:-$PIN}" >"$1/web/dashboard-full/VERSION"; echo MIT >"$1/web/dashboard-full/3rdpartylicenses.txt"
}
check() { DASHBOARD_COMMIT_FILE="$T_DIR/pin" bash "$TEST_REPO/scripts/check-bundle.sh" "$@" 2>&1; }

sandbox; echo "$PIN" >"$T_DIR/pin"
for t in tar gzip; do ln -sf "$(PATH="$T_REAL_PATH" command -v "$t")" "$T_BIN/$t"; done

mk "$T_DIR/ok"
out="$(check "$T_DIR/ok")"; st=$?
assert_status "one dashboard, the pinned commit" 0 "$st"
assert_contains "says what it holds" "$out" "holds dashboard-full"

mk "$T_DIR/two"; mkdir -p "$T_DIR/two/web/another-app"; echo x >"$T_DIR/two/web/another-app/index.html"
out="$(check "$T_DIR/two")"; st=$?
assert_status "two dashboards" 1 "$st"
assert_contains "names the dashboards" "$out" "exactly one dashboard"

mkdir -p "$T_DIR/other/web/another-app"; echo x >"$T_DIR/other/web/another-app/index.html"
out="$(check "$T_DIR/other")"; st=$?
assert_status "a dashboard that is not dashboard-full" 1 "$st"

mk "$T_DIR/stale" "ffffffffffffffffffffffffffffffffffffffff"
out="$(check "$T_DIR/stale")"; st=$?
assert_status "a version that is not the pinned commit" 1 "$st"
assert_contains "says which" "$out" "web/DASHBOARD_COMMIT says"

mk "$T_DIR/noversion"; rm "$T_DIR/noversion/web/dashboard-full/VERSION"
out="$(check "$T_DIR/noversion")"; st=$?
assert_status "no VERSION" 1 "$st"

mk "$T_DIR/noindex"; rm "$T_DIR/noindex/web/dashboard-full/index.html"
out="$(check "$T_DIR/noindex")"; st=$?
assert_status "no index.html" 1 "$st"

mkdir -p "$T_DIR/empty"
out="$(check "$T_DIR/empty")"; st=$?
assert_status "no web/ at all" 1 "$st"

# an archive, with everything under one top folder
mkdir -p "$T_DIR/pack/veritmo-0.1.0"; mk "$T_DIR/pack/veritmo-0.1.0"
tar -czf "$T_DIR/release.tar.gz" -C "$T_DIR/pack" veritmo-0.1.0
out="$(check "$T_DIR/release.tar.gz")"; st=$?
assert_status "a .tar.gz with a top folder" 0 "$st"
mkdir -p "$T_DIR/pack2/veritmo-0.1.0"; mk "$T_DIR/pack2/veritmo-0.1.0"; mkdir -p "$T_DIR/pack2/veritmo-0.1.0/web/example"; echo x >"$T_DIR/pack2/veritmo-0.1.0/web/example/index.html"
tar -czf "$T_DIR/release2.tar.gz" -C "$T_DIR/pack2" veritmo-0.1.0
out="$(check "$T_DIR/release2.tar.gz")"; st=$?
assert_status "a .tar.gz with two dashboards" 1 "$st"

out="$(check "$T_DIR/nonexistent")"; st=$?
assert_status "a path that does not exist" 2 "$st"

cleanup_sandbox
# --- the compression service is not named in the dashboard ------------------------------------------------
# its two names are spelled in pieces: this file is public, and the public text does not say them
SVC_A="ctx""press"; SVC_B="llm""lingua"
sandbox; echo "$PIN" >"$T_DIR/pin"
for mark in "$SVC_A" "$SVC_B" "$(echo "$SVC_A" | tr a-z A-Z)" "Llm${SVC_B#llm}" "/api/$SVC_A/health"; do
    mk "$T_DIR/named"; printf 'var a="%s";\n' "$mark" >"$T_DIR/named/web/dashboard-full/main-ABC123.js"
    out="$(check "$T_DIR/named")"; st=$?
    assert_status "a bundle that says $mark" 1 "$st"
    assert_contains "$mark: says why" "$out" "compression service"
    rm -rf "$T_DIR/named"
done

# the marks of CHECK_BUNDLE_MARKS: what a section that is never published leaves in the build (the real list is private; here, made-up ones)
printf '# a comment\n\napp-secret-shell\nlab-hidden-[a-z]+\n' >"$T_DIR/marks"
for mark in app-secret-shell lab-hidden-page; do
    mk "$T_DIR/sec"; printf 'selector:"%s"\n' "$mark" >"$T_DIR/sec/web/dashboard-full/chunk-ABC123.js"
    out="$(CHECK_BUNDLE_MARKS="$T_DIR/marks" check "$T_DIR/sec")"; st=$?
    assert_status "a bundle with $mark" 1 "$st"
    assert_contains "$mark: says why" "$out" "never published"
    assert_contains "$mark: says which" "$out" "$mark"
    out="$(check "$T_DIR/sec")"; st=$?
    assert_status "$mark: without the list it is not looked for" 0 "$st"
    rm -rf "$T_DIR/sec"
done
mk "$T_DIR/clean"
out="$(CHECK_BUNDLE_MARKS="$T_DIR/marks" check "$T_DIR/clean")"; st=$?
assert_status "a bundle with none of the marks (the comment and the empty line are not marks)" 0 "$st"
out="$(CHECK_BUNDLE_MARKS="$T_DIR/nothing" check "$T_DIR/clean")"; st=$?
assert_status "a list that is missing" 2 "$st"
printf '# only a comment\n\n' >"$T_DIR/nomarks"
out="$(CHECK_BUNDLE_MARKS="$T_DIR/nomarks" check "$T_DIR/clean")"; st=$?
assert_status "a list with no mark" 2 "$st"

# --- the licences travel with the site and with the archive ------------------------------------------------------------------
sandbox; echo "$PIN" >"$T_DIR/pin"
mk "$T_DIR/nolic"; rm "$T_DIR/nolic/web/dashboard-full/3rdpartylicenses.txt"
out="$(check "$T_DIR/nolic")"; st=$?
assert_status "a site with no licence file" 1 "$st"
assert_contains "says which" "$out" "3rdpartylicenses.txt"
mk "$T_DIR/arch"; echo x >"$T_DIR/arch/components.lock"
out="$(check "$T_DIR/arch")"; st=$?
assert_status "a release archive with no licences" 1 "$st"
assert_contains "says so" "$out" "no licences/ folder"
mkdir -p "$T_DIR/arch/licences/go" "$T_DIR/arch/licences/fonts"; echo BSD >"$T_DIR/arch/licences/go/go.txt"
out="$(check "$T_DIR/arch")"; st=$?
assert_status "without those of the fonts" 1 "$st"
echo OFL >"$T_DIR/arch/licences/fonts/inter.txt"
out="$(check "$T_DIR/arch")"; st=$?
assert_status "with both it is fine" 0 "$st"

cleanup_sandbox

pass_summary
