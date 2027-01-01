#!/usr/bin/env bash
# scripts/package-release.sh
#
# Builds the `veritmo` program for one system and packs it as the archive of a Veritmo release: the one a person downloads, unpacks and
# runs (`./veritmo setup`) without Go, Node or anything else installed. The workflow (.github/workflows/release-binaries.yml) runs it
# once per system and flavor; whoever packs a release by hand can run it too.
#
#   bash scripts/package-release.sh --system linux|windows|macos --arch x64|arm64 --web <dir> --out <dir> [--version V]
#        [--flavor ready|build] [--components <dir>]
#
#   --web         the folder that holds `dashboard-full/` already built (the `web/` that scripts/build-dashboard.sh leaves)
#   --out         where the archive and its checksum go
#   --version     what the program says it is (default: scripts/version.sh: the release tag, or `dev`)
#   --flavor      ready: the programs come inside (the normal archive: `veritmo setup` installs them with no download of programs)
#                 build: no programs inside but the scripts that build them on the machine (`...-build`; it needs a compiler and more, which its
#                 LEEME.txt lists with the official links)
#                 (default: ready when --components is given, build when not)
#   --components  the components release of this version, as a folder: its `components.json` and the archives it lists. Only the archives of this
#                 system and architecture (files named *-<system>-<arch>-*) go into the `ready` archive, under `components/`; when components.lock
#                 names a release, that components.json must be the one it names.
#
# It writes <out>/veritmo-<version>-<system>-<arch>[-build].tar.gz (.zip on Windows) and the same name plus `.sha256`. Inside, one folder of the same
# name with `veritmo` (`veritmo.exe`), `web/dashboard-full/`, `components.lock`, the licence and the notices, and either `components/` (ready) or
# `scripts/` and two documents (build). The program is built without CGO (the SQLite driver is pure Go), so it is one file that cross-compiles from
# any system and runs on any base.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
usage() { sed -n '2,/^set /p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//'; }

SYSTEM=""; ARCH=""; WEB=""; OUT=""; VERSION=""; FLAVOR=""; COMPONENTS=""
while [[ $# -gt 0 ]]; do
    case "$1" in
        --system) SYSTEM="${2:?--system needs a value}"; shift 2 ;;
        --arch) ARCH="${2:?--arch needs a value}"; shift 2 ;;
        --web) WEB="${2:?--web needs a folder}"; shift 2 ;;
        --out) OUT="${2:?--out needs a folder}"; shift 2 ;;
        --version) VERSION="${2:?--version needs a value}"; shift 2 ;;
        --flavor) FLAVOR="${2:?--flavor needs ready or build}"; shift 2 ;;
        --components) COMPONENTS="${2:?--components needs a folder}"; shift 2 ;;
        -h|--help) usage; exit 0 ;;
        *) echo "[package-release] unknown option: $1" >&2; usage >&2; exit 2 ;;
    esac
done
[[ -n "$SYSTEM" && -n "$ARCH" && -n "$WEB" && -n "$OUT" ]] || { usage >&2; exit 2; }

case "$SYSTEM" in
    linux) GOOS=linux; EXE=veritmo; EXT=tar.gz ;;
    macos) GOOS=darwin; EXE=veritmo; EXT=tar.gz ;;
    windows) GOOS=windows; EXE=veritmo.exe; EXT=zip ;;
    *) echo "[package-release] --system is linux, windows or macos, not '$SYSTEM'" >&2; exit 2 ;;
esac
case "$ARCH" in
    x64) GOARCH=amd64 ;;
    arm64) GOARCH=arm64 ;;
    *) echo "[package-release] --arch is x64 or arm64, not '$ARCH'" >&2; exit 2 ;;
esac
if [[ -z "$FLAVOR" ]]; then
    if [[ -n "$COMPONENTS" ]]; then FLAVOR=ready; else FLAVOR=build; fi
fi
case "$FLAVOR" in ready|build) ;; *) echo "[package-release] --flavor is ready or build, not '$FLAVOR'" >&2; exit 2 ;; esac

