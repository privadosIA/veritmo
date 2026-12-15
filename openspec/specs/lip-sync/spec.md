# lip-sync Specification

## Purpose
The optional, experimental re-sync of the mouth of the singer's shots to the voice of the song, with the service that does it and the warnings that go with every way of asking for it. It exists so that a person can try it knowing that the result is poor.

## Requirements

### Requirement: Lip sync is off unless asked for

No project, scene or request SHALL be lip-synced unless it says so. `chop/project` SHALL take `lipsync` (default `false`), and a scene of `scenes.yaml` SHALL take `lipsync` (default `false`). With the flag off, the project, its `scenes.yaml`, its cache keys and its run SHALL be exactly what they were before this capability.

#### Scenario: the default

- **WHEN** `chop/project` is called without `lipsync`
- **THEN** no scene has `lipsync`, the answer has no lip-sync warning, and the run never starts the service

#### Scenario: the request asks for it

- **WHEN** `chop/project` is called with `lipsync: true` and a generated shot has the singer on camera while a line is sung
- **THEN** that shot's scene has `lipsync: true` and the shots without the singer do not

#### Scenario: a scene by hand

- **WHEN** a scene of `scenes.yaml` sets `lipsync: true`
- **THEN** the run re-syncs that scene's clip with the song's voice at the scene's place in the song

### Requirement: The automatic mark only goes to shots where the face is big enough

`chop/project` with `lipsync: true` SHALL mark a shot only when the singer is on camera while a line is sung and the director wrote a `close` or `medium` shot size for its piece. A `wide` or `detail` shot SHALL NOT be marked, and a warning SHALL name its piece. A piece whose shot size is not written SHALL be marked, with a warning that its scale is not known. A scene that sets `lipsync: true` by hand SHALL NOT be restricted by shot size.

#### Scenario: a wide shot

- **WHEN** a piece has the singer on camera and a line sung, and its shot size is `wide`
- **THEN** its scenes are not marked and `warnings` names the piece

#### Scenario: no shot size

- **WHEN** a piece has the singer on camera and a line sung, and the director wrote no shot size
- **THEN** its scenes are marked and `warnings` says that its scale is not known

### Requirement: A clip whose face is too small or lost is left as it is

The service SHALL NOT redraw a clip whose face is under 100 px tall (from the highest to the lowest landmark) in most of the frames, nor a clip whose face is not found for more consecutive frames than the hold (`face_hold`, 12 by default). It SHALL return the clip as a copy of the input, answer `untouched: true` with the `reason`, and load no network. This SHALL apply also to scenes marked by hand, and the minimum SHALL be changeable (`min_face_height`; 0 turns the check off). The step SHALL keep the scene's clip and warn with the reason.

#### Scenario: a small face

- **WHEN** the face is under 100 px tall in most of the frames
- **THEN** the answer is `untouched: true` with a reason that says the size, the output is a copy of the input and the scene keeps its clip

#### Scenario: a face that goes away

- **WHEN** no face is found for more frames in a row than the hold
- **THEN** the answer is `untouched: true` with a reason that says which frames, and the scene keeps its clip

### Requirement: Every way of asking for it says it is experimental and poor

Wherever lip sync can be asked for or seen, it SHALL say that it is experimental and that its result is of poor quality, in the same words. This covers the `warnings` of the `chop/project` answer when `lipsync` is true, a warning in the run for each scene that is re-synced, the description of the field in the OpenAPI contract, the features list (`lipsync` with `experimental: true`), the service's card in Environment and the documentation.

#### Scenario: the answer warns

- **WHEN** `chop/project` is called with `lipsync: true`
- **THEN** `warnings` contains the lip-sync warning once, whatever the number of shots

#### Scenario: the features list

- **WHEN** a client reads the features
- **THEN** `lipsync` is listed with `experimental: true` and, when the service cannot be used, the reason

### Requirement: The step never makes a run fail

A shot that cannot be lip-synced SHALL keep the clip it had, and the run SHALL warn why and go on: the service stopped or not installed, a model file missing (named), demucs missing, a clip with no face, a card without the memory. The run SHALL NOT start the service by itself.

#### Scenario: the service is stopped

- **WHEN** a scene has `lipsync: true` and the service is not running
- **THEN** the scene's clip is the one it would have had without the flag, and the run says that the service must be started from Environment

#### Scenario: no face

- **WHEN** the clip has no face the service accepts
- **THEN** the scene keeps its clip, the warning says so, and the other scenes are lip-synced

### Requirement: The re-synced clip is cached and does not repeat work

The re-synced clip SHALL be kept under a key made of the scene's clip, the vocal stem's slice, the service's version and its options, so that a run that changes nothing about the scene does not re-sync it, and a change of the clip or of the voice does. The clip before the re-sync SHALL be kept so that turning the flag off gives it back without redrawing it.

#### Scenario: nothing changed

- **WHEN** a second run finds the same clip and the same voice
- **THEN** the service is not called

#### Scenario: the flag is turned off

- **WHEN** a scene that was re-synced has `lipsync` removed
- **THEN** the video uses the clip from before the re-sync and the clip phase is not redone

### Requirement: The service and its models are like the vision service

The MuseTalk service SHALL run apart from the server, be installed with `scripts/get-services.sh --only musetalk`, be started and stopped from Environment, and look for its model files in `models/musetalk`. While it is stopped or its files are missing, lip sync SHALL be listed unavailable with the reason and the rest of the server SHALL work as always. The models SHALL NOT be offered as a download; the card SHALL list the missing files and the command that makes them.

#### Scenario: models missing

- **WHEN** `unet.fp16.onnx` is not in `models/musetalk`
- **THEN** Environment says which file is missing and how to make it, and `lipsync` is unavailable

#### Scenario: a card with too little memory

- **WHEN** the free memory of the cards is under what the service needs (about 11 GB with the default precision)
- **THEN** lip sync says so and is unavailable; no other tool is affected

### Requirement: The service keeps the skin and the sharpness of the face

The service SHALL redraw only the mouth and the chin by default and match the colour of the pasted area to the clip's (`mask` `tight` or `full`, `skin_color` 0 to 1; the defaults are `tight` and 1), so that the face outside the mouth keeps the clip's pixels and tone. Veritmo SHALL NOT send either field: the defaults apply.

#### Scenario: A clip re-synced with the defaults
- **WHEN** a singer's shot is re-synced
- **THEN** outside the mouth its skin colour difference from the clip and its loss of sharpness are lower than with `mask: "full"` and `skin_color: 0`
