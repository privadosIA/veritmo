#!/usr/bin/env bash
# Tiny test harness for the shell scripts. Source it from a test file.
#
#   sandbox            creates a scratch directory with a PATH that holds only the
#                      essential coreutils plus the stubs a test adds. It first removes the
#                      one this run made before, and every one this run made is removed when
#                      the run ends, however it ends (ok, failed, Ctrl-C, kill). Only folders
#                      this very run created are ever removed (see _t_remove).
#   stub NAME 'BODY'   puts an executable NAME into the sandbox PATH
#   assert_eq / assert_contains / assert_not_contains / assert_status / pass_summary

set -uo pipefail

TEST_REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
T_REAL_PATH="$PATH"   # restored at the start of every sandbox: the stub PATH of the previous one is gone by then
T_FAILS=0
T_COUNT=0
T_DIR=""
T_CREATED=()   # the sandboxes THIS run made: the only folders it may remove

# Real commands the scripts need (everything else is stubbed per test).
T_ESSENTIAL=(bash sh grep sed awk sort head tail tr cat df uname id date mkdir tee cut dirname basename ls rm cp mv touch env wc seq tty sleep timeout stat readlink chmod ln mktemp find xargs sync cmp diff expr false true test)

# _t_remove DIR: removes a sandbox of this run. Anything else is left alone: a folder that is not in T_CREATED (another run's, a test's own), a link, a name that
# is not mo-test.*. Go writes its module cache read-only, so the folder is made writable first (chmod -R does not follow links). The real PATH is used: a test
# may have stubbed rm or chmod, and the sandbox PATH is gone with the folder.
_t_remove() {
    local d="$1" c keep=() found=""
    [[ -n "$d" && "$d" == */mo-test.* ]] || return 0
    for c in ${T_CREATED[@]+"${T_CREATED[@]}"}; do
        if [[ "$c" == "$d" ]]; then found=1; else keep+=("$c"); fi
    done
    [[ -n "$found" ]] || return 0
    T_CREATED=(${keep[@]+"${keep[@]}"})
    [[ -d "$d" && ! -L "$d" ]] || return 0
    local saved="$PATH"
    PATH="$T_REAL_PATH"
    case "$PWD/" in "$d"/*) cd "$TEST_REPO" || cd / ;; esac   # not from inside the folder that goes
    chmod -R u+w "$d" 2>/dev/null
    rm -rf "$d"
    PATH="$saved"
}

# _t_remove_all removes every sandbox of this run that is still there.
_t_remove_all() {
    local d list=(${T_CREATED[@]+"${T_CREATED[@]}"})
    for d in ${list[@]+"${list[@]}"}; do _t_remove "$d"; done
    T_CREATED=()
    return 0
}

# When the run ends, or is cut, its sandboxes go. A test that sets its own EXIT trap after sourcing this replaces ours: it calls _t_remove_all in it.
_t_sig() { _t_remove_all; trap - EXIT; exit "$1"; }
trap '_t_remove_all' EXIT
trap '_t_sig 130' INT
trap '_t_sig 143' TERM
trap '_t_sig 129' HUP

sandbox() {
    cleanup_sandbox   # the one of the test before: calling sandbox again did not remove it and they piled up
    PATH="$T_REAL_PATH"
    T_DIR="$(mktemp -d "${TMPDIR:-/tmp}/mo-test.XXXXXX")" || { echo "sandbox: mktemp failed" >&2; exit 3; }
    T_CREATED+=("$T_DIR")
    # Everything the tests write must stay under this directory: refuse anything else.
    [[ -n "$T_DIR" && "$T_DIR" == /tmp/* || "$T_DIR" == "${TMPDIR:-/tmp}"/* ]] || { echo "sandbox: unsafe directory '$T_DIR'" >&2; exit 3; }
    T_BIN="$T_DIR/bin"
    mkdir -p "$T_BIN" "$T_DIR/home"
    local c p
    for c in "${T_ESSENTIAL[@]}"; do
        p="$(command -v "$c" 2>/dev/null || true)"
        [[ -n "$p" && "$p" == /* ]] && ln -sf "$p" "$T_BIN/$c"
    done
    export PATH="$T_BIN"
    export HOME="$T_DIR/home"
    export IL_LOG_DIR="$T_DIR/log"
    unset IL_LOG
    export IL_ROOT="$T_DIR/repo"
    mkdir -p "$IL_ROOT/scripts" "$IL_ROOT/bin" "$IL_ROOT/voices" "$IL_ROOT/models"
}

_inside() { [[ -n "${T_DIR:-}" && "$1" == "$T_DIR"/* ]] || { echo "test harness: refusing to touch '$1' outside the sandbox" >&2; exit 3; }; }

stub() { # name body
    _inside "$T_BIN/$1"
    rm -f "$T_BIN/$1"   # one of T_ESSENTIAL is a link to the system's own program: writing through it would replace that one
    printf '#!/usr/bin/env bash\n%s\n' "$2" >"$T_BIN/$1"
    chmod +x "$T_BIN/$1"
}

# fake_repo_file PATH [BODY]: a file (executable when it starts with #!) in the fake repo.
fake_repo_file() {
    _inside "$IL_ROOT/$1"
    mkdir -p "$(dirname "$IL_ROOT/$1")"
    printf '%s\n' "${2:-x}" >"$IL_ROOT/$1"
    [[ "${2:-}" == '#!'* ]] && chmod +x "$IL_ROOT/$1"
    return 0
}

_fail() { T_FAILS=$((T_FAILS + 1)); echo "  FAIL: $1" >&2; }

assert_eq() { # name expected actual
    T_COUNT=$((T_COUNT + 1))
    [[ "$2" == "$3" ]] || _fail "$1: expected [$2], got [$3]"
}
assert_contains() { # name haystack needle
    T_COUNT=$((T_COUNT + 1))
    [[ "$2" == *"$3"* ]] || _fail "$1: [$3] not found in: ${2:0:400}"
}
assert_not_contains() {
    T_COUNT=$((T_COUNT + 1))
    [[ "$2" != *"$3"* ]] || _fail "$1: [$3] unexpectedly found in: ${2:0:400}"
}
assert_status() { # name expected actual
    assert_eq "$1 (status)" "$2" "$3"
}

pass_summary() {
    if (( T_FAILS == 0 )); then echo "ok: $T_COUNT assertions"; return 0; fi
    echo "FAILED: $T_FAILS of $T_COUNT assertions" >&2
    return 1
}

cleanup_sandbox() {
    _t_remove "${T_DIR:-}"
    PATH="$T_REAL_PATH"
}
