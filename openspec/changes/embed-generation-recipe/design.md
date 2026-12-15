# Design: embed-generation-recipe

## D1. One recipe, three layers

`veritmo.recipe` is JSON, version 1:
`{v:1, veritmo:"<version>", mode:"video|images|music|motion|models3d|videoclip", kind:"picture|clip|video|song|stem|piece|graphic|model3d",
project:{name?, item:{scene?|track?|piece?, start?, end?, frames?}}, engine, model:{file, sha256}, settings:{...}, loras:[{file, sha256, weight,
trigger?}], references:[{role, sha256, kind}], parts?:[<recipes or their sha256>], licences:["minimax-h3-community", ...], adult, made:"<UTC time>"}`.
`settings` is the item's resolved settings (after defaults), so making it again does not depend on the defaults of the other installation.
`veritmo.dataset` is the item's entry as `veritmo export` writes it (one tuple; a final video or a song with parts: the tuples of all its parts).
`parameters` is written only for pictures and clips, in the A1111 shape the reader already parses.

Size: the recipe and the dataset are deflate-compressed where the container allows (PNG `iTXt` compressed, otherwise base64 of the deflated JSON
with a `deflate:` prefix); at most 1 MiB compressed per key; a final video whose parts would exceed it carries the dataset in full and the parts of
the recipe as hashes only, with a note.

## D2. Where each container keeps it

| Container | `parameters` | `veritmo.recipe` / `veritmo.dataset` |
|---|---|---|
| PNG | `tEXt parameters` | `iTXt` compressed, keys `veritmo.recipe`, `veritmo.dataset` |
| WebP | EXIF UserComment | XMP `veritmo:recipe`, `veritmo:dataset` |
| MP4/MOV | `comment` (as sd.cpp does; the existing `mo-extended` tag moves into the recipe) | tags `veritmo_recipe`, `veritmo_dataset` with `-movflags +use_metadata_tags` |
| WebM/MKV | `COMMENT` | tags `VERITMO_RECIPE`, `VERITMO_DATASET` |
| MP3 | — | ID3v2 `TXXX:veritmo.recipe`, `TXXX:veritmo.dataset` |
| FLAC, OGG | — | Vorbis comments `VERITMO_RECIPE`, `VERITMO_DATASET` |
| WAV | — | a `LIST/INFO` `ICMT` with a pointer line and a RIFF chunk `vrtm` with the JSON (players ignore unknown chunks) |
| GLB | — | `asset.extras.veritmo` |

Writing goes through ffmpeg where the file already passes through it, and through small Go writers otherwise (PNG chunks, ID3v2, RIFF, glTF JSON).
Every writer is tested by reading back with the readers of `genmeta`, and the pieces' PCM check of the chop (the WAV chunk must not change the
samples) still passes.

## D3. Reading it back

`genmeta` gains readers for the new keys and containers (ID3v2 TXXX, Vorbis comments, RIFF chunk, glTF extras), with bounds: 8 MiB inspected (the
end of an MP4 or MP3 too, where the tags may be), 1 MiB compressed / 4 MiB inflated per key, a recipe of at most 2000 parts. A recipe of an unknown
higher version is read for what is known, with a note. Values are checked like any project: the recipe is turned into a project or an entry and
goes through the same validation as `veritmo import`; nothing in it is executed, and file names in it are only names (no path is followed).

`veritmo import <file>` and the sources: a file with a recipe offers **make it again** (a project, or the item added to the open project, with the
models needed listed: present, missing, or needing a licence acceptance — a recipe naming H3 on a server without the acceptance is refused for
that item with the reason) or **use as dataset** (the import preview of `veritmo.dataset`). A file with only `parameters` keeps today's behaviour.

## D3b. Missing models, LoRAs and components: an install plan with dependencies

