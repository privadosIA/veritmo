# Spec Delta

## Purpose

Lets a client show a song as separate parts, as a stem player does, and edit them: split a song, ask for the parts of a new song, read them, change one
with a prompt, add one, remove one and mix them. The server owns the tracks, the mix and the sources, so no client assembles them.

## ADDED Requirements

### Requirement: A song can be split into parts

`POST /api/projects/{id}/songs/{track}/parts` with `{parts, variant?}` SHALL add one `extract` track for each requested part, with the song as its
source, and the parts mix of that song (one clip per part, volume 1), start one run for them and answer `202` with the run. `parts` SHALL be names
of the parts the engine takes. `variant` is 0-based as in the other routes of a song and defaults to the song's best take. It SHALL work on any song
of a music project: any engine, and the songs the person brought. A part that is already there SHALL be skipped; when all of them are, the route SHALL
answer `200` with the parts and start no run. The model check of `extract` SHALL apply: with the turbo model the route SHALL answer `422` naming the
SFT model to install.

#### Scenario: Split into two parts
- **WHEN** a client posts `{parts: ["drums", "bass"]}` for a song of a music project
- **THEN** the answer is `202` with the run, the project has the tracks `<song>-drums` and `<song>-bass` and the mix `<song>-parts` with a clip for each,
  and the run makes the two parts

#### Scenario: A part that already exists
- **WHEN** the song has `drums` and a client posts `{parts: ["drums", "bass"]}`
- **THEN** only `bass` is added and run, and the drums keep their audio and their takes

#### Scenario: Every part is there
- **WHEN** a client posts only parts the song already has
- **THEN** the answer is `200` with the parts and no run is started

#### Scenario: Another take of the song
- **WHEN** the song has parts of take 0 and a client posts parts with `variant: 1`
- **THEN** the answer is `409` saying the parts are of take 0 and naming how to start again (remove the parts, or keep one take of the song)

#### Scenario: Turbo model
- **WHEN** the project's synthesis model is a turbo one
- **THEN** the answer is `422`, nothing is written to the project and the message names the SFT model to install

#### Scenario: A song that is not a song
- **WHEN** the track is a part, or does not exist, or the project is not a music project
- **THEN** the answer is `404` for the track that does not exist and `422` for the others, and nothing is written

### Requirement: A new song can ask for its parts

A track MAY carry `song_parts: [...]`, names of parts the engine takes. A run that makes the song SHALL then make its parts, after the song and in the
same run; the parts tracks and the parts mix SHALL be written to the project's definition when the run is launched, as the split route would have
written them. A track that reads a song made in the same run SHALL wait for it; if the song fails, the track SHALL fail saying the song did not finish.
The run events SHALL show the phases of the song and, after them, those of each part, under the part's own track id.

#### Scenario: Song and parts in one run
- **WHEN** a project has a track with `song_parts: [drums, bass]` and a run is launched for it
- **THEN** the song is made first, then `<song>-drums` and `<song>-bass`, in one run whose events show the phases of the three tracks in that order

#### Scenario: Two cards
- **WHEN** the machine runs the project on two GPUs
- **THEN** a part never starts before its song is exported, and the other card takes other work meanwhile

#### Scenario: The song fails
- **WHEN** the song fails
- **THEN** each part fails with a message saying the song did not finish, and no part reads a song that is not there

#### Scenario: Not a part list
- **WHEN** `song_parts` names something the engine does not take, or repeats a name, or sits on a track that is itself a part
- **THEN** the configuration is refused naming the track and the field

### Requirement: Each action is one run

Splitting a song, making a song that asks for its parts, changing a part and adding a part SHALL each be one run: one `202` answer with one run id, in
which every track it needs is made in order and the parts mix is rendered, so that a client shows the result when that one run is done. The events of the
run SHALL show the phases of every part under its own track id (for a change or an add, those of the `add` and then those of the extract). Each part SHALL be its own track in the run, so a client can follow it by its id.

#### Scenario: Split into five parts
- **WHEN** a client splits a song into five parts
- **THEN** one run is started, its events show the phases of five tracks, and when it ends the five parts and the parts mix are ready

#### Scenario: The mix comes with the run
- **WHEN** a split run ends
- **THEN** the parts mix has been rendered by that same run and no further request is needed to hear it

### Requirement: The time of a run is estimated before it starts

