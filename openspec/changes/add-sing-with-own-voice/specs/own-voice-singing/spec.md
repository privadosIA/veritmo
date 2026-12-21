# Spec Delta

## Purpose

Lets a person hear a song made with Veritmo sung with their own voice: the `vocals` part of the song is converted with the voice of the person (a short
recording, or a voice model trained on them) by the engine they chose, and kept as a new take of that part. The person confirms the voice is theirs or
used with consent; the server never does it for them.

## ADDED Requirements

### Requirement: The vocals part can be converted to the person's voice as a new take

`POST /api/projects/{id}/songs/{track}/parts/vocals/voice` with `{engine, reference | voice, voice_confirmed, seed?, client?}` SHALL start one run that
converts the current take of the `vocals` part of the song with the voice named by `reference` (a recording of the project's sources, for the engines that
work from a recording) or by `voice` (a voice model the person made, for the engines that work from one), and answer `202` with the run. The result SHALL be a
new take of the `vocals` part under the rules the takes of a part already have: the previous takes stay, the new one is the current take only when the
person asks for it (`PUT .../parts/vocals/current`), and a take can be kept. The route SHALL work only on the `vocals` part and only when that part exists
and has audio; for any other part it SHALL answer `422` naming `vocals`, and when the song has no `vocals` part with audio it SHALL answer `409` saying
the part has to be split or made first.

#### Scenario: Convert the vocals
- **WHEN** a client posts `{engine: "vevo2", reference: "my-voice.wav", voice_confirmed: true}` for a song whose `vocals` part has a take
- **THEN** the answer is `202` with the run, the run makes a new take of `vocals`, the old take is still listed and the parts mix still plays the take
  that was current before

#### Scenario: Another part
- **WHEN** a client posts the same body to `.../parts/drums/voice`
- **THEN** the answer is `422` and the message says only the `vocals` part can be sung with a voice

#### Scenario: The song has no vocals part yet
- **WHEN** the song was never split and has no `vocals` part with audio
- **THEN** the answer is `409` and the message says to split the song into its parts (or ask for `vocals`) first

#### Scenario: Same recording and seed
- **WHEN** the same recording, seed and source take are sent again
- **THEN** the run reuses the take it already made and converts nothing again

### Requirement: The person chooses the engine among the ones they have installed

`engine` SHALL name an engine the person has installed and that is available (`vevo2`, whose voice is a recording, or `rvc`, whose voice is a voice model
of the person). It SHALL be required: the server SHALL NOT pick one for the person, SHALL NOT default to an engine with a non-commercial licence, and
`GET .../parts` SHALL list the engines that can run now, each with its licence terms, what voice it takes and why an unavailable one is unavailable. An
engine that is not installed SHALL be refused with `409` naming the install; one that was not named SHALL be refused with `422` listing the choices.
The voice field of the other kind (a `reference` for `rvc`, a `voice` for `vevo2`) SHALL be refused with `422`.

#### Scenario: Two engines installed
- **WHEN** both engines are installed and a client reads `GET .../parts`
- **THEN** the answer lists both with their licence terms and the kind of voice each takes, and none is marked as chosen

#### Scenario: No engine named
- **WHEN** the body has no `engine`
- **THEN** the answer is `422` listing the installed engines, and nothing runs

#### Scenario: An engine that is not installed
- **WHEN** a client names `rvc` on a machine without it
- **THEN** the answer is `409` saying what to install, and `vevo2` keeps working if it is installed

#### Scenario: The wrong kind of voice
- **WHEN** a client sends `engine: "rvc"` with a `reference`
- **THEN** the answer is `422` saying `rvc` takes a voice model named by `voice`

### Requirement: A voice model of the person is theirs, stays on this machine and is never returned

For an engine that works from a voice model, `voice` SHALL name a model in the voices folder of this machine (the models the person brought or made),
SHALL be refused with `422` when it is not there or is not a model of that engine, and SHALL NOT be returned, listed with its contents, copied out of the
machine or exported in a project package (a package carries the name only; importing it shows the voice as missing). `GET` of the voices SHALL list names
only. The model SHALL NOT be shared between people: Veritmo ships none.

#### Scenario: Unknown model
- **WHEN** a client names a `voice` that is not in the voices folder
- **THEN** the answer is `422` naming the folder's voices and nothing runs

#### Scenario: Exporting the project
- **WHEN** a project that used a voice model is exported
- **THEN** the package carries the model's name and not the model

### Requirement: The person confirms the voice and it is never defaulted

The request SHALL carry `voice_confirmed`, the person's statement that the voice (the recording, or the voice model) is theirs or that they may use it. It SHALL be read as it
came: only the JSON value `true` confirms; a text `"true"`, a number, `false` or a missing field SHALL be refused with `422` and a message that the server
never confirms it for anyone. The server SHALL record the confirmation with its time (UTC) and the label of the client on the take it makes. A client
SHALL NOT be able to turn the confirmation on by default through a setting, a project field or an earlier request.

#### Scenario: Missing or not a boolean true
- **WHEN** the body has no `voice_confirmed`, or has `"true"`, `1` or `false`
- **THEN** the answer is `422`, no run starts and nothing is written to the project

