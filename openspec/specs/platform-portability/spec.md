# platform-portability Specification

## Purpose
Makes the server work on Linux, Windows and macOS. It covers building and testing on each system, how started programs and services are managed, reading machine and process facts, the memory cap, and where configuration and cache files live.

## Requirements

### Requirement: The server builds and its tests pass on Linux, Windows and macOS

`go build ./cmd/veritmo` SHALL succeed for linux/amd64, windows/amd64 and darwin/arm64, and `go test ./...` SHALL pass on each of the three systems; a test that cannot run (on that system, or without a program, a card or a variable it needs) SHALL skip itself and say why.

#### Scenario: Windows build
- **WHEN** `GOOS=windows GOARCH=amd64 go build ./cmd/veritmo` runs
- **THEN** it succeeds

#### Scenario: CI on the three systems
- **WHEN** the Tests workflow of the public repository is started by hand for one system or for all
- **THEN** the program is built and `go test ./...` runs on each system asked for; a push does not start it

### Requirement: A program the server starts never outlives it

The programs that do a run's work, the video renderer's browser, the installs and the benchmark SHALL run in their own process group (Unix) or job object (Windows); cancelling one, or shutting the server down, SHALL end it and every program it started. The services of the music engines and the setup page that the server opens are the exception: they SHALL be started apart on purpose, to keep running after the server.

#### Scenario: Blender started a child
- **WHEN** a run that started Blender, which started its own children, is cancelled on Windows
- **THEN** no Blender process is left running

### Requirement: Free disk, memory and process facts are read on every system

Free disk SHALL be read through one function per system, total and available RAM through the machine detection, and whether a process is alive, its start time and its resident memory through one package per system; what reads `/proc` SHALL be the Linux implementation, or SHALL do without it where there is none (the recognition of a started service also reads the process environment there, as a second confirmation).

#### Scenario: Free disk on Windows
- **WHEN** the storage report runs on Windows
- **THEN** it shows the free space of the drive that holds the media folder

### Requirement: Services the server started are recognised without /proc

The server SHALL recognise the services it started from a state file with their PID, start time and port, checked against the live process (alive, and started at that time), and SHALL discard a state file whose PID now belongs to another process. Whether a recognised service answers SHALL be asked of its health endpoint before it is used.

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
