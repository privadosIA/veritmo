# Request for the dashboards: a timed shot prompt, as a dataset of the studio

> **For the dashboard side.** Server side: OpenSpec change `shot-prompt-as-dataset` (on top of `import-timed-shot-prompt`). The contract is in `internal/server/openapi.yaml` (`POST /api/import/shot-prompt`, and `pictures` in `POST /api/import/preview` and `/confirm`); the lines are described in [docs/IMPORT.md](../IMPORT.md#the-lines-of-a-take).

A **timed shot prompt** is the text written for the big video services: one continuous take of some seconds with a subject, a framing, lighting, a timed sequence of what happens and is said, acting rules and restrictions. The server reads it (Spanish or English, its JSON form, or free text the assistant puts in that form) and **turns it into a video dataset**, one entry for each clip, so it opens in the dataset studio like any other and goes through the import you already use. This asks for a tab (or a button of the studio) that does that.

## What the server does now

| Need | Route |
|---|---|
| Convert the prompt | `POST /api/import/shot-prompt {text, subject_image?, continuity?: keyframes\|chain, offscreen?: model\|separate, offscreen_voice?, language?}` → `{entries, mode: "video", clips, seconds, duration, blocks, used_model, warnings, blocking}`. It creates nothing. |
| See and edit the dataset | `entries` is `[[id, title, lora_info, full_prompt]]`, the same shape as `POST /api/assist/dataset`: open it in the studio as a dataset of `mode: "video"`. |
| Preview the project | `POST /api/import/preview {content: <the entries as JSON>, project, pictures: {"subject.png": "<base64>"}}` as always (`mode` video). It fills `defaults.animate` and `defaults.retouch` with the engine and the editing model of this machine and says so in `warnings`, and says which picture a scene names that is not in `pictures`. |
| Create the project | `POST /api/import/confirm {id, yaml, pictures}`: the pictures are written to the project's `sources/` before it is validated; a missing one is `422` and nothing is left behind. |
| Export it again | `GET /api/projects/{id}/export?format=dataset` writes the same lines back (a take survives the trip). |

## How the dashboard would use it

1. **A text box and the subject's picture.** The person pastes the prompt and, optionally, picks the picture of the subject (the file goes in `pictures`; its name is `subject_image`). Without the picture, or without an editing model on the machine, the clips are chained instead of joined by keyframes and `warnings` says so.
2. **The result is a dataset.** Open `entries` in the studio. Each entry's text is the picture prompt and its lines are the clip: `Duration:`, `Seed:`, `Negative:`, `Speech: model`, `Edit from:`/`Image:`, `Ends on:`/`After:`/`Refresh:`, `Motion:` and the lines at a time (`Action at`, `Dialogue (<who>) at`, `Offscreen at`). The studio does not need to understand them to carry them; to show them, parse them as the lines of any other entry.
3. **A timeline.** `clips` are the clips in the time of the take: `{scene, block, start, end, seconds, frames, lines}` (`scene` is the entry's id). Draw them as blocks on one axis, the lines of each under it, and the take's `duration` against what the clips add up to (`seconds`).
4. **`blocking`.** A line that takes longer than a clip (about 2.5 words a second, at most 5 s a clip) is listed in `blocking`; the entries still come, so it can be shortened or split in the dataset. Do not offer to create the project while it is not empty.
5. **`used_model`.** True when the text had no headings and the assistant put it in the form: ask the person to check the times and the lines first.
6. **Confirm** through the import you already use, with `pictures`.

## What to know

- The prompt's own language stays in the lines (`Speech: model in Spanish`); the dataset is not translated.
- Nothing of the prompt is kept on the server after the answer.
- A dataset exported from a project made this way carries the **names** of the pictures (`Edit from:`, `Image:`, `Refresh:`), not the files: `X-Export-Notes` says so, and the files go in `pictures` or in the project package.
- Out of scope: editing the movement prompt line by line from the timeline, and making the project from the take in one call (it goes through the preview and the confirmation so the person sees the project first).
