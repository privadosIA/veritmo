# server-only-install Specification

## Purpose
Installing the Veritmo server and its engines with no dashboard, for a person who will use the API from a client of their own or will add a dashboard later.

## Requirements

### Requirement: The setup page can install the server only

The page of `veritmo setup` SHALL offer **Server only** next to the choice of features. With it chosen the install SHALL put in place the program, the engines and the models the person ticked and the server of the install SHALL NOT serve a dashboard, even if the release has one next to the program; the setup SHALL NOT require or open one. The install SHALL end on the address and the access token of the server and on the address of its management page, and the record of the install SHALL say that it is server only. Without the choice the setup SHALL do what it did.

#### Scenario: Server only, with the engines
- **WHEN** the person ticks Server only and two features and confirms
- **THEN** the program and those two features are installed, the server is started so that it serves no dashboard, and the last screen shows the address, the token and the management page

#### Scenario: The choice is not made
- **WHEN** the person installs without ticking it, from a release that carries the dashboard
- **THEN** the install is the one it was: the server is started with the dashboard at its root

#### Scenario: A release with no dashboard
- **WHEN** the archive the setup runs from carries no dashboard
- **THEN** the page offers Server only already ticked, says why, and the install is made as above

### Requirement: The unattended setup can install the server only

`veritmo setup --unattended --server-only` SHALL install as the page does with Server only chosen, with the features, backend and folder given. The output SHALL end with the tier, what was installed, the address of the API and where its documentation is, and the exit status SHALL be the ones of an unattended setup. `--server-only` without `--unattended` SHALL be refused with status 2, as the other options of the unattended setup are.

#### Scenario: A machine with no screen
- **WHEN** `veritmo setup --unattended --server-only --dir /opt/veritmo` runs over SSH
- **THEN** the essential package is installed with no dashboard and the output names the address of the API

#### Scenario: Without --unattended
- **WHEN** `veritmo setup --server-only` is run
- **THEN** nothing is done and the exit status is 2, saying that it goes with `--unattended`

### Requirement: An install that is server only opens on its management page

For an install that is server only, `veritmo open` and the icon the setup leaves SHALL start the server when it is not running and open its management page, not the root, which has no front end. The management screen SHALL say that the install is server only and, when the release in use carries a dashboard, SHALL offer to add it; adding it SHALL install what a normal install installs and clear the mark.

#### Scenario: The icon of a server-only install
- **WHEN** the person opens the icon of an install that is server only
- **THEN** the server is started if needed and the browser shows the management page

#### Scenario: Adding the dashboard later
- **WHEN** the person chooses to add the dashboard to a server-only install with a release that carries it
- **THEN** the record no longer says server only, the start script of the install no longer leaves the dashboard out, and the root of the server shows it the next time it starts

### Requirement: The shell installer can install the server only

`scripts/install.sh` SHALL accept `--only server` as a group of git, a C compiler, make, curl, ffmpeg, Go and the build of `bin/veritmo`, and SHALL offer it as a choice when it asks what to install. With it the installer SHALL NOT build or download an engine, a service, a model, a browser or Node. The report and `--dry-run` SHALL name the group and the pieces in it.

#### Scenario: Only the server
- **WHEN** `bash scripts/install.sh --only server --yes` runs on a machine with a compiler and no Go
- **THEN** Go is installed if the system can and `bin/veritmo` is built, and no engine is touched

#### Scenario: The group in a dry run
- **WHEN** `bash scripts/install.sh --only server --dry-run` runs
- **THEN** the plan lists the pieces of the group and nothing else, and nothing is installed
