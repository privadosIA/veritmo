# Design: add-desktop-app

## D0. Wails, pinned

Wails v3 if its 3.0.0 final is published when this is implemented (system tray, multi-window, packaging), pinned to the exact version in
`desktop/go.mod`; otherwise Wails v2 (the long-standing stable line). Its release notes for 3.0.0 mention a security advisory only partly
fixed on Linux (cross-origin child frames): the app loads only its own loopback origin and opens every other site in the system browser,
so it never shows a third-party frame. The choice and the version are written in `desktop/README.md`.

## D1. Layout

`desktop/` is its own Go module (`veritmo/desktop`), so its CGO and Wails dependencies never reach `veritmo`'s module: `main.go` (window,
menu, child process), `assets/loading.html` (logo, "Starting Veritmo…", the error view with the log path and "Copy details"), `build/`
(icons, Windows manifest and NSIS script, macOS `Info.plist`). The packaged app holds `veritmo-desktop`, the `veritmo` program next to it,
`web/dashboard-full/` and `components.lock`.

## D2. Starting

On launch the app reads the install record of the default folder (the one the setup proposes, or the last one the app used, kept in the app's
config):
- no install → child `veritmo setup --no-browser --port 0 --print-address-json --parent-pid <pid> --lang <system>`;
- an install → child `veritmo serve --addr 127.0.0.1:0 --token <random> --print-address-json --parent-pid <pid>` from the install folder.
The child prints `{"url": "http://127.0.0.1:53121/?t=…"}` once listening; the app navigates its window there. A child that exits before printing
shows the error view with its last log lines. `--parent-pid` makes `veritmo` exit when the app process disappears (crash, kill). On Windows the
child is started with `CREATE_NO_WINDOW` and in a job object with kill-on-close (`platform/proc`), so no console appears and nothing outlives the app.

**First run ends in the app, not in a server of its own (decision 2026-12-09).** In the app, `veritmo setup` runs with `--for-app`: it never starts
a server by itself (no detached `veritmo serve` on 4666, which would outlive the app and share the database with the app's own `serve`) and never
creates the `internal/launcher` icons. Its "Open Veritmo" button prints one more JSON line, `{"event":"installed","dir":"<install folder>"}`, and
the program exits cleanly; the app then starts `veritmo serve` from that folder as in the second case above and loads the dashboard in the same
window. Cancelling or Exit print `{"event":"exit"}` and the app closes (first run) or goes back to the dashboard (manage mode). The same flag is used
for "Manage installation": after a change the app restarts its `serve` so the server picks up what was added or removed.
Why not `veritmo serve` from the start (its `/setup/`): on a first run there is no install folder yet, the person picks it in the page, and a server
running from one folder would have to move to another; two short-lived processes, each owned by the app, are simpler than one that changes its root.

## D3. Window and closing

Window title "Veritmo", remembered size and position. On close: ask the child `GET /api/busy` (or `/setup/api/state`); if busy, a native dialog
"A render (an install) is running: stop it and close? / Keep it running" — keeping it leaves the window open. Otherwise the graceful stop
(`POST /api/shutdown` with the session token, new and loopback-only; `/setup/api/exit` from `fix-setup-lifecycle`), wait up to 10 s, then kill
the process tree. "Manage installation" (menu and the dashboard's link) stops `serve`, starts `setup` in manage mode in the same window, and back.
Single instance: a second launch brings the running window to the front.

## D4. The page inside the app

The app sets a flag in the page (`window.veritmoDesktop = true` and the Wails runtime). The setup page and the dashboard check it: the folder picker
calls the app's native dialog; links to another origin go to the system browser; "Download report" uses the save dialog. Nothing else changes
in the page, and outside the app it behaves as today.

## D5. Installers and uninstall

- Windows NSIS, per user; the uninstall section runs `veritmo setup --uninstall-run --everything --keep-data --quiet` for the install folder
  in the app's config before removing the app (a page offers "also delete my data", passing `--with-data`).
- Linux `.deb` `prerm` runs the same for the recorded install it can find, or prints how to do it; AppImage has no uninstaller: the menu item is the way.
- macOS: the menu item "Uninstall Veritmo…" opens the setup removal screen; at the end the app offers to move itself to the Trash.
- An app install never creates the `internal/launcher` icons; when it finds them from an archive install of the same folder, it removes them.

## D6. Build and CI

`desktop/build.sh <os> <arch>` builds `veritmo` (`CGO_ENABLED=0`) and `veritmo-desktop` (CGO on macOS and Linux; on Windows Wails' WebView2
binding needs no CGO), copies the pinned `dashboard-full`, then packages. GitHub workflow job per system (`ubuntu-22.04` for the AppImage's glibc
and `libwebkit2gtk-4.1-dev`, `windows-2022`, `macos-14`), artifacts attached to the release with `.sha256`. Gitea
`.gitea/workflows/desktop-windows.yml` on `windows-x64` for trials. WebView2 is present on Windows 10/11; the installer bootstraps it if missing.

## Risks

- WebKitGTK on Linux renders the Angular dashboard slightly differently from Chrome: checked in 4.2.
- The macOS app is unsigned: Gatekeeper's "Open Anyway" as documented; notarisation when the Apple Developer account exists.
- Two ways to install on a desktop (app and archive): the archive stays for building engines yourself and for servers; the docs lead with the app.
