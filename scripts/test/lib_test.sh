#!/usr/bin/env bash
# Tests of scripts/test/lib.sh itself: the sandboxes of the tests do not pile up in /tmp. Each case runs a small bash that uses lib.sh, in a TMPDIR of its own.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

W="$(mktemp -d "${TMPDIR:-/tmp}/lib-test.XXXXXX")"
trap 'chmod -R u+w "$W" 2>/dev/null; rm -rf "$W"; _t_remove_all' EXIT
LIB="$TEST_REPO/scripts/test/lib.sh"

# run BODY: runs it in a bash that has sourced lib.sh with TMPDIR=$W/tmp; the folders mo-test.* left are listed in $left
run() {
    rm -rf "$W/tmp"; mkdir -p "$W/tmp"
    out="$(TMPDIR="$W/tmp" bash -c "source '$LIB'; $1" 2>&1)"; st=$?
    left="$(ls "$W/tmp" 2>/dev/null | grep -c '^mo-test\.' || true)"
}

# a second sandbox() removes the first one of the same run
run 'sandbox; a="$T_DIR"; touch "$a/x"; sandbox; b="$T_DIR"; [[ ! -e "$a" && -d "$b" ]] && echo "first gone, second there"; cleanup_sandbox; [[ ! -e "$b" ]] && echo "second gone"'
assert_contains "the previous sandbox is removed by the next" "$out" "first gone, second there"
assert_contains "and cleanup_sandbox removes the last" "$out" "second gone"
assert_eq "nothing left" 0 "$left"

# many of them in a row leave one, and it goes when the run ends
run 'for i in 1 2 3 4 5; do sandbox; done; ls "$TMPDIR" | grep -c "^mo-test\\."'
assert_contains "one at a time" "$out" "1"
assert_eq "none left when the run ends" 0 "$left"

# it ends with a failure, with exit 3 from a helper, and with a set -e abort
run 'sandbox; exit 1'
assert_eq "a run that fails leaves nothing" 0 "$left"
assert_status "and keeps its status" 1 "$st"
run 'set -e; sandbox; false; echo not-reached'
assert_eq "a run aborted by set -e leaves nothing" 0 "$left"

# it is cut: TERM, INT and HUP reach a run that is waiting for a child. (A job started with & ignores INT from the start, as a shell does; a Ctrl-C does not, so
# perl gives the signal back its default before it runs the bash.)
for sig in TERM INT HUP; do
    rm -rf "$W/tmp" "$W/ready"; mkdir -p "$W/tmp"
    TMPDIR="$W/tmp" perl -e '$SIG{INT}="DEFAULT"; exec "bash", "-c", $ARGV[0]' "source '$LIB'; sandbox; : >'$W/ready'; sleep 5 & wait" >/dev/null 2>&1 &
    pid=$!
    for _ in $(seq 1 100); do [[ -e "$W/ready" ]] && break; sleep 0.05; done
    kill -$sig "$pid" 2>/dev/null; wait "$pid" 2>/dev/null; st=$?
    assert_eq "cut with $sig leaves nothing" 0 "$(ls "$W/tmp" | grep -c '^mo-test\.' || true)"
    assert_eq "and ends with the status of the signal" "$((128 + $(kill -l "$sig")))" "$st"
done

# a Go module cache is written read-only and a plain rm -rf cannot take it
run 'sandbox; mkdir -p "$HOME/go/pkg/mod/example.org/dep@v1/sub"; echo x >"$HOME/go/pkg/mod/example.org/dep@v1/sub/f.go"; chmod -R a-w "$HOME/go"; sandbox; echo second'
assert_contains "it goes on after a read-only cache" "$out" "second"
assert_eq "a read-only Go cache is removed" 0 "$left"
run 'sandbox; mkdir -p "$HOME/go/pkg/mod/x@v1"; echo x >"$HOME/go/pkg/mod/x@v1/f.go"; chmod -R a-w "$HOME/go"; exit 0'
assert_eq "also when the run ends" 0 "$left"

# cleaning up from inside the folder, and with rm stubbed by the test
run 'sandbox; cd "$T_DIR"; stub rm "echo rm was stubbed >&2; exit 9"; cleanup_sandbox; pwd'
assert_eq "nothing left (from inside, rm stubbed)" 0 "$left"
assert_not_contains "the stub is not used to clean up" "$out" "rm was stubbed"

# it only removes what this run made: a mo-test.* folder of another run or of the test itself stays, also when T_DIR is pointed at it
rm -rf "$W/tmp"; mkdir -p "$W/tmp/mo-test.other" "$W/tmp/keep"; : >"$W/tmp/mo-test.other/mine"; ln -s "$W/tmp/keep" "$W/tmp/mo-test.link"
TMPDIR="$W/tmp" bash -c "source '$LIB'; sandbox; T_DIR='$W/tmp/mo-test.other'; cleanup_sandbox; T_DIR='$W/tmp/mo-test.link'; cleanup_sandbox; sandbox; sandbox" >/dev/null 2>&1
[[ -e "$W/tmp/mo-test.other/mine" ]]; assert_status "a folder of another run stays" 0 $?
[[ -L "$W/tmp/mo-test.link" && -d "$W/tmp/keep" ]]; assert_status "a link stays" 0 $?
assert_eq "and only those two are left" 2 "$(ls "$W/tmp" | grep -c '^mo-test\.')"

pass_summary
