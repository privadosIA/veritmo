# setup-download-list Specification

## Purpose
Lets a person see, before confirming, every program and library `veritmo setup` will download, how much each weighs, where it comes from and what is checked, so that what is installed can be trusted and the weight of a choice is known.

## Requirements

### Requirement: The page lists every program and library to download, with its weight

Under the features, the page SHALL list each program and library the plan downloads (the engines, libtorch, ffmpeg, Piper, Chrome for Testing and the like), apart from the models, with its name and variant, the features that need it, its size, and the total of the list. A size that is not known SHALL be said, not counted as zero silently.

#### Scenario: The list of a plan
- **WHEN** the plan downloads `sd` (CUDA), `whisper-cli` and ffmpeg
- **THEN** the list has one line for each with its size, the features it serves, and a total equal to the sum of the sizes shown

#### Scenario: A size that is not known
- **WHEN** the manifest gives no size for a program
- **THEN** its line says the size is not known and the total says that it does not include it

### Requirement: Each line says where it comes from and what is checked

Each line SHALL say whether the file is a build of Veritmo's own components release or another project's program, the host it is downloaded from, and the start of the SHA-256 the download is checked against. An archive that comes with the release archive SHALL be marked as coming with it and counted as no download.

#### Scenario: A program of another project
- **WHEN** the line is ffmpeg
- **THEN** it says it is another project's program, the host it comes from, and shows the start of its SHA-256

#### Scenario: A release archive that carries its programs
- **WHEN** the install is made from an archive that carries its programs
- **THEN** the lines of those programs say they come with the archive, and the download total counts only what is still downloaded

### Requirement: Each device option shows what it adds in downloads

Every entry of the choice of device SHALL show the weight, in programs and libraries, of the plan it would give for the features chosen, so that the difference between options (the CUDA archives against the CPU ones) is visible before choosing.

#### Scenario: CUDA against CPU
- **WHEN** the choice lists the card with CUDA and CPU only
- **THEN** each shows its download weight and the CUDA one is larger than the CPU one by the difference of their archives

#### Scenario: The choice changes the features
- **WHEN** the person selects other features
- **THEN** the weights of the options are computed again for them
