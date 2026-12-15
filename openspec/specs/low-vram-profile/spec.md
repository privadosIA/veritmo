# low-vram-profile Specification

## Purpose
TBD - created by archiving change add-8gb-profile. Update Purpose after archive.

## Requirements

### Requirement: Small cards get quantized model sets

The catalog SHALL offer, for music and video, model sets that fit in 8 GB of video memory — an ACE-Step 1.5 set with the turbo DiT in Q4_K_M and the 4B LM in Q5_K_M or higher (never Q4_K_M), a smaller set with the 2B turbo and the 0.6B LM, Wan 2.1 T2V 1.3B and Wan 2.2 TI2V 5B Q8 — each pinned by revision and SHA-256 with its licence. The planner SHALL pick the full set on cards where it fits and the smaller set otherwise.

#### Scenario: Music on 8 GB
- **WHEN** a song is generated on an 8 GB NVIDIA card
- **THEN** the "8 GB" ACE-Step set is used and the run finishes without running out of video memory

### Requirement: sd runs in a low-VRAM mode when the card is too small

When a model's `vram_mb` is above the card's usable memory and its `vram_mb_low` fits, the planner SHALL run `sd` with weights offloaded to RAM, the text encoder on the CPU and the VAE in tiles (or on the CPU for video), provided the machine has the RAM the row needs; the run SHALL record the mode.

#### Scenario: Wan 2.2 A14B on 8 GB with 32 GB of RAM
- **WHEN** a Wan 2.2 A14B clip is requested on an 8 GB card with 32 GB of RAM and the row's low-mode figures fit
- **THEN** it runs in low-VRAM mode and the run says so

### Requirement: The verdict says when something fits only slowly

A row that fits only in low-VRAM mode SHALL get `yes-slow` or `tight-slow` with a reason saying part of the model lives in RAM and it is slower; the tier SHALL count it as fitting and its summary SHALL list it apart.

#### Scenario: 8 GB card tier
- **WHEN** the machine is an RTX 5060 8 GB with 32 GB of RAM and the new rows are measured
- **THEN** it is at least Apañao / Decent and its summary includes music

### Requirement: Every new figure is measured on the 8 GB machine

The new rows' `vram_mb`, `vram_mb_low` and `ram_mb_low` SHALL come from benchmark runs on the owner's 8 GB machine, recorded as `measured` with the machine named.

#### Scenario: Unmeasured row
- **WHEN** a new row has no measured figure yet
- **THEN** its verdict is `not-measured`, never a guess
