## ADDED Requirements

### Requirement: A part can be added to an existing song

A track with `task: add`, a `source` (a song of the project, a mix or a source file) and a `part` SHALL make only that part, at the source's length
and, when they are measured, its tempo and key, as a new track. A song or a mix named as the source SHALL be rendered to a temporary file first. The
entry SHALL record the task, the part and the source with its hash, and a later change of the source SHALL make it stale. `part` SHALL be one the
engine takes, and the configuration SHALL be refused naming the field otherwise. Variants SHALL give several takes of the part.

#### Scenario: Drums for a song
- **WHEN** a track has `task: add`, `source: {song: "faro"}` and `part: drums` with `variants: 3`
- **THEN** three takes of only drums are made at the song's length, each recording the source's hash

#### Scenario: A part the engine does not take
- **WHEN** `part` names something not in the engine's list
- **THEN** the configuration is refused naming the field and the parts it takes

### Requirement: A sketch can be completed with the parts it lacks

A track with `task: complete`, a `source` and a non-empty `parts` list SHALL make an arrangement with those parts around the source, keeping the
source's material. An empty `parts` SHALL be refused.

#### Scenario: A voice and a guitar
- **WHEN** a recorded voice and guitar are completed with `parts: [drums, bass, keyboard]`
- **THEN** the result has drums, bass and keyboard around the voice and guitar, at the source's length

### Requirement: A track names its best take

A track MAY name its best variant with `best`. Lists and the library SHALL mark it. A mix clip or a song source that names no variant SHALL take the
best one, or the first when none is named. Keeping one take SHALL, with an explicit confirmation, delete the other variants and keep the chosen one as
the only take, with its number and file unchanged. Mix clips that named a deleted take SHALL be moved to the kept one, and the answer SHALL list the
mixes touched. While the project runs, it SHALL be refused.

#### Scenario: The best take in a mix
- **WHEN** a track has `best: 3` and a mix clip names the track without a variant
- **THEN** the mix uses variant 3

#### Scenario: Keep one
- **WHEN** a client keeps variant 2 of a track of three with the confirmation
- **THEN** variants 1 and 3 are deleted, variant 2 is the track's only take and keeps its number and file, and the answer lists no renamed file

#### Scenario: A mix pointed at a deleted take
- **WHEN** a mix clip named variant 3 and variant 2 is kept
- **THEN** the clip now names variant 2, and the answer lists that mix

#### Scenario: Without confirmation
- **WHEN** a client asks to keep one without the confirmation
- **THEN** the answer is `400` and nothing is deleted

### Requirement: A clip of a mix can carry effects

A mix clip MAY carry `eq`, `compressor`, `reverb`, `pan`, `highpass` and `lowpass`, each validated in range. The reverb SHALL use an impulse
response generated on the fly, identical on every run, with no shipped file; if it does not pass for a room, the effect SHALL be named `echo`. They SHALL be rendered in a fixed order
before the clip's gain and fades. The effects SHALL be part of the mix's cache key. A mix whose clips carry no effects SHALL render byte for byte as
before, with the same cache key.

#### Scenario: A brighter voice to the left
- **WHEN** a clip has `eq: {high: 3}`, `compressor: {threshold: -18, ratio: 3}` and `pan: -0.4`
- **THEN** the rendered mix has that clip equalised, compressed and to the left, and its cache key differs from the mix without them

#### Scenario: No effects
- **WHEN** an existing mix with no effects is rendered
- **THEN** its file and cache key are the same as before this change

#### Scenario: Out of range
- **WHEN** a clip has `pan: 2`
- **THEN** the configuration is refused naming the mix, the clip and the field

### Requirement: A mix can be exported as stems

A mix SHALL be exportable as a zip of one WAV per clip that is not muted, each with its effects, gain, fades and trims, padded with silence to its
start so that all of them begin at 0, at the mix's sample rate, with a note of the tempo and key when measured.

#### Scenario: Stems line up
- **WHEN** a mix of a base at 0 s and a voice at 10 s is exported as stems
- **THEN** the zip has two WAVs of the mix's length, the voice silent for its first 10 seconds