`GET /api/projects/{id}/songs/{track}/parts/estimate` with `action` (`split`, `change` or `add`) and `parts` SHALL answer, without writing anything, the estimated
`seconds` of the run, the seconds of each part, the `device` it would use (`gpu`, `gpu-small` or `cpu`), the card's VRAM, where the figure comes from (`history`,
`table` or `mixed`) and whether it was measured on a machine like this one, and `notices`. Every `202` of the actions SHALL carry the same `estimate`. For a song that
asks for its parts and is not made yet, the estimate SHALL include the song. On CPU, or on a small card where the model has to be offloaded, `notices` SHALL
carry a plain warning that the run will be slow; the actions SHALL still be accepted. A client asks for fewer parts by asking again with a shorter list.

#### Scenario: Estimate before splitting
- **WHEN** a client asks for the estimate of splitting a song into five parts
- **THEN** the answer has the total and per-part seconds, the device and where the figure comes from, and the project is not changed

#### Scenario: Fewer parts
- **WHEN** the client asks again with two of the five parts
- **THEN** the total is lower and the per-part figures are the same

#### Scenario: CPU only
- **WHEN** the machine has no usable card
- **THEN** the estimate says `device: cpu` with a notice that it will be slow, and splitting the song is still accepted with `202`

#### Scenario: The estimate rides with the run
- **WHEN** a client splits a song
- **THEN** the `202` answer carries the estimate the route would have given for those parts

### Requirement: The parts of a song can be read

`GET /api/projects/{id}/songs/{track}/parts` SHALL answer, for each part of the song, its name, its state (`pending`, `running`, `ready`, `failed` or
`stale`), the URL of its audio, its current take, its takes and, when it failed, the reason; the id of the parts mix with its URL; and the volume,
mute and solo of each part. A part is `stale` when the audio it was made from changed since. The reason of a failure SHALL be the one the last run
that named the part reported. A song with no parts SHALL answer an empty list and no mix.

#### Scenario: Read after a split
- **WHEN** a client reads the parts of a song whose split run finished
- **THEN** each part is `ready` with an audio URL, one take, volume 1, no mute and no solo, and the answer names the parts mix

#### Scenario: A part that failed
- **WHEN** the run could not make one of the parts
- **THEN** that part is `failed` with the reason the run gave and the others keep their own state

#### Scenario: The song was made again
- **WHEN** the take of the song a part was extracted from is made again with other audio
- **THEN** the part is `stale`

### Requirement: A part can be changed with a prompt

`POST /api/projects/{id}/songs/{track}/parts/{part}/change` with `{prompt, seed?}` SHALL make a new take of the part and answer `202` with the run. The
source SHALL be built by the server: the other parts of the song mixed (the song itself when there are no other parts), and the part SHALL be made by
an `add` track of the part with that source and the prompt. The engine's `add` output holds the whole song with the new part in it, so the server SHALL make an `extract` of the part on that output, in the
same run, and the take SHALL be the extracted audio; the `add` output SHALL be kept as an intermediate file and SHALL NOT be listed as a part or as a take.
The previous takes SHALL stay and the new take SHALL be the current one. It SHALL always use ACE-Step and the model check of `extract`.

#### Scenario: Change the drums
- **WHEN** a client posts `{prompt: "a slow brush kit"}` for the drums of a song with drums, bass and vocals
- **THEN** one run makes an `add` on the mix of the bass and the vocals and then an extract of the drums from its output (both phases in the run events), the drums gain a second take, the extracted audio, which is their current take, and the first take is still there; the `add` output is not listed among the parts or the takes

#### Scenario: Same seed, same take
- **WHEN** the same change is posted twice with the same `seed`
- **THEN** the second run reuses the take the first made and makes nothing again

#### Scenario: An unknown part
- **WHEN** the song has no such part, or the part is not one of the engine's
- **THEN** the answer is `404` or `400` and nothing is written

#### Scenario: A run is active
- **WHEN** the project has an active or queued run
- **THEN** the answer is `409` naming the run

### Requirement: A part can be added

`POST /api/projects/{id}/songs/{track}/parts` with `{part, prompt}` and no `parts` list SHALL add a part the song does not have, following the path of a
change: the source is the parts the song has mixed (the song itself when it has none), and the new part joins the parts mix. With `{parts: [...],
prompt}` for several new parts, the server SHALL make them with one `complete` track and take each part from its output by an `extract`; one new part SHALL use `add`, not `complete`. A part the
song already has SHALL be refused: it is changed, not added.

