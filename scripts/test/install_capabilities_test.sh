#!/usr/bin/env bash
# Tests of the "What this machine can do" part of the installer report (openspec add-machine-capabilities, 5.1): it shows
# what bin/veritmo machine says at the top, goes on without it, and never changes the exit status of --check.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
source "$(dirname "${BASH_SOURCE[0]}")/machine.sh"

INSTALL="$TEST_REPO/scripts/install.sh"
check() { out="$(bash "$INSTALL" --check </dev/null 2>/dev/null)"; st=$?; }   # stderr apart: the report is what is read

# --- an 8 GB card: informed, not refused -------------------------------------------------------
sandbox; complete_machine
stub nvidia-smi 'echo "0, NVIDIA GeForce RTX 4070 Laptop GPU, 8.9, 8188"'
fake_repo_file bin/veritmo '#!/usr/bin/env bash
if [[ "$1" == machine ]]; then
  echo "Your machine is Decent tier"
  echo "It runs: motion graphics, AI pictures and AI video."
  echo "It does not fit: 3D models."
  echo
  echo "Machine: linux/amd64, AMD Ryzen 7, 16 cores"
  echo "GPU 0: NVIDIA GeForce RTX 4070 Laptop GPU, 8.0 GB, backend cuda"
  echo "  yes              Video: Wan 2.2 5B (Q4): fits"
  echo "  tight            3D models: Stable Fast 3D: fits with little to spare"
  echo "  no               Pictures: SDXL: needs 10 GB"
  exit 0
fi
echo "Usage of veritmo"'
check; with_machine_status=$st
assert_contains "the section is there" "$out" "== What this machine can do"
assert_contains "what fits" "$out" "yes              Video: Wan 2.2 5B (Q4)"
assert_contains "what is tight" "$out" "tight            3D models: Stable Fast 3D"
assert_contains "what does not" "$out" "no               Pictures: SDXL"
assert_eq "the report starts with the tier" "Your machine is Decent tier" "$(printf '%s\n' "$out" | sed -n '1p')"
assert_eq "then what works" "It runs: motion graphics, AI pictures and AI video." "$(printf '%s\n' "$out" | sed -n '2p')"
assert_eq "then what does not" "It does not fit: 3D models." "$(printf '%s\n' "$out" | sed -n '3p')"
first="$(printf '%s\n' "$out" | grep -n -m1 -E '^== ' | cut -d: -f2-)"
assert_eq "the first section is the machine's, before the components" "== What this machine can do" "$first"
assert_not_contains "the tier lines are not shown twice" "$(printf '%s\n' "$out" | sed -n '5,$p')" "Your machine is Decent tier"
mv "$IL_ROOT/bin/veritmo" "$IL_ROOT/bin/veritmo.off"
check
# the program is a required component: without it --check says so with its status
assert_eq "with the program there --check passes" 0 "$with_machine_status"
assert_eq "without the program, which is required, --check fails" 1 "$st"
cleanup_sandbox

# --- a tier that rests on the experimental: four lines before the first section ----------------------------------------------------
sandbox; complete_machine
fake_repo_file bin/veritmo '#!/usr/bin/env bash
if [[ "$1" == machine ]]; then
  echo "Your machine is Beast tier (experimental: Vulkan untested on your card)"
  echo "If you try it, send us a machine report."
  echo "It runs: motion graphics and AI pictures."
  echo "It does not fit: 3D models."
  echo
  echo "Machine: linux/amd64, AMD Ryzen 7, 16 cores"
  echo "  experimental     Pictures: Stable Diffusion 1.5: fits; Vulkan is experimental"
  exit 0
fi
echo "Usage of veritmo"'
check
assert_eq "line 1: the headline with its mark" "Your machine is Beast tier (experimental: Vulkan untested on your card)" "$(printf '%s\n' "$out" | sed -n '1p')"
assert_eq "line 2: the invitation" "If you try it, send us a machine report." "$(printf '%s\n' "$out" | sed -n '2p')"
assert_eq "line 3: what works" "It runs: motion graphics and AI pictures." "$(printf '%s\n' "$out" | sed -n '3p')"
assert_eq "line 4: what does not" "It does not fit: 3D models." "$(printf '%s\n' "$out" | sed -n '4p')"
assert_eq "then a blank line and the machine's section" "== What this machine can do" "$(printf '%s\n' "$out" | sed -n '6p')"
assert_contains "the verdicts follow, indented" "$out" "  experimental     Pictures: Stable Diffusion 1.5"
assert_not_contains "the block is not repeated under the heading" "$(printf '%s\n' "$out" | sed -n '7,$p')" "If you try it"
cleanup_sandbox

# --- no GPU: the CPU line, in both languages, as the program prints it --------------------------
sandbox; complete_machine
fake_repo_file bin/veritmo '#!/usr/bin/env bash
if [[ "$1" == machine ]]; then
  echo "Your machine is Potato 🥔 tier"
  echo "It runs: motion graphics, song lyrics and music videos."
  echo "It does not fit: AI pictures, AI video and 3D models."
  echo
  echo "Graphic cards: none"
  echo "  cpu-impractical  Video: Wan 2.2 5B (Q4): takes hours per result on the CPU"
  echo
  echo "Almost everything can run on the CPU if you have plenty of time; diffusion video takes hours per clip."
  echo "Casi todo puede funcionar en la CPU si tienes mucho tiempo; el vídeo por difusión tarda horas por clip."
  exit 0
fi
echo "Usage of veritmo"'
check
assert_eq "a machine without a GPU starts with the tier too" "Your machine is Potato 🥔 tier" "$(printf '%s\n' "$out" | sed -n '1p')"
assert_contains "the CPU verdicts" "$out" "cpu-impractical  Video: Wan 2.2 5B (Q4)"
assert_contains "the line in English" "$out" "plenty of time"
assert_contains "the line in Spanish" "$out" "mucho tiempo"
cleanup_sandbox

# --- the program is not built yet: it says so and goes on ---------------------------------------
sandbox; complete_machine
rm -f "$IL_ROOT/bin/veritmo"
check
assert_contains "it says the program is missing" "$out" "bin/veritmo is not built yet"
assert_contains "the report goes on" "$out" "== Components"
cleanup_sandbox

# --- a build that predates the tier: its output is shown whole under the heading --------------------
sandbox; complete_machine
fake_repo_file bin/veritmo '#!/usr/bin/env bash
if [[ "$1" == machine ]]; then echo "Machine: linux/amd64, a CPU, 4 cores"; echo "RAM: 8.0 GB"; echo "Device: cpu"; exit 0; fi
echo "Usage of veritmo"'
check
assert_eq "no tier lines: the report opens with the section" "== What this machine can do" "$(printf '%s\n' "$out" | sed -n '1p')"
assert_contains "and shows the old output" "$out" "  Machine: linux/amd64, a CPU, 4 cores"
cleanup_sandbox

# --- an old build that does not know the subcommand: it says so and goes on ---------------------
sandbox; complete_machine
fake_repo_file bin/veritmo '#!/usr/bin/env bash
[[ "$1" == machine ]] && { echo "unknown command" >&2; exit 2; }
echo "Usage of veritmo"'
check; old_status=$st
assert_contains "it says the build is old" "$out" "did not answer"
assert_contains "the report goes on" "$out" "== Components"
rm -f "$IL_ROOT/bin/veritmo"
check
# the old build changes nothing: the status is that of the components, and without the program, a required one, it fails
assert_eq "with a build that does not know the subcommand --check passes" 0 "$old_status"
assert_eq "without the program --check fails" 1 "$st"
cleanup_sandbox
pass_summary