#### Scenario: The confirmation is on the take
- **WHEN** a conversion with `voice_confirmed: true` and `client: "phone"` finishes
- **THEN** the take lists that the voice was confirmed, when, and by which client, so a person reading the project can see it

#### Scenario: A second conversion asks again
- **WHEN** the person converts the same song again with the same voice
- **THEN** the request still needs its own `voice_confirmed: true`

### Requirement: A recording is checked, kept in the sources and never returned

For an engine that works from a recording, `reference` SHALL name an audio file of the project's sources (not a path) that is between 10 and 30 seconds long once decoded; one outside that range
SHALL be refused with `422` giving its length and the range. The recording SHALL stay in the project's sources, SHALL NOT be copied outside the
project, SHALL NOT be returned by any listing of the song's parts, and SHALL NOT be sent to any address other than the service on this machine.

#### Scenario: Too short or too long
- **WHEN** the recording lasts 6 seconds, or 45 seconds
- **THEN** the answer is `422` with the length and the range of 10 to 30 seconds, and nothing runs

#### Scenario: A path instead of a name
- **WHEN** `reference` is `../other/voice.wav`
- **THEN** the answer is `422` saying it must be the name of a file of the project's sources

#### Scenario: Reading the parts
- **WHEN** a client reads `GET .../songs/{track}/parts` after a conversion
- **THEN** the `vocals` part lists the take with the name of the recording as a label, never its audio or its address

### Requirement: The take says that it was converted and how

A take made by the conversion SHALL be marked as a converted voice (so a client can say so to whoever listens), SHALL record the recording's name and its
hash (or the voice model's name and hash), the take it came from, the engine that made it (`vevo2` or `rvc`), whether it ran as a `port` or as a `container`,
and the seed, and SHALL be listed with the other takes of the part in the
order they were made. Converting a take SHALL NOT change the other parts or the song's own takes.

#### Scenario: The take is marked
- **WHEN** a client reads the parts after a conversion
- **THEN** the new take of `vocals` says it is a converted voice, with the recording or the voice, the source take, the engine and the seed

#### Scenario: Choosing between them
- **WHEN** the person sets the new take as the current one
- **THEN** the parts mix plays it in the place of the old one, and setting the old one back plays the old one again

### Requirement: The feature is available only when its pieces are

An engine SHALL be offered (and the route SHALL run it) only when its files are on the machine (for Vevo2, downloaded with the person's licence
acceptance; for RVC, its base files and the voice model of the person), the way it runs (the port or the container) is running or can be started, and the
machine has room for it. Otherwise the route SHALL answer `503` (not running) or
`409` (not installed, or the licence not accepted) with the reason and what the person has to do, and `GET .../parts` SHALL say that the engine is
unavailable and why. Nothing SHALL be refused for being slow: before the run starts the answer carries an estimated time from the measures, and on a card
with little memory it says so.

#### Scenario: Weights not downloaded
- **WHEN** the weights of the engine named are not on the machine
- **THEN** the route answers `409` naming what is missing and the download that makes it, and every other route of the song works as before

#### Scenario: Service stopped
- **WHEN** the weights are there and accepted but the service is not running
- **THEN** the answer is `503 not_running` saying to start it from the Environment screen; the run does not start it behind the person's back

#### Scenario: The estimate
- **WHEN** the run is accepted
- **THEN** the `202` carries the estimated seconds for this song length on this card and the engine, from the measures in the design

### Requirement: The port and the container answer the same way

Each engine SHALL run behind one contract in one of two ways: the port (a service of this server written in .NET) or the reference code in a container the
person chose to use. The choice SHALL be a setting of the person for each engine; the server SHALL NOT fall back from one to the other without saying so. Both SHALL read only the files of the project's sources and write only a take, and both SHALL run only on this machine.

#### Scenario: The container is chosen
- **WHEN** the setting says container and its image and weights are present
- **THEN** the same request makes the same kind of take, and the take says its engine is `container`

#### Scenario: The chosen engine is missing
- **WHEN** the setting says port but only the container is installed
- **THEN** the route answers with the reason and offers nothing silently different

### Requirement: Each engine's licence is said where the engine appears

Every engine SHALL carry its licence terms in the catalog (name, link, whether commercial use is allowed, one line). For an engine whose licence allows
non-commercial use only (Vevo2), a plain notice SHALL say so, and that the person is responsible for the voice they use and for what they make, before its
download, beside the action in `GET .../parts`, in the OpenAPI contract and in `docs/MUSIC_MODE.md` (both languages). An engine whose licences carry no such
condition (RVC, as the study reads them) SHALL show its own licence terms and no extra notice. The server SHALL NOT decide for the person whether a song
may be sold.

#### Scenario: Vevo2 beside the action
- **WHEN** Vevo2 is available and a client reads the parts of a song
- **THEN** its entry carries the "non-commercial use only" notice for the client to show beside the choice

#### Scenario: RVC beside the action
- **WHEN** RVC is available
- **THEN** its entry carries its licence terms and no non-commercial notice
