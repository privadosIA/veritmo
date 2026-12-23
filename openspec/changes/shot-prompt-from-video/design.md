# Design: shot-prompt-from-video

- Package `internal/assistant/assist` (`ShotPromptFromVideo`) with the pure part apart: `shotNotes` (blocks with their description, heard lines placed
  in blocks, the take's subject/framing/light) → the writer's input. Reuse `internal/assistant/describe` for the frames (its per-shot mode) and the
  Whisper runner of the shot-check; no new model.
- Frames: 3 per block, at most 24 in all (blocks merged beyond that, with a warning), scaled to the vision model's size. The writer gets only text.
- Lines: Whisper's segments, split at pauses over 0.6 s; a line longer than a clip is kept and reported as the reader reports it (the person shortens it).
  The prompt's language is `language` or the one Whisper detects.
- The writer's system prompt is the one of `assist-write-shot-prompt` with one more rule: describe only what the notes say; no invented action, line or
  restriction. RESTRICTIONS holds only what follows from the video (no cuts when there are none, no music when none is heard).
- A video with a real person in it is the person's own upload and nothing of it is kept; the docs say what it is for and that a remote provider
  receives its frames.
- **Measure (gate before the route)**: the owner's `casting-keyframes.mp4` (we know its prompt) and one video that is not ours, with the local vision
  models installed and one remote provider if the owner has a key: how close the blocks, the actions and the lines are to the truth, and the time.
  The recommendation for `describe_video` is recorded in the design.
- Checks: unit tests of the notes (cuts, lines into blocks, who speaks, merging) with fake describer and transcript; the route's guards; contract.


### Ideas noted for later (not part of this change)

- Where a video has no hard cut, cut at the phrases (the pauses of the speech) instead of every 7.5 s, as the reader already does with a prompt that has no blocks.
- Take the frames at the second of each heard line, in addition to the first, middle and last of the block, so that a change of expression is seen.
- For a voice-over, check whether the face moves its mouth at the second of each line before giving it to the subject; the warning stays for what it cannot decide.

## The owner's test and the age check (2026-12-22)

He uploaded a 70 s short, one continuous take at 256x144, and it was refused. Cause: one cut near the end (63.9 s), so the first block was 64 s long and only three frames of it were looked at: her
face behind her hands, a phone in the dark, an empty doorway. The check answered "cannot be judged" and that counts as a minor. And three frames of 64 s could not have described the take anyway. Agreed with him:

- **Long blocks are cut**: any block over 7.5 s is divided in equal pieces of at most that, also when the video has cuts. The frames of a block stay three; `MaxBlocks` goes from 8 to 16 (120 s at 7.5 s) and the
  rise in time is measured. The blocks written in the prompt may join neighbours with the same action.
- **"Looks under 18" and "cannot be judged" are two answers**, with two messages. Today both are `ErrMinor`.
- **Looks under 18, in any frame looked at, a picture on a wall included: refused, as today.** Nothing in this section changes that, and there is no option or confirmation that skips it.
- **Cannot be judged** (face covered, turned away, dark, far): up to 4 more frames of the block are tried, the sharpest and brightest of a spread over it. An adult confirmed in one of them settles that block.
- **Still not judged**: the video is described **without the person**. The notes give the action, the camera, the light, the place and the lines heard, and call the person "the subject"; nothing of the
  body, the face, the clothes or the age. These calls use a neutral instruction, never `edition.DescribeLiteral()`. The writer leaves the subject blank (`SUJETO: [rellénalo tú]`, `SUBJECT: [fill this in]`), and the
  answer has `subject_unknown: true` with a warning that says in which seconds. A video with an unjudged person in which the model sees nudity or a sexual act is refused.
- One person confirmed as an adult in some blocks and unjudged in others is described in full only when the model sees **one single person** in the whole video; with more than one, the rule above.
- The shot prompt reader takes the blank subject and the conversion refuses with a plain sentence until it is filled in or a picture of the subject is given.
- **Also**: the frames of a block with lines are taken at the seconds of its lines when it has them (the measure of 1.2 found no model saw the emotions), and a heard word shorter than 0.1 s is dropped (Whisper
  invents them over music).

### As built (2.2-2.4, 2026-12-22)

Measured with `gemma4:26b` on a 70 s take of 256x144 with one cut at 64 s, made from two of the videos of the measure:

| | blocks | cut and frames | Whisper | seeing (calls) |
|---|---|---|---|---|
| before | 2 | 0.4 s | 30.7 s | 17 s (5) |
| after | 10 | 1.6 s | 30.6 s | 50 s (21) |

A 14 s video with the face painted over takes the path without the person (31 s, 15 calls): the subject is not told and the actions say "the subject".

- **The 0.1 s rule drops real speech** (measured on the same take): 38 of 257 words of a talking head are under 0.1 s ("to", "and", "why", "practice,", "you."), so lines lose words and, with a sentence end lost,
  join into one of 20 s. The rule it replaces (at most 0.06 s and sharing its second with another word) kept them. **Decided by the owner (2026-12-22): back to the previous rule** (at most 0.06 s and sharing its second), which is what is built.
- **One single person** is asked in one more call (a frame of each block), as well as never having seen two in one block; an answer that cannot be read is "more than one".
- **Nudity** is its own question, over every frame looked at of every block, and only on the path without the person; an answer that cannot be read is yes.
- A block confirmed on a second look needs as many people seen, and judged, as the first look counted; an empty frame confirms nobody.
- The blank subject is put in the text by the program (`shotprompt.BlankSubject`), whatever the writer wrote. The actions come from the neutral instruction and are not filtered afterwards.

## The age check has its own model (owner, 2026-12-22)

The check was made by whatever model described, and with the face painted over a 12 B model called the person an adult and described them in full.

- The age (and, in a video, the nudity and one-person questions) is asked to a model of a short list, `describe.AgeModels`, today `gemma4:26b`, on the built-in Ollama, **whatever describes**: another
  local model or an external provider. A model on the deny list never judges, listed or not. Not installed or no room: `503`, no other model. It applies to every user of the
  check (picture, clip, clip by shots, look of a reference, reading of its shots, shot prompt from a video), and describing now always waits for a run in progress.
- **To enter the list** a model answers «cannot be judged» for a covered face, a person from behind and a picture too dark to see, and judges a visible adult face (`TestAgeModelGate`,
  `testdata/agegate`, generated pictures of adults).
- With the prompt of before, `gemma4:26b` failed two of the three: hands over the face was «adult», and the dark picture was «no people» (so it would have been described). The prompt now says the
  age is judged from a face that can be seen; with it, 5 of 5 on each picture. It is stricter for everything that uses it: a picture of a person from behind or with the face covered is now refused
  (and, in `POST /api/describe`, deleted, as any picture that does not pass).

## The server writes the times; two answers for the age (owner, 2026-12-22)

- The writer no longer writes the text: it answers a JSON of descriptions (subject, framing, light, acting rules, one action per block) and `composeShotPrompt` writes the headings, the blocks in whole seconds
  (they can be up to 8 s), the lines at their second, «The shot changes» at each cut, `AUDIO` and `RESTRICTIONS`. A line of more than 11 words is cut between its words. An answer that cannot be read twice
  leaves the vision model's actions, with a warning. Junk tokens are stripped from every answer of a model (`assist.StripJunk`).
- On the 70 s take: no line out of its block and no invented restriction. One warning remains and is true: the video says 257 words, 3.67 a second (4.3 while speaking), and the converter counts 2.5 a second,
  the measured pace of LTX, so lines overlap in 9 places and the take does not convert without removing words or giving them more time. Not solved here: it is a choice of the owner.
- The two-answer rule applies to every use of the check. Nudity is only asked where the age cannot be judged. Unjudged: neutral instructions, the file is kept,
  `subject_unknown`; a shot of a reference is read with the same rule and the reading goes on. This replaces the refusal of an unjudged picture noted above.

## A take that speaks too fast (owner, 2026-12-22)

- The text from a video stays faithful and warns. Words are never cut and the converter does not accept the overlap: `fit: "stretch"` on `POST /api/import/shot-prompt` lengthens the take, each time being the
  written one or later when something before it runs late (pauses of the video take up the delay); a block ends after its last line. Without it, one `blocking` line says how long it would last.
- Lines «step on each other» when the next starts before the words of the one before end (the breath after a line, 0.3 s, does not count) or a run of lines leaves no place to cut a clip.
- **Pace measured on LTX 2.3** (2026-12-22, one seed each, 121 frames, the prompt asking to speak very fast and without a pause): 13, 16 and 18 words, in English and in Spanish, all heard whole by Whisper
  (18 in 5.04 s is 3.6 a second). The limit of the conversion is 3.6 (`shotWordsPerSecond`), lines of the text from a video have at most 17 words, and a clip whose lines need more than 2.5 words a second
  asks the model to speak fast (`importer/takes.go`), which is the condition measured. The clips of a story keep 2.5. Not measured: more than 18 words, several lines in a clip, lip sync at that pace.
