# shot-prompt-import Specification

## Purpose
Turns a timed shot prompt for one continuous take into a video dataset of linked clips, which becomes a project through the normal import preview and confirmation. The video model speaks the lines by default, and off-screen lines can instead be mixed in with a Chatbox voice.

## Requirements

### Requirement: A timed shot prompt is imported as a chained video project

The server SHALL convert a timed shot prompt (headings in Spanish or English, its JSON form or free text) into a video dataset in the tuple shape of the
import: one entry per clip of its sequence, cut between lines, with framing, lighting and look in every entry, the restrictions as the negative line,
keyframes by default (every clip's first picture from the subject, ending on the next clip's first picture; they need the picture of the subject and an
editing model, and without them the clips are chained, with a warning) and the total length of the prompt. The
conversion SHALL create nothing; the dataset SHALL become a project only through the dataset import's preview and confirmation.

#### Scenario: The owner's casting test
- **WHEN** the 30 s prompt with four blocks of 7.5 s is converted
- **THEN** the answer has one entry per clip of up to 5 s with its estimated timeline, no line crossing a join, and no music

#### Scenario: Language mismatch
- **WHEN** the sequence says «Fuiste tú» and the acting rules say the line is always "It was you."
- **THEN** the answer warns of the mismatch and the entries use "It was you."

#### Scenario: Same project as before
- **WHEN** the owner's prompt is converted and its dataset is previewed and confirmed
- **THEN** the project's `scenes.yaml` is the one the direct import made (`casting-keyframes`)

### Requirement: The video model speaks by default

The imported scenes SHALL have every line said by the video model, the off-screen one and the subject's, with the audio description of the prompt in the
scene's prompt. Piper SHALL NOT be used for these lines.

#### Scenario: Default import
- **WHEN** the casting test is confirmed with no option
- **THEN** the project has `model_audio` and `model_audio_speech` on with LTX 2.3, and no Piper voice is named in it

### Requirement: Off-screen lines are mixed over a scene's own audio

A scene SHALL be able to carry off-screen lines, each spoken by a chatbox voice at a time inside the scene and with an optional effect (`radio`, `phone`,
`megaphone`), mixed over the clip's own audio without replacing it. A line that starts outside a scene of a set length SHALL be refused with the project; a line that
would end after the scene SHALL stop the run when it is spoken, which is when its length is known.

#### Scenario: Radio voice over the model's speech
- **WHEN** a scene has the model speaking and an off-screen line with `effect: radio` at 0 s
- **THEN** the scene's audio has the radio-textured line at the start and the subject's own speech after it

#### Scenario: Too long
- **WHEN** an off-screen line starts at 7 s and lasts 1.2 s in a scene of 7.5 s
- **THEN** the run stops with an error naming the scene and the line

#### Scenario: A line is never cut by a join
- **WHEN** a block of 7.5 s has a line of about 2 s starting at 4.2 s
- **THEN** the first clip ends at 4.2 s instead of at 5 s, so the whole line is in the second clip