The project package already has a `recipe.json` (`internal/server/workspace/recipe.go`: the files a project uses, their catalog entry, URL, size
and token) and its import report groups what is missing by catalog entry (`installGroup`); the setup has a plan of items (`internal/setup/plan.go`:
models and components). The embedded recipe **reuses that format** (its `files` list, with each file's SHA-256 added) instead of a second one, and
the import of a file goes through the same report, extended into a resolver:
1. **Needs** from the recipe: every model, support file, LoRA, voice, reference and component (engine binary and its minimum version, ffmpeg,
   Whisper, demucs, Blender, the .NET ports), each with its hash.
2. **Resolve like a package manager**: each need is matched first by hash against what is installed (a file with another name but the same hash is
   reused), then against the catalog. A catalog entry brings its own dependencies: the other files of its set (text encoder, VAE, the H3 turbo
   LoRA), the components its engine needs (`internal/setup` features), and the entries those require, recursively, without duplicates; a LoRA
   records its base model, which is resolved too. A component older than the recipe needs is an upgrade in the plan.
3. **The plan**, shown before anything is downloaded: to install (with size), to upgrade, already present, licences to accept (each one
   explicitly; never accepted on the user's behalf), tokens needed (Hugging Face, Civitai), total size against free disk, and whether the result
   fits the machine (capability table verdict: "yes / tight / slow / no"). Items that cannot be resolved are listed apart with what to do.
4. **Install**: one action installs the plan through the existing downloads and setup (`POST /api/downloads`, components), verifying every file's
   SHA-256; a file whose hash does not match is deleted and the plan stops there with the reason. When it ends, "make it again" runs.
5. **Outside the catalog**: a LoRA or model with a recorded source address is downloaded only from an allowed host (huggingface.co, civitai.com,
   github.com releases; the list in Settings), only in a safe format (`.safetensors`, `.gguf`; never pickled `.ckpt`/`.pt`/`.bin`), with its hash
   checked, and only after the user has seen the host and the file; a recipe never makes the server fetch a URL by itself. Without an address, the
   item asks the user to drop the file, and any dropped file with the same hash is accepted under the recipe's name.
6. `veritmo import <file> --install` does the same in the terminal (prints the plan, asks, or `--yes` for what needs no licence and no token).

## D3c. ComfyUI workflows

- **Input**: the workflow a ComfyUI file carries (`prompt`, the API graph, and `workflow`, the editor graph, in PNG text chunks; the same keys in
  video comments and WebP metadata), or a workflow `.json` dropped on its own. Bounded like D3 (at most 2000 nodes).
- **Translation, by pattern, not by executing**: a table of known node types mapped to scene fields: checkpoint and UNet/diffusion-model loaders,
  CLIP/text-encoder and VAE loaders → the model set; the positive and negative text encoders → `prompt` and `negative_prompt`; the sampler nodes →
  `seed`, `steps`, `cfg_scale`, `sampler`, `scheduler`; empty latent and image sizes → `resolution`; a chain of LoRA loaders → `loras` with their
  weights (strength_model); load-image → the scene's `image` (asked from the user: the file is not in the workflow); Wan and LTX image-to-video nodes
  → `animate` with engine, frames and fps; a hires-fix or upscale pass → a note and the upscale step when Veritmo has one. The graph is walked from
  the save/output node back along its links, as `genmeta` already does for the prompt.
- **What cannot be translated** (custom nodes, ControlNet chains, IP-Adapter, regional prompts, anything outside the table) is listed by node type
  and title in the import report; the scene is still made from what was understood, and the report says the result will differ.
- **Models**: matched by file name (and by size when the workflow or the host gives it) against what is installed and the catalog. Recent ComfyUI
  workflows can carry a `models` list (name, `url`, folder) for missing-model downloads: such a URL is used only on an allowed host and in a safe format,
  after the user sees it (D3b, step 5); a Hugging Face URL is checked against the SHA-256 Hugging Face publishes for that file. Without a hash or a
  known size the file is accepted by name and the plan says it could not be verified. Nothing else is downloaded: no custom-node repositories, no Python.
- **Licences**: a model that needs an acceptance in Veritmo (H3, Ideogram, Stable Fast 3D) needs it here too; the plan shows it like any other.

## D4. Privacy

`metadata: full | dataset | basic | none`, in Settings and per project (project wins). `dataset` writes `parameters` and `veritmo.dataset` but not
the recipe. Never written: absolute paths (only base names), user, host, provider names with keys, tokens, the text of private sources (hash only),
the dashboard's labels. Export, share and the public examples (`check-docs.sh`) can strip it (`veritmo strip <file>`). The docs say plainly that
by default a file carries its prompts, as ComfyUI's do.

## D5. Edits and joins

Video edit (extend, trim, upscale, interpolate), the videoclip's assembly and the final export write a recipe whose `parts` are the recipes of
their inputs (or their hashes when too big) plus the edit's own settings. A provenance mark written by a model (watermark, C2PA) is kept through
them when the container allows it; when it cannot be kept, the recipe says so.