# link_leaves_tree LINK ROOT: succeeds when the symbolic link LINK (a path inside ROOT) points to an absolute path or somewhere outside ROOT. A link that stays inside
# the archive is fine; one that leads out names a path of the machine that packed it, and an archive that is handed to anyone must not.
link_leaves_tree() {
    local link="$1" root="$2" target rel seg
    local -a segs parts=()
    target="$(readlink "$link")"
    case "$target" in /*) return 0 ;; esac
    rel="${link#"$root"}"; rel="${rel#/}"; rel="${rel%/*}"
    [[ "$rel" == "${link#"$root"/}" ]] && rel=""
    IFS=/ read -r -a segs <<<"$rel/$target"
    for seg in "${segs[@]}"; do
        case "$seg" in
            ''|.) ;;
            ..) ((${#parts[@]})) || return 0; parts=("${parts[@]:0:${#parts[@]}-1}") ;;
            *) parts+=("$seg") ;;
        esac
    done
    return 1
}

sha256_of() { { sha256sum "$1" 2>/dev/null || shasum -a 256 "$1"; } | cut -d' ' -f1; }

[[ -d "$WEB/dashboard-full" ]] || { echo "[package-release] $WEB/dashboard-full does not exist: build it first (scripts/build-dashboard.sh)" >&2; exit 1; }
[[ -f "$WEB/dashboard-full/VERSION" ]] || echo "[package-release] warning: $WEB/dashboard-full has no VERSION file" >&2
[[ -f "$HERE/components.lock" ]] || { echo "[package-release] components.lock is missing" >&2; exit 1; }
if [[ "$FLAVOR" == ready ]]; then
    [[ -n "$COMPONENTS" ]] || { echo "[package-release] the ready archive carries the programs: give --components <folder>" >&2; exit 2; }
    [[ -f "$COMPONENTS/components.json" ]] || { echo "[package-release] $COMPONENTS/components.json does not exist" >&2; exit 1; }
    [[ -n "$(find "$COMPONENTS" -maxdepth 1 -type f \( -name "*-${SYSTEM}-${ARCH}-*.tar.gz" -o -name "*-${SYSTEM}-${ARCH}-*.zip" \) | head -1)" ]] || { echo "[package-release] $COMPONENTS holds no archive for ${SYSTEM} ${ARCH} (files named *-${SYSTEM}-${ARCH}-*.tar.gz or .zip)" >&2; exit 1; }
    # when the lock names a components release, the manifest that goes inside must be that release's
    LOCKED="$(grep -E '^components-[0-9]{4}\.[0-9]{2}\.[0-9]+ [0-9a-f]{64}$' "$HERE/components.lock" | head -1 | cut -d' ' -f2 || true)"
    if [[ -n "$LOCKED" ]]; then
        GOT="$(sha256_of "$COMPONENTS/components.json")"
        [[ "$GOT" == "$LOCKED" ]] || { echo "[package-release] $COMPONENTS/components.json is not the manifest components.lock names (sha256 $GOT, the lock has $LOCKED)" >&2; exit 1; }
    fi
fi
[[ -n "$VERSION" ]] || VERSION="$(bash "$HERE/scripts/version.sh")"

NAME="veritmo-${VERSION}-${SYSTEM}-${ARCH}"
[[ "$FLAVOR" == build ]] && NAME="${NAME}-build"
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"   # absolute: the zip is made from inside the staging folder
STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
mkdir -p "$STAGE/$NAME/web"

echo "[package-release] building $NAME (GOOS=$GOOS GOARCH=$GOARCH, $FLAVOR)"
(cd "$HERE" && CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath \
    -ldflags "-s -w -X veritmo/internal/platform/edition.Version=${VERSION}" \
    -o "$STAGE/$NAME/$EXE" ./cmd/veritmo)

cp -R "$WEB/dashboard-full" "$STAGE/$NAME/web/dashboard-full"
cp "$HERE/components.lock" "$STAGE/$NAME/components.lock"
for f in LICENSE NOTICE THIRD_PARTY.md; do
    [[ -f "$HERE/$f" ]] && cp "$HERE/$f" "$STAGE/$NAME/$f"
done
# the licence texts of everything of other people's inside the program (fonts, libraries, Go modules); one missing stops the release
GOOS="$GOOS" GOARCH="$GOARCH" CGO_ENABLED=0 bash "$HERE/scripts/collect-licences.sh" --out "$STAGE/$NAME/licences" \
    || { echo "[package-release] a licence is missing: nothing was packed" >&2; exit 1; }
# the Compose stack of the Docker install of `veritmo setup`: it is copied from here to the install folder (internal/setup/dockerfiles.go lists the same files)
for f in compose.yaml .env.example deploy/compose/mysql/users.sh; do
    if [[ -f "$HERE/$f" ]]; then
        mkdir -p "$STAGE/$NAME/$(dirname "$f")"
        cp "$HERE/$f" "$STAGE/$NAME/$f"
    fi
done

if [[ "$FLAVOR" == ready ]]; then
    # The programs that come inside: `veritmo setup` finds components/components.json next to the executable and installs each archive from there
    # (by the name it has in its address, checking its size and SHA-256), so no program is downloaded. Only the ones of this system go.
    mkdir -p "$STAGE/$NAME/components"
    cp "$COMPONENTS/components.json" "$STAGE/$NAME/components/components.json"
    # NOT_INSIDE: programs that stay out of the archive because a release asset cannot exceed 2 GiB and the archive of Linux or Windows (CUDA, Vulkan and
    # CPU of every engine) passed it with audio.cpp (its CUDA build alone is 1.1 GB). `veritmo setup` downloads them from their address, checking the
    # same size and SHA-256, when the person chooses them; the manifest inside still lists them.
    NOT_INSIDE=(audiocpp)
    for f in "$COMPONENTS"/*-"${SYSTEM}-${ARCH}"-*.tar.gz "$COMPONENTS"/*-"${SYSTEM}-${ARCH}"-*.zip; do
        [[ -f "$f" ]] || continue
        skip=""; for id in "${NOT_INSIDE[@]}"; do [[ "$(basename "$f")" == "$id"-* ]] && skip=1; done
        [[ -n "$skip" ]] || cp "$f" "$STAGE/$NAME/components/"
    done
else
    # What "build the programs yourself" needs: `veritmo setup` lists commands like `bash scripts/build-sd.sh`, which are run from this folder. The
    # scripts are small, clone each project at the revision they pin and depend on nothing else of the repository (their tests stay out); the two documents are what they point to.
    cp -R "$HERE/scripts" "$STAGE/$NAME/scripts"
    rm -rf "$STAGE/$NAME/scripts/test"
    mkdir -p "$STAGE/$NAME/docs"
    for f in INSTALL.md COMPONENTS.md; do
        [[ -f "$HERE/docs/$f" ]] && cp "$HERE/docs/$f" "$STAGE/$NAME/docs/$f"
    done
fi

if [[ "$SYSTEM" == windows ]]; then RUN='.\veritmo.exe setup'; else RUN='./veritmo setup'; fi
{
    echo "Veritmo ${VERSION} (${SYSTEM} ${ARCH})"
    echo
    echo "Open a terminal in this folder and run:"
    echo "  ${RUN}"
    echo
    echo "It opens a page in your browser that tells you what your machine can do and installs nothing until you confirm."
    if [[ "$FLAVOR" == ready ]]; then
        echo "The programs (Stable Diffusion, music, Whisper...) come in the folder components/: setup installs the ones you choose from there."
        echo "The audio.cpp music engines (ACE Music, YuE2, Stable Audio 3) are the exception: they are large, so setup downloads them when you choose them."
        echo "Nothing else has to be installed first."
    else
        echo
        echo "THIS IS THE ARCHIVE FOR BUILDING THE PROGRAMS YOURSELF. It has the scripts (folder scripts/) and no programs. If you would rather not build,"
        echo "take the archive of the same version without \"-build\" in its name: it comes with the programs and needs nothing installed."
        echo
        echo "To build you need (official downloads):"
        case "$SYSTEM" in
            windows)
                echo "  - Git for Windows (its Git Bash runs the scripts):  https://git-scm.com/download/win"
                echo "  - CMake 3.18 or newer:                               https://cmake.org/download/"
                echo "  - Visual Studio Build Tools, workload \"Desktop development with C++\" (MSVC):"
                echo "                                                       https://visualstudio.microsoft.com/downloads/  (section \"Tools for Visual Studio\")"
                echo "  - NVIDIA card (CUDA): the CUDA toolkit 12.8 or newer, with its Visual Studio integration:"
                echo "                                                       https://developer.nvidia.com/cuda-downloads"
                echo "  - AMD, Intel or NVIDIA through Vulkan: the Vulkan SDK: https://vulkan.lunarg.com/sdk/home"
                ;;
            macos)
                echo "  - The Xcode command-line tools (compiler and git):   run  xcode-select --install   (https://developer.apple.com/xcode/resources/)"
                echo "  - CMake 3.18 or newer:                               https://cmake.org/download/   (or with Homebrew: brew install cmake)"
                echo "  - Homebrew, for OpenMP (brew install libomp):        https://brew.sh"
                echo "  - Nothing else: the Apple GPU is used through Metal."
                ;;
            linux)
                echo "  - git, cmake 3.18 or newer and a C++17 compiler, from your distribution (Debian/Ubuntu: sudo apt install git cmake build-essential;"
                echo "    Fedora: sudo dnf install git cmake gcc-c++ make).  CMake: https://cmake.org/download/"
                echo "  - NVIDIA card (CUDA): the CUDA toolkit 12.8 or newer:  https://developer.nvidia.com/cuda-downloads"
                echo "  - AMD, Intel or NVIDIA through Vulkan: the Vulkan SDK: https://vulkan.lunarg.com/sdk/home"
                ;;
        esac
        echo "  - Disk and time: the first build downloads the sources of each engine and compiles them (tens of minutes each, more with CUDA)."
        echo
        echo "Then run the commands that the page of setup lists for what you chose, from this folder (on Windows, in Git Bash), or read"
        echo "docs/COMPONENTS.md, section \"Build it yourself\"."
    fi
    echo
    echo "https://github.com/privadosIA/veritmo"
} >"$STAGE/$NAME/LEEME.txt"

# what goes into the archive holds no link that leads out of it (a folder of the packer's disk: the person who unpacks would get a link to nowhere, or to their own files)
BAD_LINKS=()
while IFS= read -r -d '' l; do
    if link_leaves_tree "$l" "$STAGE/$NAME"; then BAD_LINKS+=("${l#"$STAGE/$NAME"/} -> $(readlink "$l")"); fi
done < <(find "$STAGE/$NAME" -type l -print0)
if ((${#BAD_LINKS[@]})); then
    echo "[package-release] these symbolic links lead out of the archive (an absolute path or a folder above it): nothing was packed" >&2
    printf '  %s\n' "${BAD_LINKS[@]}" >&2
    exit 1
fi

ARCHIVE="$OUT/$NAME.$EXT"
rm -f "$ARCHIVE" "$ARCHIVE.sha256"
if [[ "$EXT" == zip ]]; then
    command -v zip >/dev/null || { echo "[package-release] zip is needed to pack the Windows archive" >&2; exit 1; }
    (cd "$STAGE" && zip -qr "$ARCHIVE" "$NAME")
else
    # made on a Mac, bsdtar would write the macOS attributes (com.apple.provenance, quarantine, ._ files) as pax headers, and GNU tar prints a warning for each one when
    # it unpacks (the Proxmox script saw 18 of them): they are left out. GNU tar stores no extended attributes by default, so it needs nothing.
    # The owner of every entry is always root: uid 0, gid 0 and no name, whoever packs it (otherwise the archive says "jesus/staff", and whoever unpacks it as root
    # gets files that belong to a number of somebody else's machine). It is checked below, and an archive that does not say so is not kept.
    if tar --version 2>/dev/null | grep -q bsdtar; then
        tar_flags=(--no-mac-metadata --no-xattrs --uid 0 --gid 0 --uname "" --gname "" --numeric-owner)
    else
        tar_flags=(--owner=0 --group=0 --numeric-owner)
    fi
    COPYFILE_DISABLE=1 tar "${tar_flags[@]}" -C "$STAGE" -czf "$ARCHIVE" "$NAME"
    # what a listing shows for an entry with no names is its numbers: GNU tar writes them as 0/0 (second column) and bsdtar as two columns, 0 and 0
    NOT_ROOT="$(tar -tvzf "$ARCHIVE" | awk '{ o = ($2 ~ /^[0-9]+\/[0-9]+$/) ? $2 : $3 "/" $4; if (o != "0/0") { bad++; if (bad <= 3) print o "  " $NF } } END { if (NR == 0) print "(empty listing)" }')"
    if [[ -n "$NOT_ROOT" ]]; then
        echo "[package-release] the archive does not say root (uid 0, gid 0, no name) as the owner of every entry, for example:" >&2
        printf '  %s\n' "$NOT_ROOT" >&2
        rm -f "$ARCHIVE"
        exit 1
    fi
fi

HASH="$(sha256_of "$ARCHIVE")"
printf '%s  %s\n' "$HASH" "$(basename "$ARCHIVE")" >"$ARCHIVE.sha256"
echo "[package-release] $ARCHIVE ($(du -h "$ARCHIVE" | cut -f1)) sha256 $HASH"
