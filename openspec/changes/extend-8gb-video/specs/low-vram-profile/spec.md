# low-vram-profile

## ADDED Requirements

### Requirement: Video rows have measured low-VRAM figures

The video rows Wan 2.2 5B, Wan 2.2 A14B, Wan 2.1 T2V 1.3B, LTX 2.3 and Wan VACE 1.3B, and the picture rows SDXL and FLUX.1 Kontext, SHALL carry low-VRAM
figures measured on an 8 GB card, or stay `not-measured`.

#### Scenario: 8 GB card after the measurements
- **WHEN** `veritmo machine` runs on an RTX 5060 8 GB with 32 GB of RAM
- **THEN** every video row says `yes`, `yes-slow`, `tight-slow`, `no` or `not-measured` from figures measured on that kind of card, never a guess

### Requirement: The planner chooses the mode per row

For each model of a plan the planner SHALL choose normal mode when it fits and low-VRAM mode when only that fits and the RAM covers it, SHALL estimate the
time from the figures of the chosen mode, and the run SHALL record the mode.

#### Scenario: Wan A14B on 8 GB
- **WHEN** a Wan 2.2 A14B scene is planned on an 8 GB card with 32 GB of RAM and its low figures fit
- **THEN** it runs in low-VRAM mode, the estimate uses the low figure, and the run records the mode

### Requirement: A piece can be previewed at half resolution

A video scene or a videoclip piece SHALL be renderable at half width and height with the same prompt and seed, and a full render after it SHALL reuse the seed.

#### Scenario: Preview then full
- **WHEN** the user previews piece 4 and then asks for the full render
- **THEN** the full render uses the same prompt and seed as the preview
