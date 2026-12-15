# Proposal: embed-generation-recipe

## Why

ComfyUI writes its whole workflow into every picture and clip it makes: opening or dragging the file back in brings the workflow with it. Veritmo
already **reads** such data from other tools (`generation-metadata`: A1111/stable-diffusion.cpp `parameters`, ComfyUI's graph, video comments,
GIF and WebP), but what **it** makes carries only what stable-diffusion.cpp happens to write, and nothing for songs, animated graphics, 3D models,
the videoclip's pieces or the final videos. The owner (2026-12-09): do the same as ComfyUI, extend it to music and animations, and, since Veritmo
already speaks datasets (import and export as `[id, title, lora_info, text]` tuples, `docs/IMPORT.md`), carry the dataset entry as an extra.

## What changes

- **Every file Veritmo writes carries its recipe**: pictures (PNG, WebP), clips and videos (MP4, MOV, WebM), songs and stems (MP3, FLAC, WAV, OGG),
  animated graphics' renders, 3D models (GLB), and the videoclip's pieces. Three layers in one file:
  1. **`parameters`**: the A1111/stable-diffusion.cpp text (prompt, `Negative prompt:`, steps, cfg, seed, size, model), for pictures and clips, so
     other tools (A1111, Civitai, ComfyUI readers) read it too;
  2. **`veritmo.dataset`**: the item's own dataset entry, exactly what `veritmo export` writes for it (`[id, title, lora_info, text]` in the mode's
     format: scenes, motion, music, models3d), so a file is a one-entry dataset;
  3. **`veritmo.recipe`**: the full recipe to make it again the same: Veritmo version, mode, engine, model (file name and SHA-256), every setting
     (seed, steps, cfg, sampler, size, fps, frames, LoRAs with weights and triggers, strength), references by content hash, the item's place in its
     project (scene, track, piece number and times), the licences of the models used, and the adult flag.
- **Opening or importing a Veritmo file brings the recipe back**, like ComfyUI: dropped in the dashboard, added to a project's sources, or given to
  `veritmo import <file>`, it offers "make it again" (the full recipe, into the same or a new project, with the models it needs listed and the ones
  missing marked) or "use as a dataset entry" (the import preview with that entry). A final video or a song with many parts carries the dataset of
  all its parts, so importing it rebuilds the whole project's content.
- **Missing pieces are found and installed, with their dependencies, like `apt-get install`.** When a file's recipe needs a model, a LoRA, a
  voice or a component the server lacks, the import shows one plan: what is missing, what it brings along (a model set's text encoder and VAE, the
  engine's component and its version, Whisper and demucs for the song map, the VAE a LoRA's base needs…), what is already there and is reused,
  sizes and free disk, the licences to accept and the tokens needed, and whether it fits the machine (capability table). One button installs it
  all, verifying each file's SHA-256. A file the catalog does not have is downloaded only from the address recorded in the recipe, on an allowed
  host (Hugging Face, Civitai, GitHub releases), in a safe format, after the user sees the host; otherwise the user is asked to drop the file,
  which is matched by its hash.
- **Privacy**: a setting per server and per project, `metadata: full | dataset | basic | none` (`full` by default, as ComfyUI does): `basic` keeps
  only `parameters`, `none` writes nothing. Never written, whatever the setting: paths, user names, host names, tokens, the provider keys, the
  content of private sources (only their hash). The export and share dialogs offer to strip it.
- **Marks are kept**: edits, joins and re-encodes made by Veritmo keep the recipe of their inputs (a join lists them), and keep any provenance mark a
  model wrote (`h3-licence-territory` 3.6).

- **ComfyUI workflows are translated too** (owner, 2026-12-11): a PNG, WebP or video made by ComfyUI carries its workflow graph (JSON). Veritmo reads
  that data (never ComfyUI's code, which is GPL and Python) and translates the common graphs into a Veritmo scene: text-to-image and image-to-image,
  chained LoRAs with their weights, and the usual video graphs (Wan, LTX, image-to-video). The models and LoRAs it names go through the same install
  plan as a Veritmo recipe, downloaded when they can be found (Veritmo's catalog, or a download address the workflow carries, on an allowed host).
  Custom nodes are code and are never installed: what cannot be translated is listed by name.

## What does not change

- Reading other tools' metadata (`generation-metadata`) stays as it is, with its bounds; the new keys are read with bounds of their own.
- Datasets keep their format; the embedded entry is that format, not a new one.

## Impact

- `internal/project/genmeta` (writers next to the readers; ID3, Vorbis comment, RIFF, glTF extras readers), every place that writes an output
  (picture and clip generation, music export, motion renders, 3D export, video edit, the videoclip's chop and assembly, the final export), the
  import (`veritmo import <file>`, the sources, the dashboard's drop), settings, docs (`docs/IMPORT.md`, a new `docs/RECIPES.md`), the dashboard
  (request in `docs/requests/` for "make it again" and the setting).

**When**: after the main path of `improve-videoclip-shots` (it uses its pieces: an MP4 of a piece re-renders that piece).
