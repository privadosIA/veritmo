# machine-capabilities Specification

## Purpose
Says, before anything is installed, what a given machine can do with Veritmo: one embedded table of what each feature needs (backends, video memory, RAM, CPU usability, whether each figure is measured), a detection of the machine on Linux, Windows and macOS (NVIDIA, AMD and Intel through Vulkan, Apple Silicon, no GPU), and a verdict per feature with its reason. It only informs: nobody is refused, and the CLI, the API, the installer and the documentation read the same answer.

## Requirements

### Requirement: One table of capabilities is the single source of truth

The program SHALL embed one table with a row per feature giving its engine, the backends the engine supports, its peak video memory, its RAM need, its CPU usability (`usable`, `slow`, `impractical` or `not-measured`), any licence condition, and whether each figure is measured or estimated. A row tied to a catalog model SHALL take its video memory from that model's `vram_mb`.

#### Scenario: Catalog and table agree
- **WHEN** a row names a catalog model and its `vram_mb` differs from the catalog's
- **THEN** the test suite fails naming the row

#### Scenario: Unknown backend is not guessed
- **WHEN** the code of an engine shows no Vulkan build
- **THEN** its row does not list `vulkan` among its backends

### Requirement: The machine is detected on Linux, Windows and macOS

The program SHALL detect the system, architecture, RAM, CPU model and cores, and each GPU with its vendor, name, total memory and the backend it would use (NVIDIA → CUDA, AMD and Intel → Vulkan marked experimental, Apple Silicon → Metal with unified memory, none → CPU), without requiring any program beyond the vendor's driver. What cannot be read SHALL be left empty with a note, and detection SHALL NOT fail as a whole.

#### Scenario: AMD card on Linux
- **WHEN** the machine has an AMD card with 8 GB driven by amdgpu
- **THEN** the GPU is listed as AMD with 8 GB and backend `vulkan`, experimental

#### Scenario: AMD card on Windows with more than 4 GB
- **WHEN** a Windows machine has an AMD card with 16 GB
- **THEN** its total memory is reported as 16 GB, not 4 GB

#### Scenario: No GPU
- **WHEN** the machine has no GPU
- **THEN** detection succeeds with an empty GPU list and the device `auto` resolves to the CPU

### Requirement: Each feature gets a verdict for the chosen device

Given the machine and a device (`auto`, `gpu:<n>` or `cpu`), the program SHALL give each row one of `yes`, `tight`, `no`, `experimental`, `cpu-slow`, `cpu-impractical` or `not-measured`, with a reason in Spanish and English. For a GPU the usable memory SHALL be its total minus 400 MB; `yes` SHALL need 1 GB to spare and `tight` SHALL mean it fits with less. A row whose RAM need is above the machine's RAM SHALL be `no`.

#### Scenario: 8 GB NVIDIA card
- **WHEN** the device is an 8 GB NVIDIA card
- **THEN** Wan 2.2 5B Q4 (6 GB) is `yes`, Stable Fast 3D (7.5 GiB) is `tight` and SDXL (10 GB) is `no`

#### Scenario: Engine without the card's backend
- **WHEN** the device is an AMD card and the row's engine is a .NET TorchSharp service
- **THEN** the verdict is the row's CPU verdict and the reason says the engine has no Vulkan backend

#### Scenario: Vulkan says plain yes only once it has been run
- **WHEN** the device uses Vulkan, the row fits and its Vulkan evidence is not `measured`
- **THEN** the verdict is `experimental`, not `yes`; with the evidence `measured` it is `yes` or `tight`

### Requirement: The CPU view can be asked for

The device `cpu` SHALL evaluate every row as on a machine without GPU, whatever the machine has. It SHALL only change the verdict shown, not what is installed.

#### Scenario: CPU chosen with a GPU present
- **WHEN** `veritmo machine --device cpu` runs on a machine with an NVIDIA card
- **THEN** diffusion video rows say `cpu-impractical` and lyrics with Whisper says `yes`

### Requirement: The same answer is read by the CLI, the API and the documentation

`veritmo machine` (text or `--json`) and `GET /api/machine` SHALL return the same machine and verdicts. The video memory table of `docs/INSTALL.md` SHALL be generated from the capability table, and a check SHALL fail when the document differs.

