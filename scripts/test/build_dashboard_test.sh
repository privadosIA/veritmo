#!/usr/bin/env bash
# Tests of the guard of scripts/build-dashboard.sh: every panel of dashboard-full is public, so a checkout is refused only when it holds another dashboard
# (anything in apps/ besides dashboard-full, or the template and the generator of dashboards) or names the compression service in a text file. Nothing is built here: node, npm and npx are stubs.
# The two names of the service are spelled in pieces: this file is public, and the public text does not say them.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

REAL_GIT="$(command -v git)"

SVC_A="ctx""press"; SVC_B="llm""lingua"

# run_build FILE...: a checkout with one commit that holds those files (FILE::TEXT writes TEXT in it, any other holds "x"), pinned in web/DASHBOARD_COMMIT; runs build-dashboard.sh on it as the release
# does. Sets $out and $st, and leaves the sandbox for the caller to clean up.
run_build() {
    sandbox
    local src="$T_DIR/checkout" f
    mkdir -p "$src" && "$REAL_GIT" -C "$src" init -q
    for f in "$@"; do
        local text=x; [[ "$f" == *::* ]] && { text="${f#*::}"; f="${f%%::*}"; }
        mkdir -p "$src/$(dirname "$f")"; echo "$text" >"$src/$f"
    done
    "$REAL_GIT" -C "$src" add -A
    "$REAL_GIT" -C "$src" -c user.email=t@t -c user.name=t commit -q --allow-empty -m c
    mkdir -p "$IL_ROOT/scripts" "$IL_ROOT/web"
    cp "$TEST_REPO/scripts/build-dashboard.sh" "$IL_ROOT/scripts/"
    "$REAL_GIT" -C "$src" rev-parse HEAD >"$IL_ROOT/web/DASHBOARD_COMMIT"
    stub git "exec \"$REAL_GIT\" \"\$@\""; stub node 'exit 0'; stub npm 'exit 0'; stub npx 'exit 1'
    out="$(SKIP_INSTALL=1 bash "$IL_ROOT/scripts/build-dashboard.sh" --src "$src" --out "$T_DIR/out" 2>&1)"; st=$?
}

# --- a checkout that holds another dashboard is refused, whichever it is ---------------
for other in model-studio dataset-studio example motion-edit music-studio vector-studio video-anim video-studio; do
    run_build "apps/$other/src/main.ts" apps/dashboard-full/src/main.ts
    assert_status "apps/$other: refused" 1 "$st"
    assert_contains "apps/$other: says which one" "$out" "apps/$other"
    assert_eq "apps/$other: nothing was built" "" "$(ls "$T_DIR/out" 2>/dev/null)"
    cleanup_sandbox
done

# the way to make more dashboards is refused too, with or without another dashboard next to it
for gen in templates/dashboard/package.json templates/dashboard/src/main.ts scripts/new-dashboard.mjs scripts/new-dashboard.test.mjs; do
    run_build "$gen" apps/dashboard-full/src/main.ts
    assert_status "$gen: refused" 1 "$st"
    assert_contains "$gen: says which one" "$out" "$(echo "$gen" | cut -d/ -f1-2 | sed 's|^templates/dashboard.*|templates/dashboard|')"
    assert_eq "$gen: nothing was built" "" "$(ls "$T_DIR/out" 2>/dev/null)"
    cleanup_sandbox
done
# scripts/generate-client.mjs is the API client's: it stays
run_build scripts/generate-client.mjs scripts/generate-client.test.mjs apps/dashboard-full/src/main.ts
assert_not_contains "the generator of the API client is not refused" "$out" "other dashboards"
cleanup_sandbox

run_build apps/video-studio/src/main.ts apps/dashboard-full/src/main.ts
assert_contains "it says what to do" "$out" "public branch of dashboards-labs"
cleanup_sandbox

# --- a checkout that names the compression service is refused, in any case and wherever the file is ---------------
for named in "$SVC_A" "$SVC_B" "$(echo "$SVC_A" | tr a-z A-Z)" "Llm${SVC_B#llm}"; do
    run_build "apps/dashboard-full/src/app/settings/card.ts::const x = '$named';" apps/dashboard-full/src/main.ts
    assert_status "a file that says $named: refused" 1 "$st"
    assert_contains "$named: says why" "$out" "compression service"
    assert_contains "$named: says where" "$out" "apps/dashboard-full/src/app/settings/card.ts"
    assert_eq "$named: nothing was built" "" "$(ls "$T_DIR/out" 2>/dev/null)"
    cleanup_sandbox
done

run_build "docs/notes.md::the $SVC_A card" apps/dashboard-full/src/main.ts
assert_status "a document that says it: refused" 1 "$st"
cleanup_sandbox

# what is outside node_modules, .git and dist is not read: dependencies and builds are not the checkout's own text
run_build "node_modules/pkg/index.js::$SVC_A" "dist/old/main.js::$SVC_B" apps/dashboard-full/src/main.ts
assert_not_contains "node_modules and dist are not read" "$out" "compression service"
cleanup_sandbox

# --- a checkout with every panel of dashboard-full passes the guard (the build then stops at the stubbed npx, which is not what is tested) --------
run_build libs/music-studio-kit/index.ts libs/video-studio-kit/index.ts libs/dataset-studio-kit/index.ts libs/music-motion/index.ts libs/motion-edit-kit/index.ts \
    libs/vector-studio-kit/index.ts apps/dashboard-full/src/app/animation/index.ts apps/dashboard-full/src/app/dataset/index.ts \
    apps/dashboard-full/src/app/song-studio/index.ts apps/dashboard-full/src/main.ts
assert_not_contains "the panels are not refused" "$out" "other dashboards"
assert_not_contains "the panels are not taken for the service" "$out" "compression service"
cleanup_sandbox

run_build libs/forms-kit/index.ts libs/model-library-kit/index.ts apps/dashboard-full/src/main.ts
assert_not_contains "a public checkout passes the guard" "$out" "other dashboards"
assert_not_contains "a public checkout does not name the service" "$out" "compression service"
cleanup_sandbox

pass_summary
