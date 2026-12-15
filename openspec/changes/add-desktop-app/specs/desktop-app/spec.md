# desktop-app

## ADDED Requirements

### Requirement: Veritmo runs on a desktop as one application window

The desktop app SHALL show the setup page on the first run and `dashboard-full` afterwards in its own window, running the Veritmo program as a child process on loopback with a session token, with no terminal window and no browser tab.

#### Scenario: First run on Windows
- **WHEN** the person installs the app and opens it from the Start menu
- **THEN** one window shows the setup's first screen with the machine's tier, and no console window appears

#### Scenario: Second launch
- **WHEN** the app is already open and the person opens it again
- **THEN** the existing window comes to the front

### Requirement: Closing the window ends everything it started

Closing the app's window SHALL stop the child process and every program it started; when a render or an install is running, the app SHALL ask before stopping it. If the app process dies, the child SHALL exit by itself.

#### Scenario: Close while idle
- **WHEN** the window is closed and nothing is running
- **THEN** no Veritmo process remains

#### Scenario: Close during a render
- **WHEN** the window is closed while a video renders
- **THEN** a dialog asks whether to stop it, and choosing to keep it leaves the window open

### Requirement: The app is a separate program

The desktop app SHALL be its own program (`veritmo-desktop`) in its own Go module, so that `veritmo` keeps building without CGO for servers, Proxmox and Docker.

#### Scenario: Server build
- **WHEN** `CGO_ENABLED=0 go build ./cmd/veritmo` runs after this change
- **THEN** it succeeds and pulls no Wails or WebView dependency

### Requirement: The system installer and uninstaller handle the whole install

The app SHALL be distributed as a Windows NSIS installer (per user), a macOS `.dmg` and Linux AppImage and `.deb`, holding the app, the program, `dashboard-full` and `components.lock` but no engines. Uninstalling the app SHALL remove what the setup installed for it (keeping the person's data unless they choose otherwise) and leave no Veritmo icon or entry.

#### Scenario: Uninstall from Windows Apps
- **WHEN** Veritmo is uninstalled from *Settings › Apps*
- **THEN** the engines and models of its install are removed, the data stays, and no shortcut, entry or console window remains

### Requirement: Links and files use the system

Inside the app, links to other sites SHALL open in the system browser, choosing a folder SHALL use the system's dialog, and saving a report SHALL use the system's save dialog.

#### Scenario: Sending a machine report
- **WHEN** the person presses "Send this report" in the app
- **THEN** GitHub's form opens in the system browser
