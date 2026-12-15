# Request for the dashboards: the videoclip of a chopped song

> **For the dashboard side.** Server side: OpenSpec change `improve-videoclip-shots` (sections 4 and 5.1). The contract is in `internal/server/openapi.yaml` (`/api/projects/{id}/songs/{track}/{variant}/chop`, `.../chop/project`, `/api/music-motion/pieces/{id}/video/from-project`, `/api/projects/{id}/cache/clean`, `/api/cache/clean`, `ProjectSummary`). Everything below is built and tested on the server, the cast step and the continuity choice (sections 2 and 3 of the change) included.

The videoclip is made in three steps the person can follow: chop the song into pieces, choose what each piece shows, render. The screens below only need the fields the server already answers.

## 1. The chop: what to do with a silent end

`POST .../chop` takes a new `tail`: `trim` (the default) or `outro`.

| What | Where |
|---|---|
| A choice **Silent end of the song: leave it out / keep it as a last piece** (only worth showing once the song has one) | `tail` in the chop request: `trim` / `outro` |
| What was found | `manifest.cut.silence`: `{tail_seconds?, tail_from_sample?, trimmed?, head_seconds?, song_samples, threshold_db}`; `cut.notes` says it in words (show them as they are) |
| The length of the song | with `trimmed: true` the manifest's `seconds` and `samples` are those of the **sound**; `silence.song_samples` is the whole file. Show the sound's length as the length of the video |
| The outro | a piece with `outro: true` (and `section: "outro"`): no lines, no words. Draw it apart in the piece list ("Outro, silence") |

A silent **start** is only reported (`head_seconds`): show it as a note, there is nothing to choose.

## 2. What each piece shows

`POST .../chop/project` takes `pieces: {"<n>": {kind, lyrics?, clip?, clip_start?, clip_audio?}}`.

