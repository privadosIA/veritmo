#!/usr/bin/env bash
# Tests of scripts/serve.sh with a database that misses a migration: it does not start and says so, with the command. The program is a stub.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

sandbox
for t in od nohup; do p="$(PATH="$T_REAL_PATH" command -v "$t" 2>/dev/null)"; [[ -n "$p" ]] && ln -sf "$p" "$T_BIN/$t"; done
fake_repo_file scripts/serve.sh "$(cat "$TEST_REPO/scripts/serve.sh")"
fake_repo_file bin/veritmo-api '#!/usr/bin/env bash
case "$1 $2" in
  "data status") echo "noise" >&2; cat "$HOME/status" ;;
  *) echo "served: $*" ;;
esac'
serve() { out="$(NO_BUILD=1 MEM_MAX=0 ADDR=127.0.0.1:1 XDG_CONFIG_HOME="$HOME/.config" bash "$IL_ROOT/scripts/serve.sh" 2>&1)"; st=$?; }

printf 'engine: mysql\nmigrations pending (2): 202612261400_mm_gestures, 202612270900_next\n' >"$HOME/status"
serve
assert_status "with a migration missing it does not start" 1 "$st"
assert_contains "says which" "$out" "migrations pending (2): 202612261400_mm_gestures, 202612270900_next"
assert_contains "and the command" "$out" "cd $IL_ROOT && bin/veritmo-api data migrate"
assert_not_contains "the server was not run" "$out" "served:"
assert_not_contains "nor announced" "$out" "Listening on"

export PROJECTS_DIR=/srv/films
serve
assert_contains "with the folder of the projects when it is another" "$out" "data migrate --projects-dir /srv/films"
unset PROJECTS_DIR

printf 'engine: sqlite\nmigrations pending: none\n' >"$HOME/status"
serve
assert_status "with none missing it starts" 0 "$st"
assert_contains "the server runs" "$out" "served: serve --addr 127.0.0.1:1"

: >"$HOME/status"
serve
assert_contains "a database that cannot be asked is left to the server" "$out" "served: serve"

cleanup_sandbox
pass_summary
