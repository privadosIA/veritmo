# install-launcher Specification

## Purpose
TBD - created by archiving change add-install-launcher. Update Purpose after archive.

## Requirements

### Requirement: An install leaves an icon that opens Veritmo

A native install SHALL leave on the desktop and in the applications menu an icon named Veritmo that opens the product in the browser, starting the server first when it is not running, without administrator rights and without a terminal.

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

The files of the launcher SHALL be recorded and removed with the install; one that no longer carries the marker the launcher wrote SHALL be left.

#### Scenario: Replaced by the person
- **WHEN** the person replaced the shortcut with their own file of the same name
- **THEN** the uninstall leaves it and says so
