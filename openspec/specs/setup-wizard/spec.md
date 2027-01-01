# setup-wizard Specification

## Purpose
The local page of `veritmo setup` that describes the machine, lets the person choose what to install and where, and installs nothing before confirmation. It covers verified and resumable downloads, progress with time estimates and opening Veritmo at the end.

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

The setup SHALL let the user choose native or Docker, ready-made binaries or building them, the features to install (preselected only the essential ones that fit: a small picture model, the smallest video, music and lyrics; the others selectable with their verdict shown, and one button that selects everything that fits) and the install folder. It SHALL show the disk size of the selection next to the free space and SHALL NOT start an install that does not fit. It SHALL show every licence with conditions before confirming, and Stable Fast 3D SHALL be selectable only after its explicit acceptance.

#### Scenario: Not enough disk
- **WHEN** the selection needs more space than is free in the install folder
- **THEN** the install cannot be confirmed and the page says how much is missing

#### Scenario: Feature that does not fit, chosen anyway
- **WHEN** the user selects a feature whose verdict is `no`
- **THEN** it is installed, and its verdict stays shown next to it

### Requirement: The install verifies everything and can be resumed

Every download SHALL be checked against its hash (the manifest's for the programs, the catalog's for the model files) before it is unpacked or used; a component SHALL count as installed only when it verified and unpacked completely, and a re-run SHALL skip what is installed and retry the rest.

#### Scenario: Corrupted download
- **WHEN** an archive does not match its SHA-256
- **THEN** it is not unpacked, the step says so, and retrying downloads it again

### Requirement: The setup ends with dashboard-full open

At the end of a native install the page SHALL offer **Open Veritmo**, which SHALL start the server with `dashboard-full` at the root and take the browser to it; in Docker mode it SHALL start the stack and open the dashboard it serves. An install that was chosen as server only (see `server-only-install`) SHALL end instead on the server's management page, saying where the API is described, and SHALL NOT open a dashboard. No access token is shown: a native server listens on 127.0.0.1 and asks for none.

#### Scenario: Finished install
- **WHEN** the install finishes and the user clicks "Open Veritmo"
- **THEN** the browser shows `dashboard-full` served by the new server

#### Scenario: Finished install, server only
- **WHEN** an install that chose Server only finishes and the user clicks "Open Veritmo"
- **THEN** the browser shows the management page of the server, and no dashboard is opened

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

### Requirement: The setup asks where to keep the models and the projects

The setup page SHALL have one section, "Where to keep", with the folder of the models and the folder of the projects, both inside the install folder by default. It SHALL include what "Models I already have" did: when the models folder already holds models of the catalog they are recognised and not downloaded. It SHALL measure the room on the disk of each folder, adding the two when they share one, SHALL refuse what the check of a folder refuses (spec folder-choice) with its reason, and SHALL write the choice so that the panel can change it later.

#### Scenario: Default
- **WHEN** the person does not touch the section
- **THEN** models and projects are kept inside the install as before

#### Scenario: A big disk for the models
- **WHEN** the models folder is on a disk with room and the install folder is nearly full
- **THEN** the install fits, measured on each disk, and says where each thing goes

#### Scenario: Models already there
- **WHEN** the chosen models folder holds a model of the catalog whole
- **THEN** it is shown as already there and it is not downloaded
