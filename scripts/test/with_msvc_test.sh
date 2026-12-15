#!/usr/bin/env bash
# Tests of scripts/with-msvc.sh: it runs the command as it is where nothing has to be loaded, and on Windows writes the .cmd that calls vcvars64.bat
# and starts the command again in Git Bash (checked with a fake cmd.exe that only keeps what it was given).
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

sandbox
for t in head tr cat basename dirname rm mktemp sed; do p="$(PATH="$T_REAL_PATH" command -v "$t")"; ln -sf "$p" "$T_BIN/$t"; done
SCRIPT="$TEST_REPO/scripts/with-msvc.sh"
run() { out="$(bash "$SCRIPT" "$@" 2>&1)"; st=$?; }

# off Windows: the command is run as it is
run bash -c 'echo ran "$1"' _ "two words"
assert_status "not Windows" 0 "$st"
assert_eq "the command runs unchanged" "ran two words" "$out"
run
assert_status "no command" 2 "$st"

# Windows, but cl is on the PATH already
rm -f "$T_BIN/uname"; stub uname 'echo MINGW64_NT-10.0'
stub cl 'echo cl'
run bash -c 'echo direct'
assert_eq "cl is there: nothing is loaded" "direct" "$out"
rm "$T_BIN/cl"

# Windows without Visual Studio
run bash -c 'echo x'
assert_status "no vswhere" 1 "$st"
assert_contains "says what to install" "$out" "Visual Studio"

# Windows with a (fake) Visual Studio: the .cmd and the inner script it starts
VS="$T_DIR/vs/Build Tools"
mkdir -p "$VS/VC/Auxiliary/Build"; : >"$VS/VC/Auxiliary/Build/vcvars64.bat"
printf '#!/bin/sh\necho "%s"\n' "$VS" >"$T_DIR/vswhere"; chmod +x "$T_DIR/vswhere"
cat >"$T_BIN/cmd.exe" <<STUB
#!/usr/bin/env bash
# keeps the .cmd it is given and the inner script that .cmd starts
cp "\$2" "$T_DIR/run.cmd.seen"
inner="\$(sed -n 's/.*--norc "\\(.*\\)".*/\\1/p' "\$2" | tr -d '\\r')"
cp "\$inner" "$T_DIR/inner.seen"
STUB
chmod +x "$T_BIN/cmd.exe"
export VSWHERE="$T_DIR/vswhere"
cd "$T_DIR" && run bash scripts/build-sd.sh --flag "a b"; cd - >/dev/null
assert_status "Visual Studio found" 0 "$st"
cmdfile="$(cat "$T_DIR/run.cmd.seen")"
assert_contains "the .cmd calls vcvars64.bat" "$cmdfile" 'VC/Auxiliary/Build/vcvars64.bat" >nul'
assert_contains "the path with a space is quoted" "$cmdfile" 'Build Tools/VC/Auxiliary/Build/vcvars64.bat"'
assert_contains "it stops if vcvars fails" "$cmdfile" 'if errorlevel 1 exit /b 1'
assert_contains "then starts Git Bash on the inner script" "$cmdfile" '--noprofile --norc'
inner="$(cat "$T_DIR/inner.seen")"
assert_contains "the inner script goes back to the folder" "$inner" "cd $(cd "$T_DIR" && pwd)"
assert_contains "and runs the command, arguments quoted" "$inner" 'exec bash scripts/build-sd.sh --flag a\ b'

unset VSWHERE
run bash -c 'echo x'
cleanup_sandbox
pass_summary
