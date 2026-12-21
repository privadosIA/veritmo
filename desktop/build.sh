#!/usr/bin/env bash
# desktop/build.sh
#
# Builds the desktop app of Veritmo for the system it runs on and packs its installer (openspec add-desktop-app, D6): the `veritmo` program (no CGO), the
# `veritmo-desktop` app (CGO on macOS and Linux, for the system's WebKit), the dashboard and components.lock, and no engines: the setup downloads those, checking
# every SHA-256. Each system builds its own installer, because the window needs the toolchain of that system:
#
#   bash desktop/build.sh macos   arm64 --web <dir> --out <dir> [--version V]     ->  Veritmo-<V>-macos-arm64.dmg
#   bash desktop/build.sh linux   x64   --web <dir> --out <dir> [--version V]     ->  Veritmo-<V>-linux-x64.AppImage and veritmo_<V>_amd64.deb
#   bash desktop/build.sh windows x64   --web <dir> --out <dir> [--version V]     ->  Veritmo-<V>-windows-x64-setup.exe
#
#   --web      the folder that holds `dashboard-full/` already built (the `web/` that scripts/build-dashboard.sh leaves)
#   --out      where the installer and its .sha256 go
#   --version  what the program says it is (default: scripts/version.sh)
#
# Environment: VERITMO_TAGS, the Go build tags of the `veritmo` program (default: none).
#
# Needs on macOS: Xcode's command line tools (hdiutil comes with the system). On Linux: libgtk-3-dev and libwebkit2gtk-4.1-dev to build, dpkg-deb for the .deb and
# `appimagetool` on the PATH (or in APPIMAGETOOL) for the AppImage. On Windows: Go, makensis (NSIS 3) and, to bundle WebView2's installer,
# MicrosoftEdgeWebview2Setup.exe in WEBVIEW2_SETUP (downloaded by the workflow from https://go.microsoft.com/fwlink/p/?LinkId=2124703).
# The installers are not signed (the archives are not either); SignPath signs the Windows one later.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
usage() { sed -n '2,/^set /p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//'; }

[[ $# -ge 2 ]] || { usage >&2; exit 2; }
SYSTEM="$1"; ARCH="$2"; shift 2
WEB=""; OUT=""; VERSION=""
while [[ $# -gt 0 ]]; do
    case "$1" in
        --web) WEB="${2:?--web needs a folder}"; shift 2 ;;
        --out) OUT="${2:?--out needs a folder}"; shift 2 ;;
        --version) VERSION="${2:?--version needs a value}"; shift 2 ;;
        -h|--help) usage; exit 0 ;;
        *) echo "[desktop] unknown option: $1" >&2; exit 2 ;;
    esac
done
[[ -n "$WEB" && -n "$OUT" ]] || { usage >&2; exit 2; }
[[ -d "$WEB/dashboard-full" ]] || { echo "[desktop] $WEB/dashboard-full does not exist: build it first (scripts/build-dashboard.sh)" >&2; exit 1; }
[[ -f "$HERE/components.lock" ]] || { echo "[desktop] components.lock is missing" >&2; exit 1; }
[[ -n "$VERSION" ]] || VERSION="$(bash "$HERE/scripts/version.sh")"

case "$SYSTEM/$ARCH" in
    macos/arm64) GOOS=darwin; GOARCH=arm64 ;;
    linux/x64)   GOOS=linux;  GOARCH=amd64 ;;
    windows/x64) GOOS=windows; GOARCH=amd64 ;;
    *) echo "[desktop] build for macos/arm64, linux/x64 or windows/x64, not $SYSTEM/$ARCH" >&2; exit 2 ;;
esac
# the window needs the toolchain of its own system: this builds natively, never across systems
if [[ "$SYSTEM" == macos && "$(uname -s)" != Darwin ]] || [[ "$SYSTEM" == linux && "$(uname -s)" != Linux ]] || [[ "$SYSTEM" == windows && "$(uname -s)" != MINGW* && "$(uname -s)" != MSYS* && "$(uname -s)" != CYGWIN* ]]; then
    echo "[desktop] the $SYSTEM installer is built on $SYSTEM (the window needs its toolchain); this is $(uname -s)" >&2
    exit 1
fi

EXE=""
if [[ "$SYSTEM" == windows ]]; then EXE=".exe"; fi
STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
mkdir -p "$OUT"; OUT="$(cd "$OUT" && pwd)"
APP="$STAGE/app"; mkdir -p "$APP/web"

echo "[desktop] building veritmo and veritmo-desktop $VERSION for $SYSTEM/$ARCH"
(cd "$HERE" && CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath -tags "${VERITMO_TAGS:-}" \
    -ldflags "-s -w -X veritmo/internal/platform/edition.Version=$VERSION" -o "$APP/veritmo$EXE" ./cmd/veritmo)
case "$SYSTEM" in
    macos)   (cd "$HERE/desktop" && CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=11.0 CGO_CFLAGS="-mmacosx-version-min=11.0" CGO_LDFLAGS="-mmacosx-version-min=11.0" \
                go build -trimpath -ldflags "-s -w" -o "$APP/veritmo-desktop" .) ;;
    # Wails v3 builds for GTK 4 and WebKitGTK 6.0 by default; the tag gtk3 chooses GTK 3 and WebKitGTK 4.1, which is what Ubuntu 22.04 and older distributions have
    linux)   (cd "$HERE/desktop" && CGO_ENABLED=1 go build -trimpath -tags gtk3 -ldflags "-s -w" -o "$APP/veritmo-desktop" .) ;;
    windows) (cd "$HERE/desktop" && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o "$APP/veritmo-desktop.exe" .) ;; # no console window
