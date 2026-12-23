# song-patterns Specification

## Purpose
TBD - created by archiving change add-song-patterns. Update Purpose after archive.

## Requirements

### Requirement: Kits of one-shots come from the models, the song or an upload

The server SHALL keep kits of one-shots in the music library, each sound with its kind and its source, made by generating it from a prompt, by cutting
the hits of a song's drums part, or from an upload, each cut to a single hit, trimmed, faded and evened.

#### Scenario: A kit from the song
- **WHEN** the person asks for the kit of a song that has its parts
- **THEN** the kit has the cleanest kick, snare and hat found in its drums, named after the song

#### Scenario: A sound by prompt
- **WHEN** the person asks for "a dry 808 kick" with four variants
- **THEN** four short single hits are offered, each with the licence of the model that made it

### Requirement: A pattern is a part of the song

A song SHALL be able to hold step patterns (rows of kit sounds, steps with on, velocity and repeat) laid on its own beat grid between two bars, and a
rendered pattern SHALL be a part of the song, mixed, muted, soloed and exported like the others.

#### Scenario: On the song's beat
- **WHEN** a pattern of 16 steps of 1/16 is laid from bar 9 to bar 17 of a song whose beat drifts
- **THEN** every step falls on the song map's grid, not on a fixed BPM

#### Scenario: Rendered
- **WHEN** the pattern is rendered
- **THEN** the song has a part `pattern-<name>` that plays with the others in the mix