#### Scenario: Document out of date
- **WHEN** a row of the table changes and `docs/INSTALL.md` is not regenerated
- **THEN** `scripts/check-capability-table.sh` fails

### Requirement: The machine gets a tier with a plain summary

The program SHALL give the machine one of four tiers — Mierder/Potato, Apañao/Decent, Majo/Solid, Bestia/Beast — as the highest tier whose anchor rows of the capability table, and those of every lower tier, all fit (`yes`, `tight` or `experimental`) on the chosen device; every machine SHALL reach the first tier. Under the tier name it SHALL give, in Spanish and English, what the machine can do and what it cannot, built from the verdicts. The joke SHALL be in the tier name only and SHALL refer to the machine, never to the user. When any anchor row of the reached tier or of a lower one fits only as `experimental`, the headline SHALL say so on the same line ("(experimental: Vulkan sin probar en tu tarjeta)" / "(experimental: Vulkan untested on your card)") and a line under it SHALL invite the person to send a machine report; otherwise neither SHALL appear. `veritmo machine` SHALL show the tier first, and its JSON, with `tier.experimental`, and `GET /api/machine` SHALL carry it.

#### Scenario: Machine without GPU
- **WHEN** the machine has no GPU
- **THEN** the tier is Mierder/Potato and the summary says motion graphics, music videos and lyrics work and AI video does not

#### Scenario: 8 GB NVIDIA card
- **WHEN** the device is an 8 GB NVIDIA card with 32 GB of RAM
- **THEN** the tier is Apañao/Decent

#### Scenario: 16 GB card
- **WHEN** the device is a 16 GB NVIDIA card with 32 GB of RAM
- **THEN** the tier is Bestia/Beast, with no experimental mark and `tier.experimental` false

#### Scenario: Tier follows the table
- **WHEN** an anchor row's backend for the card is missing from the table
- **THEN** the tier stops below the tier of that anchor

#### Scenario: 16 GB AMD card
- **WHEN** the device is a 16 GB AMD card with 32 GB of RAM and the Vulkan builds are in the table
- **THEN** the tier is Bestia/Beast, the headline carries "(experimental: Vulkan untested on your card)", a line under it invites a machine report, and `tier.experimental` is true

#### Scenario: Tier reached without the experimental rows
- **WHEN** a machine reaches its tier with anchor rows that fit as `yes` or `tight` on a measured backend
- **THEN** the headline has no mark and there is no invitation

### Requirement: The README states the tiers before the download

The README SHALL list the four tiers with their names and the minimum that reaches each, generated from the anchors, before the download link; a check SHALL fail when it differs.

#### Scenario: Anchor changed
- **WHEN** an anchor row changes and the README is not regenerated
- **THEN** `scripts/check-capability-table.sh` fails

### Requirement: The device an install was made for is the default of the machine report

When no device is asked for, `GET /api/machine` and `veritmo machine` SHALL use the device recorded by the install the program runs in (the folder of its install record), and `auto` when there is no record or it holds none. A device asked for explicitly SHALL always win. The response SHALL say which device it was computed for.

#### Scenario: A server installed for the CPU
- **WHEN** the install record says CPU only and the dashboard asks for the machine without a device
- **THEN** the verdicts are the CPU ones and the response says the device is `cpu`

#### Scenario: A device asked for
- **WHEN** the request names `device=auto`
- **THEN** the verdicts are those of the first card, whatever the record says

#### Scenario: No record
- **WHEN** the program does not run in a folder with an install record
- **THEN** the report is the one it gave before, for `auto`

### Requirement: An NVIDIA card carries its compute capability

The machine report SHALL give, for each NVIDIA card whose driver says it, the compute capability as `compute_cap` ("8.9"). A driver that does not know the field SHALL leave it empty and the rest of the report SHALL be the same.

#### Scenario: Two different cards
- **WHEN** `nvidia-smi` lists an RTX 4070 and an RTX 5060
- **THEN** the report has `compute_cap` "8.9" for the first and "12.0" for the second

#### Scenario: An old driver
- **WHEN** `nvidia-smi` rejects the `compute_cap` field
- **THEN** the cards are read as before and have no `compute_cap`