esac
cp -R "$WEB/dashboard-full" "$APP/web/dashboard-full"
cp "$HERE/components.lock" "$APP/components.lock"
for f in LICENSE NOTICE; do
    if [[ -f "$HERE/$f" ]]; then cp "$HERE/$f" "$APP/$f"; fi
done
ICONS="$HERE/internal/launcher/assets"

sha() { { sha256sum "$1" 2>/dev/null || shasum -a 256 "$1"; } | cut -d' ' -f1; }
finish() { # the installer, and its checksum next to it
    echo "$(sha "$1")  $(basename "$1")" > "$1.sha256"
    echo "[desktop] ✓  $1"
}

package_macos() {
    local app="$STAGE/Veritmo.app" dmg="$STAGE/dmg"
    mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$dmg"
    # the app finds the program, the dashboard and components.lock next to its own executable
    cp -R "$APP/." "$app/Contents/MacOS/"
    sed "s/__VERSION__/${VERSION#v}/g" "$HERE/desktop/build/macos/Info.plist" > "$app/Contents/Info.plist"
    cp "$ICONS/veritmo.icns" "$app/Contents/Resources/veritmo.icns"
    cp -R "$app" "$dmg/Veritmo.app"
    ln -s /Applications "$dmg/Applications"
    local out="$OUT/Veritmo-$VERSION-macos-arm64.dmg"
    rm -f "$out"
    hdiutil create -volname "Veritmo" -srcfolder "$dmg" -ov -format UDZO "$out" >/dev/null
    finish "$out"
}

package_linux() {
    # the .deb: /opt/veritmo holds everything the app needs next to its executable; the menu entry, the icon and a link on the PATH
    local root="$STAGE/deb" v="${VERSION#v}"
    v="$(printf '%s' "$v" | tr '-' '~')"   # a pre-release name sorts before the release in Debian (0.2.0~run5 < 0.2.0); not ${v//-/~}: bash would expand the ~ to the home folder
    mkdir -p "$root/DEBIAN" "$root/opt/veritmo" "$root/usr/bin" "$root/usr/share/applications" "$root/usr/share/icons/hicolor/512x512/apps"
    cp -R "$APP/." "$root/opt/veritmo/"
    ln -s /opt/veritmo/veritmo-desktop "$root/usr/bin/veritmo-desktop"
    cp "$HERE/desktop/build/linux/veritmo.desktop" "$root/usr/share/applications/veritmo.desktop"
    cp "$ICONS/veritmo.png" "$root/usr/share/icons/hicolor/512x512/apps/veritmo.png"
    sed "s/__VERSION__/$v/" "$HERE/desktop/build/linux/control.in" > "$root/DEBIAN/control"
    install -m 0755 "$HERE/desktop/build/linux/prerm" "$root/DEBIAN/prerm"
    local deb="$OUT/veritmo_${v}_amd64.deb"
    dpkg-deb --root-owner-group --build "$root" "$deb" >/dev/null
    finish "$deb"

    # the AppImage: the same files under usr/bin of an AppDir; it has no uninstaller, the app's own menu item is the way
    local dir="$STAGE/Veritmo.AppDir"
    mkdir -p "$dir/usr/bin"
    cp -R "$APP/." "$dir/usr/bin/"
    install -m 0755 "$HERE/desktop/build/linux/AppRun" "$dir/AppRun"
    cp "$HERE/desktop/build/linux/veritmo.desktop" "$dir/veritmo.desktop"
    cp "$ICONS/veritmo.png" "$dir/veritmo.png"
    local tool="${APPIMAGETOOL:-appimagetool}" out="$OUT/Veritmo-$VERSION-linux-x64.AppImage"
    command -v "$tool" >/dev/null || { echo "[desktop] appimagetool is needed for the AppImage (APPIMAGETOOL names it)" >&2; exit 1; }
    ARCH=x86_64 "$tool" --appimage-extract-and-run "$dir" "$out" >/dev/null 2>&1 || ARCH=x86_64 "$tool" "$dir" "$out"
    chmod +x "$out"
    finish "$out"
}

package_windows() {
    local setup="${WEBVIEW2_SETUP:-}"
    [[ -f "$setup" ]] || { echo "[desktop] WEBVIEW2_SETUP must name MicrosoftEdgeWebview2Setup.exe (the installer bundles it for machines without WebView2)" >&2; exit 1; }
    cp "$ICONS/veritmo.ico" "$APP/veritmo.ico"
    cp "$setup" "$APP/MicrosoftEdgeWebview2Setup.exe"
    local out="$OUT/Veritmo-$VERSION-windows-x64-setup.exe"
    # makensis wants Windows paths in /D values
    local src outf nsi
    src="$(cd "$APP" && pwd -W 2>/dev/null || pwd)"; outf="$(cd "$OUT" && pwd -W 2>/dev/null || pwd)/$(basename "$out")"
    nsi="$(cd "$HERE/desktop/build/windows" && pwd -W 2>/dev/null || pwd)/installer.nsi"
    MSYS2_ARG_CONV_EXCL='*' makensis /V2 "/DVERSION=${VERSION#v}" "/DSRC=$src" "/DOUTFILE=$outf" "$nsi"
    finish "$out"
}

"package_$SYSTEM"
