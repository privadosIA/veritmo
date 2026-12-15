# music-videoclip Specification

## Purpose
A song can be turned into a music video: it is cut into logical pieces at its sung lines, pauses and beats, each piece gets its own shot (a generated clip, kept consistent with the singer's cast), and the pieces are joined again over the song with optional karaoke subtitles. This capability is that flow: the cuts, the shots, the continuity of the character and the final montage.

## Requirements

### Requirement: A song can be exported as short black MP4 pieces that rebuild it

The program SHALL cut a song into logical pieces — automatically between a minimum and a maximum length chosen by the user (4 and 8 seconds by
default), one per sung line, one per section, or every fixed number of seconds — at sung lines, pauses and beats, SHALL let the user move, split,
join and delete cuts by hand, and write each piece as a numbered MP4 with a black picture and the piece's audio, a lossless WAV of each and a
`pieces.json` with their times, frames, sections and lines. The pieces SHALL cover the whole song with no gap and no overlap: the WAVs concatenated
SHALL be the song's audio to the sample. Every cut SHALL fall on a video frame boundary, so each piece is a whole number of frames. Lines of the
written lyrics that are not heard where the song map puts them SHALL be marked, and SHALL not be used to place cuts or karaoke until the user fixes
them.

#### Scenario: Chop a song
- **WHEN** `veritmo song chop` runs on a 3-minute song with a song map
- **THEN** it writes `001.mp4` … `NNN.mp4` with black frames, each 4 to 8 s long and starting at a sung line, a pause or a beat, and their WAVs concatenated equal the song

#### Scenario: A piece cut by hand
- **WHEN** the user splits piece 5 at 1.8 s and joins pieces 9 and 10
- **THEN** piece 5 becomes two pieces cut at the nearest word start or beat, 9 and 10 become one, the others keep their files, and the pieces still rebuild the song to the sample

#### Scenario: Pieces are whole frames
- **WHEN** a song is chopped at 25 fps
- **THEN** every cut sits on a 40 ms frame boundary, never more than 20 ms from where the cutting put it and never after the start of the word it
  precedes, each piece's video and audio last exactly its number of frames divided by 25, and `pieces.json` gives that number of frames

#### Scenario: Joining the pieces has no click
- **WHEN** Veritmo joins the pieces of a chopped song (preview or final assembly)
- **THEN** the joined audio is the song's own audio, lasting exactly the song, with no click at the joins

#### Scenario: Pieces for an editor
- **WHEN** the user chops a song with `--audio pcm`
- **THEN** the pieces are `NNN.mov` with uncompressed audio, and pasted one after another they play the song to the sample with no click

#### Scenario: Lyrics not sung as written
- **WHEN** the music model skipped two written lines and squeezed a chorus, so the free transcript of the voice does not find them where the song map
  put them
- **THEN** those lines are marked as not heard as written, the cuts in that stretch follow voice onsets and beats instead of the lines, the pieces
  there are marked doubtful with karaoke off by default, and the result names the lines and the two ways to fix them

#### Scenario: Limits chosen by the user
- **WHEN** the user asks for pieces of 3 to 5 seconds
- **THEN** every piece is between 3 and 5 seconds except where the song itself is shorter

### Requirement: Every piece has its image and video prompts

After an approved treatment of the whole video, the director SHALL write for each piece an image prompt, a video prompt, the camera, whether the
singer is on camera and a note of continuity with the piece before, from the lines sung in the piece and its section. Each prompt SHALL be editable
and rewritable alone, SHALL record who wrote it, and SHALL be exported in `pieces.json` and a readable `prompts.md` next to the pieces. Without a
model, the prompts SHALL come from a fallback that says so.

#### Scenario: Prompts for a chopped song
- **WHEN** the user approves the treatment of a song chopped into 24 pieces
- **THEN** each of the 24 pieces has an image prompt and a video prompt that refer to its own lines, and `prompts.md` lists them by file

#### Scenario: Prompts that vary
- **WHEN** the director writes the prompts of a 14-piece song
- **THEN** no more than half share a common ending of 8 words or more, no three pieces in a row have the same camera, every cast member of the
  treatment appears at least once, choruses differ from verses, and the treatment's style is appended once by Veritmo, not repeated by the model

#### Scenario: Section of a piece
- **WHEN** a piece carries the line "Los barcos regresan despacio", written under `[Verse 2]`
- **THEN** its section is Verse 2, whatever the song map's times say

#### Scenario: Repeated picture
- **WHEN** the director writes for piece 4 the same picture as for piece 3
- **THEN** piece 4 is asked again once naming piece 3, and only if it repeats again does the fallback write it, with no words of the music prompt
  and the piece's lines whole

#### Scenario: Rewrite one piece
- **WHEN** the user asks to rewrite the prompts of piece 7
- **THEN** only piece 7 changes, written with the treatment and pieces 6 and 8 in view

### Requirement: Shots follow what is sung

When the song has a song map with word times, the videoclip plan SHALL cut it into shots that start at sung lines (or at a pause inside a long
line, or on bars where nothing is sung), snapped to the nearest beat when that does not move a word, each no shorter than the minimum and no
longer than the longest clip of the chosen video model; each shot SHALL carry the lines sung inside it. Without a song map the plan SHALL keep
today's estimate and say that hearing the words would cut better.

#### Scenario: A line is not split across a cut
- **WHEN** a song with a song map is planned for Wan 2.2 (clips of about 5 s)
- **THEN** no shot starts in the middle of a word, no shot is longer than the user's maximum (a piece longer than the model's clip is split again for the model only), and each shot's lines are the ones sung in it

#### Scenario: No song map
- **WHEN** the song has no word times
- **THEN** the plan is made as today and says the words can be heard first for better cuts

