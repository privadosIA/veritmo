#!/usr/bin/env bash
# Tests of scripts/build-sd.sh and scripts/build-acestep.sh when a build cache was restored before they run (the components workflow restores
# third_party/<repo>/build, which makes the folder of the repository exist with no repository in it): git cannot clone over it, so the clone is made next to it and
# the cache is kept. A fake git, cmake and nvcc: nothing is built.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

setup() { # script
    sandbox
    mkdir -p "$IL_ROOT/scripts/lib"
    cp "$TEST_REPO/scripts/$1" "$IL_ROOT/scripts/$1"
    cp "$TEST_REPO/scripts/lib/portable-cpu.sh" "$IL_ROOT/scripts/lib/"
    CALLS="$T_DIR/calls"; : >"$CALLS"; export CALLS
    # git refuses to clone into a folder that is not empty, as the real one does
    stub git 'echo "git $*" >>"$CALLS"
if [[ " $* " == *" clone "* ]]; then
  dest="${@: -1}"
  if [[ -d "$dest" && -n "$(ls -A "$dest" 2>/dev/null)" ]]; then echo "fatal: destination path $dest already exists and is not an empty directory." >&2; exit 128; fi
  mkdir -p "$dest/.git"; echo upstream >"$dest/README"
fi
exit 0'
    stub cmake 'if [[ "$1" == --build ]]; then
  d="$2"; mkdir -p "$d/bin" "$d/bin/Release"
  for f in bin/sd-cli ace-lm ace-synth ace-server; do printf "#!/bin/sh\n" >"$d/$f"; chmod +x "$d/$f"; done
  touch "$d/libggml.so.1"
fi'
    stub nvcc 'echo "Cuda compilation tools, release 12.8, V12.8.61"'
    rm -f "$T_BIN/uname" "$T_BIN/nproc"
    stub uname 'if [[ "${1:-}" == -m ]]; then echo x86_64; else echo Linux; fi'
    stub nproc 'echo 2'
    for t in paste tr; do ln -sf "$(PATH="$T_REAL_PATH" command -v "$t")" "$T_BIN/$t"; done
}

for pair in "build-sd.sh:stable-diffusion.cpp:build-sd" "build-acestep.sh:acestep.cpp:build-acestep"; do
    script="${pair%%:*}"; rest="${pair#*:}"; repo="${rest%%:*}"; tag="${rest#*:}"
    dir_rel="third_party/$repo"

    # a restored cache: the folder is there, with build/ and nothing else
    setup "$script"
    mkdir -p "$IL_ROOT/$dir_rel/build"; echo "cached" >"$IL_ROOT/$dir_rel/build/CMakeCache.txt"
    out="$(BACKEND=cpu bash "$IL_ROOT/scripts/$script" 2>&1)"; st=$?
    assert_status "$tag over a restored cache" 0 "$st"
    assert_contains "$tag says what it found" "$out" "holds no repository (a restored build cache)"
    assert_eq "$tag: the repository is there" "yes" "$([[ -d $IL_ROOT/$dir_rel/.git ]] && echo yes)"
    assert_eq "$tag: the upstream files are there" "upstream" "$(cat "$IL_ROOT/$dir_rel/README" 2>/dev/null)"
    assert_eq "$tag: the cache was kept" "cached" "$(cat "$IL_ROOT/$dir_rel/build/CMakeCache.txt" 2>/dev/null)"
    assert_eq "$tag: nothing is left of the clone next to it" "" "$(ls -d "$IL_ROOT/$dir_rel".clone 2>/dev/null)"

    # no cache at all: as it always was, one clone, straight in
    setup "$script"
    out="$(BACKEND=cpu bash "$IL_ROOT/scripts/$script" 2>&1)"; st=$?
    assert_status "$tag with nothing there" 0 "$st"
    assert_not_contains "$tag with no cache says nothing about one" "$out" "restored build cache"
    assert_eq "$tag with no cache: one clone" "1" "$(grep -cE '^git (-c [^ ]+ )*clone ' "$CALLS")"

    # a repository already there: fetched, never cloned again
    setup "$script"
    mkdir -p "$IL_ROOT/$dir_rel/.git"
    BACKEND=cpu bash "$IL_ROOT/scripts/$script" >/dev/null 2>&1; st=$?
    assert_status "$tag with the repository there" 0 "$st"
    assert_eq "$tag with the repository there: no clone" "0" "$(grep -cE '^git (-c [^ ]+ )*clone ' "$CALLS")"
done

cleanup_sandbox
pass_summary
