# own-song Specification

## Purpose
A person can bring a song they already have (an MP3 or WAV in a music project's sources) and use it as a track of the project: the run copies it byte for byte, with no music engine and no models, and from then on it is a normal song for the chop, the videoclip, the music motion pieces and the library. The rights are confirmed by the person, never assumed, and the song's audio never leaves the project.

## Requirements

### Requirement: A track of a music project can be an own song

A track of a music project SHALL be an own song when it has `own_song` naming an MP3 or WAV file in the project's `sources/`. Such a track SHALL have
`rights_confirmed: true`, and SHALL NOT carry the fields of a generation (`prompt`, `tags`, `task`, `source`, `reference`, `adapter`,
`adapter_scale`, `seed`, `variants` other than 1, `use_lm`, `duration_seconds`, `cover`, `vocals`); the configuration SHALL be refused with a message
naming the field or the missing confirmation. It MAY carry `title`, `lyrics`, `instrumental`, `vocal_language`, `bpm`, `keyscale` and
`timesignature`.

#### Scenario: A valid own song
- **WHEN** a track has `own_song: mi-cancion.mp3`, the file is in `sources/` and `rights_confirmed: true`
- **THEN** the configuration is valid and the track is an own song

#### Scenario: Without the confirmation
- **WHEN** an own-song track has no `rights_confirmed` or has it `false`
- **THEN** the configuration is refused saying the rights must be confirmed

#### Scenario: With a generation field
- **WHEN** an own-song track also has a `prompt` or a `task`
- **THEN** the configuration is refused naming that field

#### Scenario: A source that is not there
- **WHEN** `own_song` names a file that is not in `sources/`, or one that is not MP3 or WAV
- **THEN** the configuration is refused naming the file; for FLAC, M4A, OGG or Opus the message says to convert it to MP3 or WAV

### Requirement: The run copies an own song without changing it

A run that processes an own-song track SHALL NOT compose or synthesise anything for it. It SHALL copy the source, byte for byte, to the export folder
as the track's version 0, and SHALL NOT re-encode it, change its loudness, write tags or attach a cover. Its manifest entry SHALL have `origin: "own"`,
the file, its SHA-256, its length in seconds, the title, the lyrics (unless instrumental), the musical fields the track has, the usual checks, and
`params` naming the source; it SHALL name no synthesis model, seed or caption. An unchanged source SHALL NOT be copied again; a replaced source SHALL
be copied and change the entry's hash.

#### Scenario: The copy is the source
- **WHEN** a run processes an own-song track
- **THEN** the exported file is byte-identical to the source and the entry has `origin: "own"` and the source's hash

#### Scenario: The loudness setting does not apply
- **WHEN** the project has `defaults.music.loudness_lufs` and an own-song track
- **THEN** the own song is exported at its own loudness and its entry has no loudness gain

#### Scenario: Run again
- **WHEN** a second run processes the same own song with the same source
- **THEN** nothing is copied and the entry is the same

#### Scenario: The source is replaced
- **WHEN** the source is uploaded again with other content and the track is run
- **THEN** the new content is exported and the entry's hash changes

#### Scenario: It survives other runs
- **WHEN** a run is limited to another track of the project
- **THEN** the own song's entry and file stay in the manifest and in the exports

### Requirement: Own songs need no music engine

A run whose tracks to process are all own songs SHALL NOT create, start or require a music engine, its programs or its models. A run that also
processes generated tracks SHALL use the engine only for them.

#### Scenario: No engine installed
- **WHEN** no music engine is installed and a run processes only an own-song track
- **THEN** the run succeeds and the song is listed

#### Scenario: Mixed project
- **WHEN** a run processes a generated track and an own-song track
- **THEN** the engine runs once for the generated one and the own song is copied

### Requirement: An own song is added through the API with its rights confirmed

`POST /api/projects/{id}/songs/own` with `source`, `title`, optional `lyrics`, `instrumental`, `vocal_language`, `track_id` and `rights_confirmed`
SHALL add an own-song track to the project's `scenes.yaml` and start a run of only that track, answering `202` with `track_id`, `variant: 0` and
`run_id`. It SHALL answer `400` with reason `rights_confirmation_required` when `rights_confirmed` is not `true`, `422` for a project that is not a
music project or a source that is missing or not MP3/WAV, and `409` for a busy project or an existing `track_id`. Without `track_id` the id SHALL be
derived from the title and made unique. The track SHALL record when the rights were confirmed and the client that sent the request. The server SHALL
NOT confirm the rights for anyone.

#### Scenario: Added
- **WHEN** a client posts an uploaded `mi-cancion.mp3`, a title, pasted lyrics and `rights_confirmed: true`
- **THEN** the answer is `202`, the track is in `scenes.yaml` with the confirmation and its date, and when the run ends the song is listed as
  `{track_id}/0`

#### Scenario: Not confirmed
- **WHEN** the request has no `rights_confirmed`
- **THEN** the answer is `400` with reason `rights_confirmation_required` and nothing is written

#### Scenario: The id is taken
- **WHEN** `track_id` names an existing track
- **THEN** the answer is `409` and the project is unchanged

#### Scenario: The title gives the id
- **WHEN** no `track_id` is sent and the title is "Mi canción" while a track `mi-cancion` exists
- **THEN** the new track gets a different id derived from the title

### Requirement: An own song goes through the videoclip like a generated one

Once exported, an own song SHALL be found by every route that takes a song of the project (`{track}/{variant}`): chop and its edits, direction,
treatment, cast, prompts, the videoclip plan and assembly with the song as master, word timing and lip sync, with no step asking for a generation
field it does not have. Its pasted lyrics SHALL be the written lyrics of the song map; without lyrics and not instrumental, the lines SHALL come from
what is heard, as for any song.

#### Scenario: Chop an own song
- **WHEN** a client chops `{track_id}/0` of an own song
- **THEN** the pieces are made from the copied file, with its lyrics' line tags

#### Scenario: A videoclip with the song as master
- **WHEN** a videoclip is assembled from an own song
- **THEN** its sound is the own song, with the source's length and loudness

#### Scenario: Without lyrics
- **WHEN** an own song has no lyrics and is not instrumental, and its words are heard
- **THEN** the song map takes its lines from what was heard

### Requirement: Lists and recipes say a song is the person's own

The songs of a project and of `GET /api/library` SHALL carry `origin: "own"` for an own song and SHALL attribute no engine or model to it. The recipe
written in a picture or video made from an own song SHALL name the song by title, hash and length as a source the person must bring, and SHALL NOT
embed its audio; its lyrics SHALL follow the same metadata levels as a generated song's. Opening such a recipe on another installation SHALL list the
song as a missing source that cannot be downloaded.

#### Scenario: In the library
- **WHEN** the library lists an own song
- **THEN** it has `origin: "own"` and no synthesis model

#### Scenario: A recipe that names it
- **WHEN** a videoclip made from an own song is opened on an installation that does not have the song
- **THEN** the recipe lists the song (title, hash, length) as a source to bring, and nothing offers to download it
