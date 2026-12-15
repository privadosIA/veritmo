# setup-backend-choice Specification

## Purpose
Lets a person choose, in `veritmo setup`, the device the engines will run on (a graphic card with one of the backends it can serve, or the CPU) instead of the one the program would pick, and makes everything the page shows and installs follow that choice.

## Requirements

### Requirement: The features screen offers a choice of device

The features screen of `veritmo setup` SHALL show, above the features, a choice of device with *Automatic*, *CPU only* and, for each graphic card of the machine, one entry per backend that card can serve: its own (NVIDIA CUDA, AMD and Intel Vulkan, Apple Metal) and Vulkan when the card is not Apple's and the machine has a Vulkan loader. Each entry SHALL say the card, its memory when known and the backend, and mark an experimental one (Vulkan) as such.

#### Scenario: A server with an NVIDIA card
- **WHEN** the machine has one NVIDIA card with 8 GB and a Vulkan loader
- **THEN** the choice lists Automatic (CUDA on that card), the card with CUDA, the card with Vulkan (marked experimental) and CPU only

#### Scenario: A machine with no card
- **WHEN** the machine has no graphic card
- **THEN** the choice lists only Automatic, which says it is the CPU, and nothing else is offered

#### Scenario: Two cards
- **WHEN** the machine has two cards
- **THEN** each card is listed with the backends it can serve, so that the second can be chosen

### Requirement: Automatic is the default and changes nothing

*Automatic* (the first card with its own backend, or the CPU when the machine has none) SHALL be selected when the person does not choose, and a plan made with it SHALL be identical to the plan made before this choice existed.

#### Scenario: Nothing chosen
- **WHEN** the person goes through the screen without touching the choice
- **THEN** the plan, the preselected features, the archives and the sizes are those of the plan without a choice

### Requirement: The choice decides which engine archives are installed

The plan SHALL install, for each engine that has several variants (`sd` and the music engine: `cuda`, `vulkan`, `cpu`), the variant that matches the chosen device and the backend that engine can use on it, and SHALL list in the plan which variant each engine got. The programs that have a single variant are not affected.

#### Scenario: CPU only
- **WHEN** CPU only is chosen on a machine with an NVIDIA card
- **THEN** the plan installs the `cpu` archives of `sd` and of the music engine and no `cuda` one

#### Scenario: Vulkan on an NVIDIA card
- **WHEN** the card with Vulkan is chosen
- **THEN** the plan installs the `vulkan` archives of `sd` and of the music engine

#### Scenario: An archive that carries the programs
- **WHEN** the choice is made with an archive of a release that carries its programs
- **THEN** the variant chosen is taken from the archive, with no download of programs

### Requirement: An engine that cannot serve the choice falls back, and the page says so

When the chosen backend is not one the engine of a feature has, the plan SHALL use the backend of the card itself if the engine has it, and the CPU otherwise, and SHALL say, for that feature, which one it used and why. With *CPU only*, a feature whose engine has no CPU build SHALL be shown as not available, and one that is impractical on the CPU SHALL carry the same warning as on a machine with no card; neither is preselected.

#### Scenario: Vulkan chosen, an engine without Vulkan
- **WHEN** Vulkan is chosen on an NVIDIA card and a music service that only runs with CUDA is among the features
- **THEN** that service keeps the card's CUDA, and its line says so

#### Scenario: CPU only, an engine that needs a card
- **WHEN** CPU only is chosen
- **THEN** a feature whose engine does not run on the CPU is listed as not available, with the reason, and is not preselected

### Requirement: The verdict of every feature, the size and the time follow the choice

The verdict of each feature, what is preselected, the memory it asks for, the size on disk and the estimated time shown SHALL be those of the chosen device, computed as `veritmo machine --device` computes them for it, so that choosing CPU shows what the machine would do without its card.

#### Scenario: Choosing CPU changes the verdicts
- **WHEN** the person changes from Automatic to CPU only
- **THEN** the features are evaluated again for the CPU, and the preselection, the total size and the time change with them

### Requirement: The commands of building it yourself follow the choice

When the person builds the engines themselves, the commands of the plan SHALL carry the backend of the choice, in every system, and on Windows the Vulkan ones SHALL go through the script that loads the environment of the Visual Studio C++ tools.

#### Scenario: Building for the CPU on an NVIDIA machine
- **WHEN** CPU only is chosen and the person builds the engines themselves
- **THEN** the commands of `sd` and of the music engine carry `BACKEND=cpu`

### Requirement: The choice is recorded and shown afterwards

The install record SHALL hold the device chosen and, when it is not the card's own backend, the backend. The management screen SHALL show it, and *Add features* SHALL offer it already selected. An install record from before this choice existed SHALL be read as *Automatic*.

#### Scenario: Adding features later
- **WHEN** the person opens the management screen of an install made with CPU only and adds a feature
- **THEN** the device is shown as CPU only, selected, and the new features are planned for it

#### Scenario: Engines already installed
- **WHEN** the management screen is open on an install that already has engines with a device recorded
- **THEN** the choice is shown locked on that device, with a note that to use another one the engines are removed and added again

#### Scenario: An older record
- **WHEN** the install record has no device
- **THEN** it is read as Automatic and nothing about it fails

### Requirement: A choice the machine cannot serve is refused

The server SHALL refuse a plan whose device does not exist on the machine (a card that is not there) or whose backend the card cannot serve, with a message that says what the machine has, and SHALL install nothing for it.

#### Scenario: A card that is gone
- **WHEN** a plan asks for the second card on a machine that has one
- **THEN** it is refused with an error that says the machine has one card, and nothing is written

### Requirement: The manifest says which architectures a CUDA build has

Each entry of origin `built` and variant `cuda` in the components manifest SHALL list the CUDA architectures it was built for (`cuda_archs`), and they SHALL be the ones the build action builds.

#### Scenario: Manifest and build agree
- **WHEN** the tests run
- **THEN** every built CUDA entry lists exactly the architectures of the `cuda-archs` input of the build action

### Requirement: The plan refuses a ready-made CUDA engine a card cannot run

When a native install of ready-made programs would use CUDA on a card whose compute capability is lower than every architecture of the archive, the plan SHALL have a blocker that names the card and its capability and offers Vulkan or building the engines. When the capability is higher than the newest architecture built, the plan SHALL have a warning and no blocker. A build of the engines by the person, a Docker install and a card with no known capability SHALL NOT be checked.

#### Scenario: A GTX 1060
- **WHEN** the plan is made for a card with capability 6.1 and the ready-made CUDA archive built for 75 to 120
- **THEN** it has the blocker, and the same plan with Vulkan chosen has none

#### Scenario: An RTX 3060
- **WHEN** the card has capability 8.6
- **THEN** the plan has no blocker and no warning about the architecture

#### Scenario: A card newer than the build
- **WHEN** the card has capability 12.1 and the archive is built up to 120
- **THEN** the plan has a warning that it should work but is not tested, and no blocker

#### Scenario: The person builds
- **WHEN** the card has capability 6.1 and the person chose to build the engines
- **THEN** the plan has no blocker about the architecture
