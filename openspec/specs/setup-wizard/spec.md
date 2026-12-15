# setup-wizard Specification

## Purpose
TBD - created by archiving change add-setup-wizard. Update Purpose after archive.

## Requirements

### Requirement: The install starts with a pre-install page and installs nothing before confirmation

`veritmo setup` SHALL open a local page whose first screen shows the machine's tier with its summary, the experimental mark when it applies, the machine (system, CPU, RAM, GPUs with memory and driver version, free disk at the install folder) and a way to see the verdict of every feature. Nothing SHALL be downloaded or written to the install folder before the user confirms the install on the last choice screen.

#### Scenario: Modest machine
- **WHEN** `veritmo setup` runs on a machine without GPU
- **THEN** the first screen says the machine is Mierder 🥔 / Potato and what it can and cannot do, and the install folder is still empty

#### Scenario: Closing at the first screen
- **WHEN** the user closes the setup on the first screen
- **THEN** no file has been downloaded or written

### Requirement: The setup page is reachable only by the local user who started it

The setup SHALL listen on 127.0.0.1 only and SHALL refuse any request that does not carry the random token of the URL it opened.

#### Scenario: Request without token
- **WHEN** a request reaches the setup API without the token
- **THEN** it is refused and nothing changes

### Requirement: The user chooses how and what, informed of size and licences

The setup SHALL let the user choose native or Docker, ready-made binaries or building them, the features to install (preselected where the verdict fits, the others selectable with their verdict shown) and the install folder. It SHALL show the disk size of the selection next to the free space and SHALL NOT start an install that does not fit. It SHALL show every licence with conditions before confirming, and Stable Fast 3D SHALL be selectable only after its explicit acceptance.

#### Scenario: Not enough disk
- **WHEN** the selection needs more space than is free in the install folder
- **THEN** the install cannot be confirmed and the page says how much is missing

#### Scenario: Feature that does not fit, chosen anyway
- **WHEN** the user selects a feature whose verdict is `no`
- **THEN** it is installed, and its verdict stays shown next to it

### Requirement: The install verifies everything and can be resumed

Every download SHALL be checked against the hash of the manifest before it is unpacked; a component SHALL count as installed only when it verified and unpacked completely, and a re-run SHALL skip what is installed and retry the rest.

#### Scenario: Corrupted download
- **WHEN** an archive does not match its SHA-256
- **THEN** it is not unpacked, the step says so, and retrying downloads it again

### Requirement: The setup ends with dashboard-full open

At the end of a native install the setup SHALL start the server with `dashboard-full` at the root and open it in the browser; in Docker mode it SHALL start the stack and open the dashboard it serves. An install that was chosen as server only (see `server-only-install`) SHALL end instead on the address and token of the server and its management page, and SHALL NOT open a dashboard.

#### Scenario: Finished install
- **WHEN** the install finishes and the user clicks "Open Veritmo"
- **THEN** the browser shows `dashboard-full` served by the new server

#### Scenario: Finished install, server only
- **WHEN** an install that chose Server only finishes
- **THEN** the page shows the address, the token and the management page, and no dashboard is opened

### Requirement: A download that was cut resumes where it stopped

The installer SHALL keep the partial file of a download cut by the network, the person or the system and, on the next attempt, ask the server for the rest of the file (`Range`, with `If-Range`) instead of the whole file. It SHALL start the file over when the server's file is not the same one, when the server does not take ranges, or when the partial file has nothing that identifies it. The hash of the manifest SHALL be checked over the whole file.

#### Scenario: A cut in one run, finished in the next
- **WHEN** a download stops half way and the install is run again
- **THEN** the second run asks for the bytes from where the first stopped, and the installed file has the hash of the manifest

#### Scenario: The file changed on the server
- **WHEN** the partial file was made from a file whose ETag is no longer the server's
- **THEN** the file is downloaded again from the start and what is installed is the new file

#### Scenario: A wrong hash
- **WHEN** a file arrives whole and its hash is not the manifest's
- **THEN** nothing is unpacked and the partial file is removed

### Requirement: A cut inside a run is tried again by itself

The installer SHALL try a download again after a connection problem, up to five times with a wait that doubles from two to thirty seconds, picking up from the partial file, and SHALL tell the page. A refusal of the server (404), a full disk, the person stopping the install and a hash that does not match SHALL NOT be tried again.

#### Scenario: One cut
- **WHEN** the connection drops once during a download
- **THEN** the same run finishes it without the person doing anything

### Requirement: The page says how long the downloads that are left take

While an install runs, the progress SHALL carry the bytes left to download and, once the speed has been measured for a few seconds, the time they take at that speed, and the page SHALL show them; before that it SHALL say that it is measuring, and it SHALL say when some download has no known size.

#### Scenario: Under way
- **WHEN** the install has been running for more than five seconds with a measured speed
- **THEN** the page shows what is left and "about N min at X MB/s"

#### Scenario: Just started
- **WHEN** the install started a moment ago
- **THEN** the page shows what is left and that it is measuring the speed, and no time
