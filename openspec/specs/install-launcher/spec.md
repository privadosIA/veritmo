# install-launcher Specification

## Purpose
Gives a native install a desktop and applications-menu icon that starts the server if needed and opens Veritmo. It covers when the setup page makes the icons, how they are recorded and how the uninstall removes them.

## Requirements

### Requirement: An install leaves an icon that opens Veritmo

The setup page of a native install SHALL leave on the desktop and in the applications menu an icon named Veritmo when the person opens Veritmo from it (at the end of the install or from the management screen) or asks for the icon there. The icon opens the product in the browser, starting the server first when it is not running, without administrator rights and without a terminal. `veritmo setup --unattended` makes no icon.

#### Scenario: Server stopped
- **WHEN** the person clicks the icon and no server answers
- **THEN** the server of the install is started, awaited, and the browser opens on it

#### Scenario: Server running
- **WHEN** the person clicks the icon and the server answers
- **THEN** the browser opens on it and no second server is started

### Requirement: A launcher that cannot be made does not fail the install

If a folder cannot be written the setup SHALL say which icon was not made and why, and the install SHALL stay installed.

#### Scenario: Desktop not writable
- **WHEN** the desktop folder refuses the write
- **THEN** the other icons are still made and the page names the one that was not

### Requirement: The uninstall removes what the launcher wrote, and only that

The files of the launcher SHALL be recorded with a SHA-256 of what was written and removed when the whole install is uninstalled; one that was changed since SHALL be left. Icons that the record does not list, at the launcher's known places, SHALL be removed too when they open this install's folder.

#### Scenario: Replaced by the person
- **WHEN** the person replaced the shortcut with their own file of the same name
- **THEN** the uninstall leaves it and says so
