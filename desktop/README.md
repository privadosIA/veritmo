# veritmo-desktop

The desktop app of Veritmo (openspec `add-desktop-app`): one window that shows the setup page on the first run and the dashboard afterwards, with the `veritmo`
program running as a child process on 127.0.0.1 with a token made for the session. Closing the window ends the child; if the app dies, the child ends by itself
(`--parent-pid`).

It is its own Go module (`veritmo/desktop`) and its own program because the window needs CGO on macOS and Linux (WebKit), and `veritmo` stays CGO-free for
servers, Proxmox and Docker: `CGO_ENABLED=0 go build ./cmd/veritmo` pulls no Wails dependency (checked with `go list -deps`).

## Wails version

**Wails v3.1.0**, pinned exactly in `go.mod` (`go get github.com/wailsapp/wails/v3@v3.1.0`).

Why v3 and why 3.1.0: the design asked for v3 if its 3.0.0 final was published; it is (3.0.0 and 3.1.0, published 2026-11-01), so v2 is not needed. 3.1.0 is the latest
final release, requires Go 1.26 or newer (the repository's `go.mod` is already on 1.26), and has what the app uses: single instance, native dialogs, window events and
hooks, packaging. The release notes of 3.0.0 mention a security advisory only partly fixed on Linux (cross-origin child frames): the app loads only its own loopback
origin and opens every other site in the system browser, so it never shows a third-party frame.

Do not bump it without building and trying the app on the three systems.

## Layout

- `main.go`: the window, single instance, and the child's life.
- `internal/launch`: no window and no CGO; decides how to start `veritmo` (`setup` with no install, `serve` with one), reads the address it prints, keeps the last
  install folder. It has the tests, including ones that run the real program.
- `internal/bridge`: what the page inside the window may ask of the app (see below). No window, no CGO; it has the tests.
- `assets/loading.html`: "Starting Veritmo…" and the error view with "Copy details".

## Try it

```
CGO_ENABLED=0 go build -o /tmp/app/veritmo ../cmd/veritmo        # from desktop/
go build -o /tmp/app/veritmo-desktop .
mkdir -p /tmp/app/web && cp -R <dashboard-full folder> /tmp/app/web/
/tmp/app/veritmo-desktop            # the program is looked for next to the app (or in VERITMO_BIN)
```

Tests: `go test ./...` here builds the real `veritmo` and starts it.

## What the page may ask of the app

The app loads the page with `?desktop=1`. A web page cannot show a native folder dialog, open the system browser or save a file by itself, so the page posts one
JSON message to the window's host (`window.webkit.messageHandlers.external` on macOS and Linux, `window.chrome.webview` on Windows) and the app answers by running
`window.veritmoDesktopReply(id, result)` in it. Wails delivers these as raw messages (`RawMessageHandler`) with the origin they came from.

```
{"v":1,"id":1,"cmd":"pickFolder","start":"/home/a"}            -> {"path":"/home/a/Veritmo"} | {"cancelled":true} | {"error":"…"}
{"v":1,"id":2,"cmd":"openExternal","url":"https://…"}           -> {"opened":true} | {"error":"…"}
{"v":1,"id":3,"cmd":"saveFile","name":"r.json","data":"<b64>"}  -> {"path":"/…/r.json"} | {"cancelled":true} | {"error":"…"}
```

`internal/bridge` answers only the origin of the program the app started (a message from any other origin, or one that is not one of the three, gets no
answer), opens only `http` and `https` addresses, and makes the name of a saved file a plain file name (the dialog chooses the folder). The setup page uses it
(`inApp()` in `setup.js`: the folder picker, every link to another site or with `target=_blank`, `window.open`, and "Download report"); outside the app the
page does what it always did. The dashboard (`dashboards-labs`) would need the same small shim for its own links: not done here.

## Installers

`desktop/build.sh <macos|linux|windows> <arch> --web <dir> --out <dir>` builds `veritmo` (no CGO), `veritmo-desktop` and the installer of the system it runs on;
the workflows run it (`.github/workflows/release-desktop.yml` on a `desktop-v*` tag, `.gitea/workflows/desktop-windows.yml` for the Windows trial on the owner's VM).
They hold the app, the program, the dashboard and `components.lock`, never the engines.

- **macOS** `Veritmo-<version>-macos-arm64.dmg`: `Veritmo.app` with everything in `Contents/MacOS` (the app looks for the program next to itself) and a link to
  Applications. Dragging the app to the Trash runs no code, so the app's menu has "Uninstall Veritmo…", which opens the setup's removal screen and, when nothing is
  left, offers to move the app itself to the Trash.
- **Windows** `Veritmo-<version>-windows-x64-setup.exe` (NSIS, `build/windows/installer.nsi`): per user, no administrator. Its entry in Settings > Apps is
  `VeritmoDesktop` (not `Veritmo`, the one the archive's setup writes). Before it removes anything the uninstaller looks for the app and for any `veritmo.exe` running from the install folder: it asks to close the app (`taskkill` without `/F`, which sends the window a close request, so the app stops its program in an orderly way and asks first if a render or an install is running; if the person keeps it running, the uninstaller waits and asks to retry) and warns, with Retry/Ignore/Abort, about a program it cannot close. Uninstall then asks whether to delete the data too, runs `veritmo-desktop.exe --remove-install`
  (which runs `veritmo setup --remove-all` on the install folder the app remembers) and then removes the app. The app is built with `-H windowsgui` (no console) and
  starts its child with `CREATE_NO_WINDOW` in a job object. WebView2's own installer is bundled for machines without the runtime.
- **Linux** (built with `-tags gtk3`: Wails v3 uses GTK 4 and WebKitGTK 6.0 by default, which Ubuntu 22.04 does not have; the app needs `libgtk-3-0` and `libwebkit2gtk-4.1-0`) `veritmo_<version>_amd64.deb` (`/opt/veritmo`, a link in `/usr/bin`, the menu entry and the icon; `prerm` runs `--remove-install` as each user that
  used the app) and `Veritmo-<version>-linux-x64.AppImage` (no uninstaller: the app's menu item is the way).

An app install never makes the `internal/launcher` icons (`veritmo setup --for-app`), and when the app finds an install made by the archive it removes the icons
and the entry of the list of apps that one left (`veritmo setup --remove-icons`), so that there is one Veritmo, not two.

Not signed: Gatekeeper's "Open Anyway" on macOS, SmartScreen on Windows. What has been built and run: the `.dmg`, on the Mac. The NSIS installer, the `.deb` and the
AppImage are written but have only been run by the workflows.
