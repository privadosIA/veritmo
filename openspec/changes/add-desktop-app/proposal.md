# Proposal: add-desktop-app

## Why

On a desktop, Veritmo is today a terminal program that opens a browser tab: two things that do not know about each other. The owner's tests of v0.2.0 (2026-12-09) show the cost: a terminal left open behind every page, a program still running after the tab is closed, a console window that stays on Windows, an icon that survives the uninstall, a page stuck on "Failed to fetch" when the server it came from stops. `fix-setup-lifecycle` patches those for the browser way, which stays for servers without a screen (Proxmox, Docker, SSH). For the desktop, the fix is an application: one window, no terminal, closing the window closes everything, and the system's own installer and uninstaller.

The owner chose **Wails** (Go) over Tauri (Rust) on 2026-12-09: the project already has Go, Angular and .NET; Rust only to open a window is one more toolchain to keep. Wails does the same thing with the system's own WebView (WebView2, WKWebView, WebKitGTK) and its native side in Go.

## What changes

- **A Wails desktop app** in `desktop/` of this repository, built as its own program, `veritmo-desktop`: one window that shows the setup page on the first run and `dashboard-full` afterwards. No terminal, no browser tab. It is a separate binary because the window needs CGO on macOS and Linux (WebKit), and `veritmo` stays CGO-free for servers, Proxmox and Docker.
- **The Veritmo program as a child process**: the app starts `veritmo setup` (first run, or when the person asks to manage the install) or `veritmo serve` (afterwards) on 127.0.0.1 with a free port and a token made for this session, reads the address the program prints in a machine-readable line, and loads it in its window. Closing the window stops the child cleanly (and kills it if it does not stop in time); if a render or an install is running, it asks first.
- **Small installers**: Windows NSIS (per user, no administrator) from Wails' packaging, macOS `.app` in a `.dmg`, Linux AppImage and `.deb` (Wails' packaging where the pinned version has it, else `nfpm`/`appimagetool` in the build script). They hold the app, the `veritmo` program, `dashboard-full` and `components.lock` — not the engines: the setup downloads those from the components release, checking every SHA-256, as today. Their icon, Start-menu/Applications entry and uninstall entry are the system's own.
- **Uninstall that takes everything Veritmo installed**: the system uninstaller (Windows *Apps*, the `.deb` removal) and the app's own "Uninstall Veritmo…" menu item run the setup's removal of the install record (engines and models; the person's data kept unless they choose otherwise in the app). On macOS, where dragging the app to the Trash runs no code, the menu item is the way, and the app removes an old "Uninstall Veritmo" app left by earlier versions.
- **Native pieces where the web page used workarounds**: the folder picker uses the system dialog through Wails (the page detects the app); links to other sites (GitHub's machine-report form, the examples site, licences) open in the system browser; the benchmark report is saved with the system's save dialog; a second launch focuses the running window (single instance).
- **The browser way stays** for headless installs (`veritmo setup --unattended`, `/setup/` served by the server, Proxmox, Docker), with the same page.
- **CI**: GitHub Actions builds the three installers on a `v*` tag next to the current archives; a Gitea workflow builds the Windows installer on the owner's Windows runner for trials. Unsigned at first, as the archives (SignPath later signs the Windows installer).

## What does not change

- The setup page, the server, the dashboard and the components: the app only hosts them.
- Updates inside the app are a later change.

## Impact

- New `desktop/` (a Go module with Wails, pinned to an exact version; no front end of its own beyond a tiny loading/error page); `veritmo setup` and `veritmo serve` gain `--print-address-json` (one JSON line with the URL once listening) and `--parent-pid` (exit when the app dies); the setup page detects the app (a flag the app sets in the page) for the folder dialog, external links and saving files; release workflows; `docs/INSTALL.md` (en/es) leads with the app on desktops; the desktop icons made by `internal/launcher` are not created for app installs (the bundler's are used) and are removed when an app install replaces an archive install.
