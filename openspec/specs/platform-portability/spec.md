# platform-portability Specification

## Purpose
TBD - created by archiving change port-to-windows-macos. Update Purpose after archive.

## Requirements

### Requirement: The server builds and its tests pass on Linux, Windows and macOS

`go build ./cmd/veritmo` SHALL succeed for linux/amd64, windows/amd64 and darwin/arm64, and `go test ./...` SHALL pass on each of the three systems; a test that cannot run on a system SHALL say why, and none SHALL be skipped on Linux.

#### Scenario: Windows build
- **WHEN** `GOOS=windows GOARCH=amd64 go build ./cmd/veritmo` runs
- **THEN** it succeeds

#### Scenario: CI on the three systems
- **WHEN** a commit is pushed to the public repository
- **THEN** the tests run on Linux, Windows and macOS and all pass

### Requirement: A program the server starts never outlives it

Every program the server starts SHALL run in its own process group (Unix) or job object (Windows); cancelling it, or the server exiting, SHALL end it and every program it started.

#### Scenario: Blender started a child
- **WHEN** a run that started Blender, which started its own children, is cancelled on Windows
- **THEN** no Blender process is left running

### Requirement: Free disk, memory and process facts are read on every system

Free disk SHALL be read through one function per system, total and available RAM through the machine detection, and whether a process is alive, its start time and its resident memory through one package per system; no code SHALL read `/proc` outside the Linux implementation of those.

#### Scenario: Free disk on Windows
- **WHEN** the storage report runs on Windows
- **THEN** it shows the free space of the drive that holds the media folder

### Requirement: Services the server started are recognised without /proc

The server SHALL recognise the services it started from a state file with their PID, start time and executable, checked against the live process and its health endpoint, and SHALL discard a state file whose PID now belongs to another process.

#### Scenario: Reused PID
- **WHEN** a recorded service PID is alive but its start time differs from the recorded one
- **THEN** the service is treated as not running and the state file is removed

### Requirement: The memory cap is applied by the server where the system allows it

`veritmo serve --mem-max` SHALL cap the server and everything it starts: with a job object on Windows, with `systemd-run` on Linux when available, as today; on macOS it SHALL say the cap cannot be enforced. The default SHALL be 85 % of RAM and `off` SHALL disable it.

#### Scenario: Windows cap
- **WHEN** the server runs on Windows with `--mem-max 24G` and a child tries to use more
- **THEN** that child fails for lack of memory and the machine stays responsive

### Requirement: Paths follow each system's conventions without moving Linux files

Configuration and cache SHALL live under the system's configuration and cache folders (`%AppData%`, `~/Library`), keeping `~/.config/veritmo` and `~/.cache/veritmo` on Linux, and program files SHALL be found with the `.exe` suffix on Windows.

#### Scenario: Linux unchanged
- **WHEN** the server runs on Linux after this change
- **THEN** it reads and writes the same configuration and cache paths as before
