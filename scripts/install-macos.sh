#!/bin/sh
# scripts/install-macos.sh — Veritmo on a Mac with Apple Silicon, in one line:
#
#   curl -fsSL https://raw.githubusercontent.com/privadosIA/veritmo/main/scripts/install-macos.sh | sh
#
# It downloads the archive of the last release, checks its SHA-256, unpacks it into one folder (~/veritmo-program) and opens `veritmo setup` from it.
# Running it again updates: the version that was there is kept beside, as <folder>.previous. The program, its icons and its service run from that
# folder, so it stays; what you make and the models live in the folder `veritmo setup` installs into (~/Veritmo by default), which this never touches.
#
# Arguments go to `veritmo setup`:   ... | sh -s -- --unattended --features essential
# Variables: VERITMO_DIR (the folder of the program), VERITMO_VERSION (a release, such as v0.7.0), VERITMO_NO_SETUP=1 (do not open setup).
#
# POSIX sh: macOS runs it with the old bash it carries. Everything is inside main, called on the last line, so a download cut in half runs nothing.
set -eu

REPO="https://github.com/privadosIA/veritmo"

say() { printf '%s\n' "$*"; }
die() { printf 'veritmo: %s\n' "$*" >&2; exit 1; }

# a_program says whether a folder is a Veritmo program unpacked by this script or by hand: what may be replaced.
a_program() { [ -f "$1/veritmo" ] && [ -f "$1/components.lock" ]; }

# A Veritmo that is running keeps the old program until it is started again.
restart_note() {
    [ -z "$running" ] || say "Veritmo is running, still with the previous version: close it and start it again to use $version."
}

main() {
    [ "$(uname -s)" = Darwin ] || die "this installer is for macOS. Other systems: $REPO/releases"
    # asked to the machine and not to uname: a terminal running under Rosetta says x86_64 on Apple Silicon
    [ "$(sysctl -n hw.optional.arm64 2>/dev/null || echo 0)" = 1 ] || die "a Mac with Apple Silicon (M1 or later) is needed: Intel Macs are not supported"
    for tool in curl tar shasum; do command -v "$tool" >/dev/null 2>&1 || die "$tool is needed and is not there"; done
    # the ready-made engines are built for macOS 14; the libtorch library of the music and 3D services asks for 15
    macos="$(sw_vers -productVersion 2>/dev/null || echo 0)"
    [ "${macos%%.*}" -ge 14 ] || die "macOS 14 (Sonoma) or later is needed: this Mac has $macos"
    [ "${macos%%.*}" -ge 15 ] || say "Note: with macOS $macos, pictures, video and ACE-Step work; HeartMuLa, DiffRhythm2, the sound classifier and 3D need macOS 15."

    dir="${VERITMO_DIR:-$HOME/veritmo-program}"
    case "$dir" in /*) ;; *) die "VERITMO_DIR must be a full path, not '$dir'" ;; esac
    dir="${dir%/}"
    if [ -e "$dir" ] && ! a_program "$dir"; then
        die "$dir is there and is not a Veritmo program folder: it is not touched. Choose another with VERITMO_DIR"
    fi
    if [ -e "$dir.previous" ] && ! a_program "$dir.previous"; then
        die "$dir.previous is there and is not a Veritmo program folder: it is not touched. Move it away and run this again"
    fi

    version="${VERITMO_VERSION:-}"
    if [ -z "$version" ]; then
        url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$REPO/releases/latest")" || die "cannot reach $REPO: check the connection"
        version="${url##*/}"
    fi
    case "$version" in v[0-9]*) ;; *) die "'$version' is not a release (see $REPO/releases)" ;; esac

    name="veritmo-$version-macos-arm64"
    parent="$(dirname "$dir")"
    mkdir -p "$parent"
    free_kb="$(df -Pk "$parent" | awk 'NR==2 {print $4}')"
    [ "${free_kb:-0}" -ge 1048576 ] || die "less than 1 GB is free where $dir goes"

    # beside the final folder, so putting it in place is a rename on the same disk
    tmp="$(mktemp -d "$parent/.veritmo-install.XXXXXX")" || die "cannot write in $parent"
    trap 'rm -rf "$tmp"' EXIT
    trap 'exit 130' INT TERM

    say "Veritmo $version: downloading (about 300 MB)..."
    curl -fL --progress-bar -o "$tmp/$name.tar.gz" "$REPO/releases/download/$version/$name.tar.gz" || die "the download of $name.tar.gz failed"
    curl -fsSL -o "$tmp/$name.tar.gz.sha256" "$REPO/releases/download/$version/$name.tar.gz.sha256" || die "the download of its SHA-256 failed"
    (cd "$tmp" && shasum -a 256 -c "$name.tar.gz.sha256" >/dev/null) || die "the SHA-256 does not match: the download is broken or is not the published file"

    say "Unpacking..."
    tar -xzf "$tmp/$name.tar.gz" --no-same-owner -C "$tmp" || die "the archive cannot be unpacked"
    a_program "$tmp/$name" && [ -x "$tmp/$name/veritmo" ] || die "the archive does not hold the program where it should"

    running=""
    if [ -e "$dir" ]; then
        # asked before the folder is replaced; only an update can leave an old one running
        if pgrep -x veritmo >/dev/null 2>&1; then running=1; fi
        rm -rf "$dir.previous"
        mv "$dir" "$dir.previous"
    fi
    mv "$tmp/$name" "$dir"
    rm -rf "$tmp"
    trap - EXIT INT TERM

    say "The program is in $dir. To open its setup again:  \"$dir/veritmo\" setup"
    if [ "${VERITMO_NO_SETUP:-}" = 1 ]; then
        restart_note
        return 0
    fi
    say "Opening setup in your browser: nothing is installed until you confirm there."
    restart_note
    # piped from curl, standard input is this script: setup gets none of it
    exec "$dir/veritmo" setup "$@" </dev/null
}

main "$@"