### Requirement: The video has a cast with reference pictures

A videoclip plan with continuity `cast` or `continuous` SHALL have a cast of characters (and optionally places), each with a reference picture
generated or given by the user, approved before the shots are generated.

#### Scenario: Cast approval
- **WHEN** the user asks for a videoclip with continuity `cast`
- **THEN** the cast and its reference pictures are shown, and nothing else is generated until they are approved

### Requirement: Continuity is chosen and applied

The plan SHALL offer continuity `look`, `cast` or `continuous`. With `cast`, each shot's first picture SHALL be the cast's references redrawn in
the shot's scene. With `continuous`, inside a section each shot SHALL start from the last frame of the previous one, the section's shots SHALL be
made in order, and a chain SHALL restart from the cast picture at the next piece once it has 4 clips (a number the request can change), because each clip starts from one decoded frame and the colour and the face drift clip after clip (measured: 4-5 clips).

#### Scenario: Continuous section
- **WHEN** a section of four shots is made with continuity `continuous`
- **THEN** shots 2 to 4 start from the last frame of the shot before, and the estimate counts them one after another

#### Scenario: A long chain starts again
- **WHEN** a section chains more clips than the limit
- **THEN** the next piece starts again from its own picture (the cast's when it shows a member), no piece is cut in the middle, and the warnings say which piece restarted and why

### Requirement: Every shot is animated to its exact length

Each shot SHALL be animated from its first picture with the chosen video engine and trimmed to its exact length, never looped.

#### Scenario: Cut on the beat
- **WHEN** a 4.3 s shot is animated by a model that makes 5 s clips
- **THEN** the clip is trimmed to 4.3 s and the next cut lands on the planned beat

### Requirement: The clips can fill a music-motion piece

The plan SHALL be able to send its clips to the video track of a music-motion piece, one item per shot with its start and end, instead of a new
video project.

#### Scenario: Typography over the clips
- **WHEN** a videoclip is made with target a piece of the same song
- **THEN** the piece's video track holds one item per shot and its typography is rendered over them

### Requirement: Shots can be marked for a singer

A shot SHALL be marked `singer` when a singing cast member appears and a line is sung in it; the mark SHALL be stored and shown and SHALL NOT
change how the shot is made.

#### Scenario: Singer mark
- **WHEN** the cast has a singer and a shot shows them while a line is sung
- **THEN** the shot is marked `singer` and is made as any other shot

### Requirement: The lines of a piece can be corrected by hand

`POST /api/projects/{id}/songs/{track}/{variant}/chop/lines` SHALL change the lines of a piece of the song's chop with `{op, piece, line | after, text,
start?, end?}`: `edit` replaces the text of a line, `delete` takes out a line that was written and never sung, `add` puts in a line that was sung and is
not in the lyrics. It SHALL write only `pieces.json` and `lines.json`, answer `{folder, wrote, manifest}`, mark a corrected or added line `edited` and
`heard: yes`, leave the cuts and the other lines as they were, and answer `404` for a song not chopped, `409` while it is being chopped and `422` for a
piece or line that does not exist, an empty text or one over 300 letters, an `op` that is not one of the three or times outside the piece.

#### Scenario: A line that was never sung is deleted
- **WHEN** the owner deletes line 2 of a piece, marked `missing`
- **THEN** the piece has one line less, is no longer doubtful for it, `cut.not_heard` no longer lists it and the cuts and the piece's length are the same

#### Scenario: A line is sung differently
- **WHEN** the owner edits line 1 with the words really sung
- **THEN** the line has that text, its `start` and `end`, and its words share that time in proportion to their letters

#### Scenario: A line is added
- **WHEN** the owner adds a line after line 1 without times
- **THEN** it takes the gap between line 1 and the next, or is refused with `422` when that gap is under 0.3 s

### Requirement: Corrections last and reach the videoclip

A correction SHALL be kept with the chop: a cut moved by hand keeps it, a chop with `keep_edits` puts it back over the lines as heard (a deleted line
stays deleted) and a chop without it starts from the lines as heard. `chop/project` SHALL draw the corrected text as karaoke or subtitle.

#### Scenario: A new chop keeps the corrections
- **WHEN** the owner corrected a line and chops again with `keep_edits`
- **THEN** the corrected line is in its piece, and without `keep_edits` it is not

#### Scenario: A corrected piece is karaoke again
- **WHEN** the only doubtful line of a piece was corrected and the video is made with `lyrics: karaoke`
- **THEN** the piece is karaoke with the corrected text, and the warnings say its corrected words are lit at an even pace

### Requirement: A piece that shows a member is not a wide shot

The quality check SHALL report a piece that shows a member of the cast in a wide shot, and SHALL say so more strongly when that piece also asks for the person or the camera to turn or the person to look away; the report SHALL say why (the face will be too small for the models to keep) and ask for a medium shot or closer while keeping the person in the picture. A piece reported is written again once and, if it persists, marked in its `review`; the report SHALL NOT stop the plan. The prompt of the director SHALL NOT forbid wide shots of the cast (measured: it made the director take the cast out of pieces). The pieces written by the fallback SHALL give a member a medium shot where the variety plan would say wide.

#### Scenario: a wide shot with a member
- **WHEN** the director writes a wide shot that shows a member
- **THEN** the check reports that the face will be small and asks for a medium shot

#### Scenario: a wide shot with a turn
- **WHEN** that piece also asks for the person to turn
- **THEN** the report says that the turn will invent another face and asks for a medium or closer shot

#### Scenario: a piece with nobody from the cast
- **WHEN** a piece shows no member
- **THEN** its shot size is not reported