#### Scenario: Add a part
- **WHEN** a client posts `{part: "strings", prompt: "slow strings"}` for a song with drums and bass
- **THEN** a run is started and, when it ends, the song has a `strings` part in its parts mix

#### Scenario: Add several
- **WHEN** a client posts `{parts: ["strings", "brass"], prompt: "..."}`
- **THEN** one `complete` track is made and each part is extracted from its output

#### Scenario: A part that is already there
- **WHEN** a client asks to add `drums` to a song that has them
- **THEN** the answer is `409` saying to use the change route

### Requirement: A part can be removed

`DELETE /api/projects/{id}/songs/{track}/parts/{part}` SHALL take the part out of the parts mix and out of the song's parts list. Its audio SHALL stay as
a take until it is deleted with the routes that delete a song's take. The part SHALL no longer be listed as a part of the mix, and a later run SHALL not
make it again.

#### Scenario: Remove the bass
- **WHEN** a client removes the bass
- **THEN** the parts mix has no bass clip, the next read lists no bass among the parts and the bass audio files are still there

#### Scenario: Remove, then split again
- **WHEN** the bass was removed and a client splits the song asking for the bass
- **THEN** the bass joins the mix again with the take it had, and no run is started if that take is current

#### Scenario: Remove a part that is not there
- **WHEN** a client removes a part the song does not have
- **THEN** the answer is `404`

### Requirement: The parts can be mixed

`PATCH /api/projects/{id}/songs/{track}/parts/mix` with an object keyed by part, each with `volume`, `mute` and `solo`, all optional, SHALL write them
to the clips of the parts mix and answer the new state. `volume` is the clip's gain, 0 to 2. When any clip of a mix has `solo`, the clips of that mix
without it SHALL be left out of the mix's sound; a mix with no solo clip SHALL render exactly as before, with the same cache key. The stems zip of the
parts mix SHALL give one WAV per part that is not muted, whatever the solo, and be the download of all parts.

#### Scenario: Solo the vocals
- **WHEN** a client sets `solo: true` for the vocals
- **THEN** the parts mix sounds only the vocals, and its stems zip still has every part that is not muted

#### Scenario: Volume out of range
- **WHEN** a client sets a `volume` of 3
- **THEN** the answer is `400` and the mix is not changed

#### Scenario: No solo, same bytes
- **WHEN** no clip of a mix has `solo`
- **THEN** the mix renders to the same bytes and has the same cache key as before this requirement

### Requirement: The takes of a part can be chosen and kept

`PUT /api/projects/{id}/songs/{track}/parts/{part}/current` with `{take}` SHALL make that take the one the part plays in the parts mix.
`POST .../parts/{part}/takes/{take}/keep` with `{confirm: true}` SHALL make it current and delete the other takes of the part, with the rules that
keeping a take of a song has: `400` without the confirmation, `409` while the project runs, `404` for a take that was never made, and the mixes
touched in the answer. A change SHALL move the current take to the new take.

#### Scenario: Back to the first take
- **WHEN** a client sets the first take as current after a change made a second one
- **THEN** the parts mix plays the first take and the second stays

#### Scenario: Keep one take
- **WHEN** a client keeps the second take with `confirm: true`
- **THEN** the other takes of the part are deleted, the parts mix plays the second and the answer lists the mixes touched

#### Scenario: No confirmation
- **WHEN** a client keeps a take without `confirm`
- **THEN** the answer is `400` and nothing is deleted

### Requirement: The contract and the notes are honest

`openapi.yaml` SHALL describe every route, field, state and error above, and the tests that keep the contract true against the handlers SHALL cover
them. The API documentation SHALL say that parts are regenerated by the engine and not cut from the song, that their sum is not the song, that there
is no residual part, and that change and add always use ACE-Step. Tests SHALL use the fake engine and never start the real system.

#### Scenario: The contract names the routes
- **WHEN** the contract tests run
- **THEN** every route of this capability is in `openapi.yaml` and the answers of the handlers match it

#### Scenario: The notes are in the docs
- **WHEN** the API documentation is read
- **THEN** it carries the four notes about regenerated parts, the sum, the residual part and the engine
