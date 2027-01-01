# headless-install Specification

## Purpose
Installing and running Veritmo on a machine with no screen. It covers `veritmo setup --unattended`, including a models folder shared between installs, running the server as a systemd service, and the `/setup/` page for managing an install from another computer.

## Requirements

### Requirement: Veritmo can be installed without the page

`veritmo setup --unattended` SHALL install the essential package for the detected machine, or the features, backend and folder given, without opening a page; it SHALL refuse before downloading when the selection does not fit on disk or needs a licence not accepted, print the tier and what it installed, and exit non-zero on failure, resumable on a re-run.

#### Scenario: Server without a screen
- **WHEN** `veritmo setup --unattended --dir /opt/veritmo` runs over SSH on a Linux machine with an NVIDIA card
- **THEN** the essential package is installed and the output closes with the tier, the list of what was installed and how to start it

#### Scenario: Licence not accepted
- **WHEN** `--features` includes Stable Fast 3D without `--accept-licence stability-community`
- **THEN** nothing is downloaded and the exit status is 2

### Requirement: The models of an install can live in a folder shared with others

`veritmo setup --unattended --share-models DIR` SHALL put the models in DIR (an existing, writable folder outside the install folder) by making `models/` of the install a link to it before anything is downloaded, SHALL measure the room for the models in DIR and the room for the programs in the install folder, and SHALL leave DIR's models where they are when the install is uninstalled.

#### Scenario: Light install
- **WHEN** the install folder has 3 GB free and DIR has 800 GB, and the essential package needs 40 GB of models
- **THEN** it installs, `models/` of the install is a link to DIR, and the models are in DIR

#### Scenario: Not enough room in the shared folder
- **WHEN** DIR has less free than the models need
- **THEN** nothing is downloaded, the link is not made and the message names the shared folder

#### Scenario: Uninstall
- **WHEN** an install that shares its models is uninstalled
- **THEN** the programs go and the models of DIR stay, and the plan says why

### Requirement: The server can run as a service

`veritmo service install` SHALL create and enable a systemd unit that runs `veritmo serve` at boot with its address and token in a file only the service can read, and `veritmo service remove` SHALL take it away.

#### Scenario: Boot
- **WHEN** the machine restarts after `veritmo service install --addr 0.0.0.0:4666 --generate-token`
- **THEN** Veritmo answers on port 4666 and requires the printed token

#### Scenario: What is generated goes outside
- **WHEN** the service is installed with `--media-dir /mnt/shared/media`
- **THEN** the projects (videos, music, pictures) are kept in that folder, not in the install folder

### Requirement: The setup page is available from the server after any install

`veritmo serve` SHALL serve the setup page in manage mode at `/setup/`, protected by the server's access rules, so that an install made without the page can be managed with it from another computer.

#### Scenario: Managing an unattended install remotely
- **WHEN** the owner opens `http://<host>:4666/setup/` from another computer with the access token
- **THEN** the manage screen shows the tier, what is installed and lets them add features or remove what is installed

#### Scenario: Without the token
- **WHEN** the same address is opened from another computer without the token
- **THEN** it is refused

### Requirement: The unattended install can choose the folder of the projects

`veritmo setup --unattended` SHALL take `--media-dir DIR` (and `--share-models DIR` for the models, as it does) with the same checks as the page, SHALL measure the room on each disk, SHALL stop before downloading anything when a folder is refused, naming it and the reason, and SHALL write the choice file.

#### Scenario: Refused folder
- **WHEN** `--media-dir` names a folder inside the models folder
- **THEN** nothing is downloaded and the message names both folders
