# Request for the dashboards: write a timed shot prompt from an idea, and the new job in the list of jobs

> **For the dashboard side.** Server side: OpenSpec change `assist-write-shot-prompt` (on top of `shot-prompt-as-dataset`). The contract is in `internal/server/openapi.yaml`: `POST /api/assist/shot-prompt`, the preset kind `shot`, the task `shot_prompt` of `GET`/`PUT /api/routing` and `GET /api/models/availability`, and `shot_prompt_model` of `GET`/`PUT /api/settings`. The format is described in [docs/IMPORT.md](../IMPORT.md#a-timed-shot-prompt-as-the-source) and the writer in [docs/ASSISTANT.md](../ASSISTANT.md#a-timed-shot-prompt-from-an-idea).

The assistant can now **write a whole timed shot prompt from an idea**, as text in the headings format that `POST /api/import/shot-prompt` reads, so the person reads and edits it before converting it. This asks for the button that does that in the shot prompt source of the studio, and for **the new job in the list of jobs** ("which model does each job").

## What the server does now

| Need | Route |
|---|---|
| Write the prompt | `POST /api/assist/shot-prompt {idea, language?: es\|en, seconds?: 5..120, examples?: [{prompt}], model?, provider?}` → `{text, blocks, seconds, model, warnings}`. It creates nothing. |
| The examples | `examples`: at most 3 shot prompts of at most 6000 characters each. A client finds them in `GET /api/prompts?kind=shot` (new kind; a preset of this kind may have a `prompt` of up to 6000 characters, 2000 for the others). `POST /api/prompts {kind: "shot", title, prompt, tags?}` saves one. |
| Is it there? | `shot_prompt_writer` in the `features` of `GET /api/music-motion/catalog`. |
| The job | The task **`shot_prompt`** in `GET /api/routing` (`{provider, name, remote, consented, model}` like the others; `model` is the model saved for it, or empty) and in `GET /api/models/availability`. Route it with `PUT /api/routing {routing: {shot_prompt: <provider id>}}`. Its calls are tagged `shot_prompt` in `GET /api/usage`. |
| Its model | `GET /api/settings` → `shot_prompt_model: {saved, default, preferred}`; `PUT /api/settings {shot_prompt_model: "<model>"}` saves it (empty removes it). |

## The job in the list of jobs

Writing a shot prompt is a job of its own, next to `assistant`, `describe_image`, `describe_video`, `quality` and `motion_graphics`: it has its own provider (the Tasks card) and its own model. Please:

1. **List it** in the Tasks card with the others (a text job: it needs the provider's *text* model, like `assistant` and `motion_graphics`; a remote provider needs the same consent). The label is "Write shot prompts" (ES "Escribir prompts de toma").
2. **A model field** for the job, like *Model for motion graphics*: it reads `shot_prompt_model.saved` and saves with `PUT /api/settings {shot_prompt_model}`. Show `shot_prompt_model.default` as the placeholder. When `preferred` is `false` say that `gemma4:26b` (the model that wrote best in the measurements) is not installed on that provider and the default model is used instead.
3. **Availability.** The writer's button follows `tasks.shot_prompt.available` of `GET /api/models/availability` like the other buttons, and the `shot_prompt_writer` feature of the catalog.

## How the dashboard would use the writer

1. **A short box for the idea, the length (5 to 120 s, 30 by default) and the language** (`es` or `en`: the reader knows the headings of those two), and a "Write" button.
2. **Put `text` in the prompt box, editable.** Nothing is converted until the person presses Convert, as with a pasted prompt. Say how many `blocks` and `seconds` it has.
3. **Show `warnings`** under the box. Two matter: the length is not the one asked for, and `gemma4:26b` is not installed (the text was written by `model`). Show `model` as "written by …".
4. **`422 validation_failed`** is a text the reader did not accept twice: the message carries the reader's errors in the reader's words; show them and let the person try again or write the prompt by hand. **`422 assist_refused`** is the model's refusal.
5. **The examples:** by default up to 3 of the person's presets of kind `shot`, newest first, with a picker to choose others. Without any, the writer works from the bare format.
6. **Save as preset:** the text in the box becomes a preset of kind `shot`, so the person's prompts become the house style.

## What to know

- **What the check guarantees and what it does not.** The server reads the text as the conversion does: it parses, its blocks add up to its duration with no gap, and every line fits a clip. It cannot know whether the text tells the idea well: a model may add a line the idea does not have. The person reads it before converting it.
- **Time.** About 10 to 25 s on the local models measured (`gemma4:26b` 10 to 14 s, `qwen3.8:27b` 17 s, `qwen3:8b` 25 s). It waits (`409`) while a run is queued or active, as the other assistant calls.
- **The model.** Order: the `model` of the request, the one saved for the job, `gemma4:26b` when the provider has it installed, else the assistant's model with a warning. The assistant's own default model does not change.
- **Out of scope:** writing the prompt line by line, and making the project from the idea in one call (it goes through Convert and the preview so the person sees it first).
