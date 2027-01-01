# setup-lifecycle Specification

## Purpose
Makes sure the setup page and the program behind it end cleanly and predictably. It covers exiting and cancelling an install, the setup address that `serve` prints, and what an uninstall shows and removes.

## Requirements

### Requirement: Leaving the setup ends the program

The setup page SHALL have an Exit action on every screen (but the last ones of a removal that stops the server, where nothing is left to end) that ends `veritmo setup` and closes or releases the page; closing the page SHALL also end it once no install or benchmark test is running (heartbeat timeout of 60 s). A terminal the person opened SHALL get its prompt back; a console window the setup opened by itself SHALL close.

#### Scenario: Exit from the first screen
- **WHEN** the person presses Exit on the first screen
- **THEN** `veritmo setup` exits with status 0 and the page says it can be closed (or closes)

#### Scenario: Tab closed
- **WHEN** the tab is closed and no install or benchmark test is running
- **THEN** the program exits within about a minute

### Requirement: Cancelling can undo what the install added

Cancelling a running install SHALL ask in a dialog whether to keep what was downloaded or remove what this install added; removing SHALL take away only the items of this run, never the person's data nor what an earlier install put there; after either choice the program SHALL end as on Exit.

#### Scenario: Cancel and remove
- **WHEN** the person cancels an install halfway and chooses to remove what it added
- **THEN** the items of this run are gone, earlier items and data stay, and the program ends

### Requirement: The printed setup address works

The setup address `veritmo serve` prints SHALL have a host and port a browser can use. It SHALL carry the access key (`?t=<token>`) only when its output is a terminal; with the output as a service log, a container's log, a pipe or a file it SHALL be printed without the key, followed by a line that says the key is not written there and where it is.

#### Scenario: Server with a token, at a terminal
- **WHEN** `veritmo serve --addr 0.0.0.0:4666` starts with a token and its output is a terminal
- **THEN** it prints `http://<lan-address>:4666/setup/?t=<token>` and that address opens the page

#### Scenario: Server with a token, as a service
- **WHEN** the same server starts with its output going to journalctl, a container's log or a file
- **THEN** it prints `http://<lan-address>:4666/setup/` and a line that says where the key is, and the key is nowhere in the output

#### Scenario: A new key
- **WHEN** the person runs `veritmo service token --new`
- **THEN** the environment file gets a new key in place of the old one, the service restarts, and the new key is shown once; the old one no longer opens anything

### Requirement: An uninstall that stops the server finishes visibly

When a removal stops the server that served the page, the page SHALL wait for the helper's result and show it, and SHALL NOT show a network error for that expected stop.

#### Scenario: Remove with the server running
- **WHEN** the person removes everything while the server runs and confirms stopping it
- **THEN** the page shows "Done" with what was removed after the helper finishes

### Requirement: A full uninstall leaves no icon

A full uninstall SHALL remove the icons and entries Veritmo created on the system, including those made by older versions, and list any it found and could not remove (one the person changed, or one the system would not let go); an icon the person moved or renamed is not looked for.

#### Scenario: Windows
- **WHEN** Veritmo is fully uninstalled on Windows
- **THEN** no Start menu shortcut, desktop shortcut or Apps entry of Veritmo remains, and no console window is left open
