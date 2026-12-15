# Request for the dashboards: Ideogram 4.6 as a third Retouch engine, the default when it is ready

> **For the dashboard side (change to open in `dashboards-lab`).** Server side: OpenSpec change `add-ideogram-and-multi-lora`. The contract is in `internal/server/openapi.yaml` (`retouch_engine` on `POST .../chop/project`, `ImageModel`, `LicenceTerms`, `accept_licence`) and in `docs/SCENES_YAML.md` (`model_set.ideogram`, `retouch_refs`, `loras`). **The server works without any of this**: the Retouch of a dashboard that does not know Ideogram keeps working, it just never offers it.

The owner judged Ideogram 4.6 clearly better than FLUX.1 Kontext for the face, the hair and the clothes of a person (measured on the seven pictures of "El faro": 17 s against 53 s a picture). So the server now **lists it first and defaults to it** when it is ready, and the dashboards have to offer it **wherever they offer Kontext today** (Retouch engine, the models screen, the retouch note of the editor, the dialog of a video).

## What the server does now

| Need | Where |
|---|---|
| The engine as a choice | `image_models` of `GET /api/generation/options` lists Ideogram first (`kind: "instruction"`). `default: true` is on the one the server takes: Ideogram only when it is installed, its program is built, it fits the machine **and its licence is accepted on this server**; otherwise Kontext. `available: false` comes with `reason` (not installed, `bin/sd-ideogram` not built, needs 10 GB of VRAM) and `model_missing` / `hint` as for any model |
| Telling the engine of a catalog entry | `family: "ideogram4"` on its entry of `GET /api/assets/catalog` (two entries: Q4, the one to offer, and Q8, bigger and no better). Its files are `model`, `llm` (Qwen3-VL-8B) and `vae` (FLUX.2), with no `clip_l`, `t5xxl` or `llm_vision`: the Kontext/Qwen classifier of `editEngineOf` must not file it as Fast |
| Its licence (non-commercial) | `licence_id: "ideogram-non-commercial"` and `licence` (`LicenceTerms`: `name`, `commercial: "no"`, `summary`, `url`, `accepted`). `POST /api/downloads` for the entry is refused until it carries `accept_licence: "ideogram-non-commercial"`. Show the licence above the confirm button, as for Stable Fast 3D, and send the id back only after the person agreed. The entry is never chosen for the person before that |
| The model set of a project that retouches with it | `defaults.retouch.model_set: {ideogram: true, edit: true, diffusion_model, llm, vae, cfg_scale: 1}` and `steps: 12` (the entry's `preset.steps`). No `clip_l`, `t5xxl` or `llm_vision`. `refresh` (a chained clip's frame) is refused with it |
| Several pictures in one edit | a scene with `retouch` may add `retouch_refs: [ana.png, luis.png]` (up to 3 more pictures of the sources folder, 4 in all). The prompt must name each person by position and by something visible («the girl in the blue dress from the first image and the woman in the dark shirt from the second image …»): a plain prompt merges two people into one |
| In the video of a song | `retouch_engine` on `POST .../chop/project` (`""` = the server's default, `"ideogram"`, `"kontext"` = the best of Kontext and Qwen). With Ideogram a shot shows **every** member of the cast it names (`pieces[].cast` lists them); with Kontext or Qwen only the first and `warnings` says who was left out. `422` with the reason when `"ideogram"` cannot be used. With `continuity: continuous` the default stays Kontext/Qwen when one is installed, because only they refresh the chained frames (Ideogram does not; a warning says so) |
| Adult pictures | an image edit with `adult: true` never takes Ideogram: its default goes to Kontext and `model: ideogram` is refused (`422`, its usage policy does not allow lewd content) |
| The program | `bin/sd-ideogram` is built by `scripts/install.sh` (component `sdideogram`) and listed in Environment; the install plan of `veritmo setup` lists `SD_VARIANT=ideogram bash scripts/build-sd.sh` for the Ideogram features |

## Where Kontext is offered today, and what to add (from a read of `dashboards-lab`)

- `editor/quality-tiers.ts`: `EditEngine` is `'fast' | 'precise'` (Kontext, Qwen). Add a third (*Faces and clothes · Ideogram 4.6*, or the words you prefer), classified by `family === 'ideogram4'`; the label and help text of `editEngineLabel` / `editEngineHelp`; the function that writes an editing model as the project's model (its four files today) writes the Ideogram set above.
- `shared/edit-engine-select`: a third toggle; with Ideogram ready it is the one shown as the default (the server's `default` flag, not a hard-coded order).
- `editor/auto-plan.ts` (the installed editing models) and `defaults-panel` (*install FLUX.1 Kontext or Qwen…* note): include Ideogram.
- `models/models-page` (the note of the Retouch tab says there are two engines) and `create/create-page` (*To retouch it with instructions, install …*): three engines; the licence step for Ideogram.
- `core/api.models.ts`: `ModelSet.ideogram`, `Scene.retouch_refs`, `retouch_engine`, `family` of the catalog entry.
- The dialog that makes the video of a song: a select *Retouch engine* with Automatic, Ideogram 4.6 and Kontext/Qwen, and the warnings of `chop/project` as they come (who was left out, "not refreshed").
- The scene editor, only when the project's retouch is Ideogram: a picker of up to 3 more pictures (`retouch_refs`) and a reminder that the prompt names each person by position.

## What to know

- Ideogram 4.6 is **not for commercial use**: say so where it is offered, never hide it.
- A first edit takes about 17 s on an RTX 5060 Ti (14 s on a 4070) and peaks at 10 GB of VRAM; with less the server lists it unavailable with the reason.
- The optional LoRA `video-minimax-h3-anime2realism-lora` (kind `video`, `licence_id: "minimax-h3-community"`) is a LoRA-only entry for the video tab: it needs the same acceptance step, and the animation takes it as `loras: [{file, weight, trigger: "LumiReal"}]` besides the turbo one. It turns a drawn reference into a real-looking shot (the person changes); without it H3 keeps the drawing. No UI is required for it beyond showing the entry.