- **Kinds**: `generated` (the default), `picture`, `clip`, `motion` and now `black`. An `outro` piece is `black` unless the person picks another kind; offer `black` only for it.
- **Lyrics** per piece: `none`, `subtitle`, `karaoke`. A `motion` piece that shows its lines comes with `none` by default (the typography already shows them): preselect `none` for it and say why in a tooltip. The answer's `pieces[].lyrics` is what was applied.
- **A clip of the person's** (`kind: clip`): `clip_audio: true` keeps the sound of the clip under the song (−18 dB); by default the clip's sound is dropped and the song is the only sound. A checkbox **Keep the clip's sound** on that kind only (`422` on another).
- **A `picture` longer than 4 s** is animated (when the base project has an animation engine) or cut into shots of at most 4 s; the answer's `warnings` says which. Show `warnings` under the piece list as they come, and note on the `picture` kind that it holds a still for 4 s at most.
- **A piece with no lines** never writes words of its own or the name of its section (at most the song's title, on the first or the last piece): nothing to configure.

The dry run (`dry_run: true`) answers the same checks as the creation: use it to enable the button **Make the project** only when it says `200`.

## 3. The shot list

The answer of `chop/project` carries `shots: [{scene, piece, start, end, singer?}]`: the clips of the generated pieces at their place in the song (seconds). Show them as a list under each piece: the clip, its start and end, and a mark when `singer` is true (the singer is on camera while a line is sung). It is a mark only. `pieces[].outro` is `true` for the outro.

## 4. The sound of the video

Nothing to choose: the song is the **master** of the video's sound (no fade, no loudness change, no mixing with the clips' sound, AAC 256k at the song's own rate). If the screen shows an audio summary, say "the song as it is".

## 5. A piece's video from the project

`POST /api/music-motion/pieces/{id}/video/from-project {"project": "<id>"}` fills the video track of a piece of the same song with the clips of the rendered project (section 4.1 of the change). A button **Use these clips in this piece** on a rendered project, with the piece chosen from the song's pieces.

## 6. The size of the cache

`GET /api/projects` carries `cache_bytes` per project (absent until it was first measured): show it in the list. **Free the cache** calls `POST /api/projects/{id}/cache/clean` (`{unused?: true}` to remove only what the project no longer uses); `409` while the project has a run. A header action for every project is `POST /api/cache/clean` with `{"all": true}` (a body without it is `400`; the answer lists the `skipped` projects with a run). The cache is never emptied by a run: it is what lets a change of one piece render only that piece.

## 7. The cast and its pictures (continuity `cast`)

A step between the treatment and the project, shown only when the person wants the characters to keep their face. The treatment's `cast` is `[{name, description, singer?, reference?, reference_source?}]` and `cast_approved` says whether the pictures were approved.

- Per member, a card with its picture and three actions: **Draw** `POST .../chop/cast/{name}/reference` (another picture each time; it takes a few seconds to a minute, the answer is the direction), **Use my picture** `PUT .../chop/cast/{name}/reference` (the file as the body: png, jpeg or webp, up to 10 MB), and the picture itself from `GET .../chop/cast/{name}/reference` (send the name url-encoded; it changes after each action, so do not cache it).
- **Approve the cast** `POST .../chop/cast/approve` (`422` names who has no picture yet). Any change of the cast (a member, a description, a picture) puts `cast_approved` back to false: show it as "to approve again".
- Saving the treatment with `PUT .../chop/treatment` may send the cast without `reference`: the pictures are kept.
- In the project's creation form, a choice **Continuity**: *look* (default), *cast* or *continuous* (`continuity` in `chop/project`; enable *cast* and *continuous* only when `cast_approved` is true; *continuous* is *cast* with each piece going on from the last clip of the one before inside a section, until the chain has 4 clips (an optional `chain_clips` in the request changes it; 0 or absent is the default), and the answer's `pieces[].continues` says what each one goes on from and `pieces[].chain_clips` how long its chain is, with a line in `warnings` when a piece starts again because the chain was long; a chained piece is slower to make because its clips cannot run in parallel with the previous piece's). `422` also says when no editing model is installed (Models: FLUX.1 Kontext or Qwen-Image-Edit). `pieces[].cast` in the answer says whose picture a piece redraws (empty: it shows nobody of the cast, and is drawn as in *look*). One picture per shot: when a shot shows two members, the first of the cast.
## 8. Chained clips, the scene format and who writes the prompts

- **A shot made of several clips is one shot.** A piece the video model cannot make in one clip (LTX-2.3: 49 frames, 2 s) is several scenes, and from the second on each one has `depends_on: <the scene before>`: it draws no picture of its own, its first picture is the frame of that scene's clip that follows the last one shown, and it is made after it. In `continuity: continuous` the same links join the first scene of a piece to the last of the piece before (`pieces[].continues` names it). In the scene list or the YAML editor: show a scene with `depends_on` as "goes on from p001d" (a line or an arrow, not a picture of its own), take away `image`, `clip`, `init_image`, `end_image`, `references`, `retouch` and a motion graphic from what it can set (the server answers `422` naming the scene if they are sent together), and when the person drags or deletes a scene that another goes on from, warn that the ones after it lose their start. The scene format is in `docs/SCENES_YAML.md` (`depends_on`, `retouch`).
- **A scene with `retouch: <picture of sources/>`** draws its first picture by redrawing that picture with the editing model of `defaults.retouch`, the scene's `prompt` as the instruction. `clipproject` sets it on the first scene of each piece that shows a cast member: show it on the scene as "redrawn from <picture>" with the picture as a thumbnail.
- **Who writes the prompts of the pieces that have none.** `chop/project` takes `provider` and `model` (empty: the one the assistant task is routed to): a piece that shows a picture or a page and has no prompts is asked of the director when the treatment is approved, not made from the fallback, and `warnings` says when the fallback was used. Offer the same provider and model choice as the treatment step, under the cast and continuity choices, and say that creating the project may take a minute when pieces have to be written.
- **Order and time.** Chained scenes cannot run in parallel: with `continuous` a section is made clip after clip (the estimate of `POST /api/estimate` already counts it that way and counts no picture for the chained ones). Show the progress per scene as it comes; measured on a 16 GB card with LTX-2.3 at 768x416 a clip takes 2 min 10 s on average, so a chain of 4 clips takes about 9 minutes and the whole 26 s test video 35 minutes.

## 9. Keyframes (continuity `keyframes`)

- **Request.** `chop/project` takes `continuity: "keyframes"` (besides `look`, `cast`, `continuous`). Same checks as `cast` (approved references, an editing model) and it needs an animation engine that takes a last frame (LTX-2.3); `chain_clips` does not apply. `keyframes` and `continuous` are two ways to keep the character, one value only: the enum already says it, and the `422` for an unknown one now reads `continuity "<x>" is not look, cast, continuous or keyframes`.
- **What it makes.** Every clip of a section has its OWN first picture (the cast member's reference redrawn, another seed for each clip) and ends on the first picture of the next clip of the section, across pieces. No scene has `depends_on`. The last clip of a section, and a clip before a piece that is not an animated picture (a clip of yours, a page of motion, a still, black), ends on nothing.
- **Scene format.** A scene gets `end_from: <id of a LATER scene>`: the clip goes from its own first picture to that scene's first picture (a string, absent when there is none; the target is a scene that draws its own picture; not combined with `end_image`, `references` or `depends_on`). Saving a config that breaks it is a `422` (`config: scene "<id>": end_from ...`, one line per rule).
- **Pieces.** `pieces[].ends_on` (string, absent when none) is the scene the LAST clip of the piece ends on, which is the first scene of the next piece when they are in the same section; `pieces[].continues` on a piece is the scene that ends on ITS first picture (the last clip of the piece before). `chain_clips` is absent on these pieces.
- **Warnings.** The dry-run `warnings` do not change: there is no restart to report with keyframes.
- **Cost, to show in the Project step.** One editing-model picture for each clip (15 for 15 clips, against one for each start of a chain with `continuous`: 4), so more drawing time; measured against `continuous` on the same section: the character is the same man from start to end, but there is no clean cut between clips: where the two pictures of a clip differ, LTX jumps or dissolves from one to the other INSIDE the clip (5 such cuts in the test, against 1 with `continuous`, whose cuts are at the restarts of the chain), the place changes from clip to clip and the clips move less. `continuous` keeps the place and the movement while the chain lasts (4 clips) but changes face after a couple of chains. Say so in the choice.
- **Estimate.** A clip with `end_from` counts its clip; the picture it ends on is counted once, in the scene that owns it.

## What to know

- Nothing here needs a feature flag; the new fields are absent when there is nothing to say.
- A chop made before this change has no `silence` and no outro: it behaves as it did.
- The server tests for each point are named in the commit that made them (`edb70f60` for sections 1–3).

## Colour grade of the clips (`colour_grade`)

- **Request.** `chop/project` takes `colour_grade` (boolean, **default `true`**): the project gets `output.colour_grade`, and a run brings down the saturation of the clips whose skin is more than 15 % more colourful than the cast's reference (red or orange skin), as one factor per clip, before they are joined. In the project's creation form, a checkbox **Correct oversaturated skin** (on by default) that sends `colour_grade: false` when it is unchecked. Nothing else changes in the answer; the run's events have a `grade` phase for the clips it touched and one `warn` of `_global` with how many.
