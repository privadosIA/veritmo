# Tasks: add-desktop-app

**Order**: after `fix-setup-lifecycle` (the app relies on its exit and heartbeat). Commit messages in Spanish. Every task names how to verify it.
**(owner)** marks the owner's tasks.

## 1. Program side

- [x] 1.1 `--print-address-json` and `--parent-pid` for `veritmo setup` and `veritmo serve`; `POST /api/shutdown` (loopback and session token only); `GET /api/busy`. Verify: tests (JSON line once listening; exit when the parent PID disappears; shutdown refused off loopback).

- [x] 1.2 `veritmo setup --for-app` (D2, decision 2026-12-09): never starts a server of its own nor creates icons; "Open Veritmo" prints `{"event":"installed","dir":…}` and exits; Exit/cancel print `{"event":"exit"}`; the app starts `serve` from that folder (and restarts it after "Manage installation" changes something). Verify: tests — with `--for-app` no `serve` process is started and no launcher file is written; the event lines; an app-side test with a fake child.
Commit: `Programa: dirección en JSON, salir con el proceso padre y apagado limpio para la app`

## 2. The app

- [ ] 2.1 Choose and pin the Wails version (D0) and write why in `desktop/README.md`; `desktop/` module (D1), child start (D2), loading and error view. Verify: on the Mac, `veritmo-desktop` opens the setup page with no install and the dashboard with one; `CGO_ENABLED=0 go build ./cmd/veritmo` still pulls no Wails dependency.
- [ ] 2.2 Closing (D3) and "Manage installation". Verify: no `veritmo` process after closing idle; the dialog during a fake busy state.
- [ ] 2.3 The page inside the app (D4): folder dialog, external links, save dialog. Verify: setup browser tests still pass outside the app; manual check in the app.

Commit: `App de escritorio con Wails: una ventana con el asistente y el dashboard`

## 3. Installers and uninstall

- [x] 3.1 Packages (NSIS per user, dmg, AppImage, deb) without engines; uninstall hooks (D5); launcher icons not made for app installs and removed when replacing an archive install. Verify: the dmg built on the Mac; the NSIS script reviewed.
- [ ] 3.2 `desktop/build.sh`, GitHub workflow jobs, `.gitea/workflows/desktop-windows.yml`. Verify: YAML parses; the Gitea run on `windows-x64` **(owner)**.

Commit: `Instaladores de la app para Windows, macOS y Linux, y su desinstalación`

## 4. Docs and checks

- [x] 4.1 INSTALL (en/es) and README lead with the app on desktops; the archive and the browser way for servers and building engines. CHANGELOG.
- [ ] 4.2 **(owner)** Windows laptop: install, first run, install engines, render a picture, close, reopen, uninstall from *Apps* — nothing left. Same on the Mac (dmg) and on Linux (AppImage on CachyOS; check WebKitGTK renders the dashboard well).
- [ ] 4.3 `go test ./...` (and in `desktop/`), `scripts/check-docs.sh`; archive.
