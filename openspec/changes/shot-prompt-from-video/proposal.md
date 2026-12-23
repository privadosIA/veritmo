# Proposal

## Why

A shot prompt can be written from an idea (`assist-write-shot-prompt`) and turned into a dataset and a project. The owner (2026-12-21) wants the way
back: **upload a video, from anywhere, and get a timed shot prompt that describes it**, to remake a take with another subject or to learn how one he likes
is made. The pieces exist: describing a clip (the `describe_video` task, one scene or one per shot, local vision model or a saved remote provider with
consent), Whisper's words with their times, and the shot prompt reader that checks the result.

## What Changes

- **`POST /api/assist/shot-prompt/from-video`** (multipart: `video`, `language?`, `model?`, `provider?`, `speech_model?`) → the same answer as
  `POST /api/assist/shot-prompt` (`{text, blocks, seconds, model, warnings}`) plus `heard` (the lines Whisper heard with their times) and `frames_used`.
  It creates nothing and keeps nothing: the upload is read in a temporary folder and deleted when the answer leaves.
  1. **Cut**: the video (at most 120 s; longer is `400`) is cut into blocks at its shot changes (ffmpeg's scene detection), never shorter than 2 s; a
     video with no cut is cut every 7.5 s.
  2. **See**: a few frames of each block (first, middle, last) go to the vision model of the `describe_video` task, which says what happens in the block
     and, once for the whole video, the subject, the framing and camera, and the lighting and look.
  3. **Hear**: Whisper gives the words with their times; they become the spoken lines, each at its second. With no speech, the prompt has no lines.
     Music or no music goes into AUDIO from the audio's own level and Whisper's silence, as far as it can tell.
  4. **Write**: the text model of the `shot_prompt` task writes the prompt in the headings format from those notes (it writes nothing it was not given),
     checked by the reader with one retry, as the writer from an idea.
- **Who speaks is a guess**, and said so: a line is given to the subject when a face is on screen in its block and to an off-screen voice otherwise; a
  warning lists the lines it guessed, so the person corrects them in the text.
- **Local or paid, the person's choice**: the vision step follows the routing of `describe_video` and the writing step that of `shot_prompt`; `provider`
  replaces both for this call. A remote provider needs the consent it already needs, and the consent text says that **frames of the video** are sent.
- The guards of every assistant task (409 with a run in progress, the memory rule, the model's refusal). A server that has it lists
  `shot_prompt_from_video` in the `features`.

## Capabilities

### Modified Capabilities
- `prompt-assistant`: a timed shot prompt is written from a video.
