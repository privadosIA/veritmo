# song-patterns Specification

## Purpose
Adds drum kits of one-shot sounds (generated, cut from a song's drums or uploaded) and step patterns laid on a song's beat. A rendered pattern becomes a part of the song that is mixed and exported like the others.

## Requirements

### Requirement: Kits of one-shots come from the models, the song or an upload

The server SHALL keep kits of one-shots in the music library, each sound with its kind and its source, made by generating it from a prompt, by cutting
the hits of a song's drums part, or from an upload, each cut to a single hit, trimmed, faded and evened.

#### Scenario: A kit from the song
- **WHEN** the person asks for the kit of a song that has its parts
- **THEN** the kit has the cleanest kick, snare and hat found in its drums, named after the song

#### Scenario: A sound by prompt
- **WHEN** the person asks for "a dry 808 kick" with four variants
- **THEN** four clips are made and those that are a single clean hit are offered, so there may be fewer than four, each with the licence of the model that made it; when none is, it is `422`

### Requirement: A pattern is a part of the song

A song SHALL be able to hold step patterns (rows of kit sounds, steps with on, velocity and repeat) laid on its own beat grid between two bars. The
grid SHALL be fitted to the attacks of the song's drums part, following their drift; a song with no drums part, or with drums too loose to fit, SHALL
have the steady grid that best fits the beats followed in its audio and, failing that, one at its tempo. A
rendered pattern SHALL be a part of the song, mixed, muted, soloed and exported like the others.

#### Scenario: On the song's beat
- **WHEN** a pattern of 16 steps of 1/16 is laid from bar 9 to bar 17 of a song that has a drums part and whose beat drifts
- **THEN** every step falls on the grid fitted to those drums, which follows the drift, not on a fixed BPM

#### Scenario: Rendered
- **WHEN** the pattern is rendered
- **THEN** the song has a part `pattern-<name>` that plays with the others in the mix
