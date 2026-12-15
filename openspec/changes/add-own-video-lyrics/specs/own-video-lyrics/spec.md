## ADDED Requirements

### Requirement: An own video becomes a lyric video in one request

`POST /api/projects/{id}/songs/own-video` SHALL take a video kept in the project's sources (`clip`), with `title`, optional `lyrics`, `instrumental`,
`vocal_language`, `verse_style` (`plain`, `highlight` or `karaoke`), `preset`, `scrim` (0 to 0.8, default 0.15), `transcribe` (default true),
`track_id` and `rights_confirmed`. It SHALL extract the video's audio, add it as an own song linked to the video, and make a music-motion piece over
the video. It SHALL answer `202` with `track_id`, `piece_id` and `run_id`.

#### Scenario: Made
- **WHEN** a client posts a kept `mi-video.mp4` with a title, pasted lyrics, `verse_style: "karaoke"` and `rights_confirmed: true`
- **THEN** the answer is `202`, the project has an own-song track linked to the video, and a music-motion piece exists over the video with karaoke

### Requirement: The request is refused before anything is written

The route SHALL answer:
- `400` with reason `rights_confirmation_required` when `rights_confirmed` is not `true`;
- `422` for a project that is not a music project, a `clip` that is not a kept video, a video with no audio stream, or a `verse_style` or `scrim`
  out of range;
- `409` for a busy project or an existing `track_id`.

A refused request SHALL write nothing. When a later step fails, the route SHALL remove what it had added (the WAV, the track, the piece) and say which
step failed.

#### Scenario: Without the confirmation
- **WHEN** the request has no `rights_confirmed`
- **THEN** the answer is `400` with reason `rights_confirmation_required` and nothing is written

#### Scenario: A silent video
- **WHEN** the video has no audio stream
- **THEN** the answer is `422` saying it has no sound to time, and nothing is written

#### Scenario: A step fails
- **WHEN** the piece cannot be made after the track was added
- **THEN** the track and the extracted WAV are removed and the answer names the step that failed

### Requirement: The audio is the video's, extracted losslessly

The route SHALL decode the video's first audio stream to a WAV source of the project, keeping the stream's sample rate and channels, and SHALL use
it as the own song of the track. The track SHALL record `own_video` naming the clip. A source that already has that name SHALL NOT be overwritten:
the WAV SHALL get a numbered name.

#### Scenario: The song is the video's sound
- **WHEN** the route runs on a video with 48 kHz stereo audio
- **THEN** the track's own song is a 48 kHz stereo WAV whose samples are the decoded audio of the video

#### Scenario: The name is taken
- **WHEN** `sources/mi-video.wav` already exists
- **THEN** the extracted audio is kept under another name and the existing file is unchanged

### Requirement: The piece follows the video's picture

The piece SHALL take the video's width, height and frame rate when music-motion accepts them, portrait videos included. Otherwise it SHALL take the
closest accepted size with the same aspect, no larger than the video, and the style's frame-rate limit. The video SHALL be scaled, never cropped or
stretched. A video with a variable frame rate SHALL be normalised to a constant one when it is kept in the piece.

#### Scenario: A phone video
- **WHEN** the video is 1080x1920 at 30 fps
- **THEN** the piece is portrait with that aspect, and the video fills it without crop or bars

#### Scenario: A variable frame rate
- **WHEN** the video has a variable frame rate
- **THEN** the copy kept in the piece has a constant frame rate, and the words keep their time over the whole video

### Requirement: The video is one locked item from second 0

The script of the piece SHALL have one track item, made by the route, holding the video from second 0 of the song with `clip_start` 0 and speed 1,
ending at the shorter of the video and the song, and marked locked. It SHALL also have pieces that show the lyric over it, in the chosen
`verse_style`.

#### Scenario: The item and the words
- **WHEN** the piece is made
- **THEN** its track has the locked item from 0 to the end at speed 1, and its pieces draw the lyric over it in the chosen style

### Requirement: The locked item cannot be moved

A script that changes the locked item's `clip`, `start`, `clip_start` or `clip_speed`, removes it, lengthens its `end` past the song, or overlaps it
with another item SHALL be refused with `422` naming the item. Its `scrim` MAY change and its `end` MAY be shortened. Proposals SHALL keep it as it is.

#### Scenario: Moving it
- **WHEN** a script sets the locked item's `start` to 2
- **THEN** `PUT .../script` is `422` naming the item, and the stored script is unchanged

#### Scenario: A proposal
- **WHEN** a new script is proposed for the piece
- **THEN** the locked item is unchanged and the proposed pieces over it use parts marked `over_video`

### Requirement: The render keeps the video's own sound

A piece whose song is an own song with `own_video` SHALL be rendered with the video's original audio stream as its sound. The stream SHALL be copied
without re-encoding when the output container accepts its codec. Otherwise it SHALL be encoded once at high quality, and the render's notes SHALL say
so. The rendered video SHALL end where the song ends. Every other piece SHALL render exactly as before.

#### Scenario: Same sound
- **WHEN** a lyric video is rendered from a video whose audio is AAC
- **THEN** the rendered file's audio stream is the same AAC stream (same packets), and its length is the song's

#### Scenario: Words on time
- **WHEN** the word timing says a word starts at 12.40 s and the video is rendered with karaoke
- **THEN** that word is lit from the frame that holds 12.40 s

#### Scenario: Other pieces
- **WHEN** a piece whose song is generated is rendered
- **THEN** its sound is the song, as before this change

### Requirement: Lists and recipes say the video is the person's own

The song of a lyric video SHALL be `origin: "own"`, and its track SHALL record the rights confirmation with its date and client. The recipe of the
rendered video SHALL name the video (title, hash, length) and the own song as sources to bring, and SHALL embed neither.

#### Scenario: The recipe on another installation
- **WHEN** a rendered lyric video is opened on an installation that has neither the video nor the song
- **THEN** the recipe lists both as sources to bring, and nothing offers to download them
