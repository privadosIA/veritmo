# Tasks: embed-generation-recipe

**When**: Phase 1 now (owner, 2026-12-11), Phase 2 after the launch. Both phases are this one change; it is archived when Phase 2 ends. Commit messages in Spanish. Every task names how to verify it. **(owner)** marks the
owner's tasks.

## Phase 1 (now): PNG and MP4, make it again, ComfyUI graphs, privacy

Scope (owner, 2026-12-11): the **PNG** and **MP4** files of the scenes, images and video modes (scene pictures, scene clips, the final video) and of the
generation and retouch API; the recipe with its three layers; opening such a file (and ComfyUI's) to make it again or use it as a dataset entry, with the
models of the **catalog** (present / missing / licence); the translator for the **common ComfyUI graphs**; and the **privacy** setting. Everything else of
this change (other containers and modes, the install plan with dependencies, downloads from addresses in a recipe) is Phase 2.

- [x] P1.1 `internal/project/recipe`: `veritmo.recipe` v1 and its builder for a scene picture, a scene clip and a final video from the resolved settings
  (`SceneImageParams`, `SceneAnimateParams`, `SceneClipParams`), with the models' SHA-256 where known; `veritmo.dataset` from the export's own code.
  Verify: golden JSON for a picture, a clip and a final video.
- [x] P1.2 Writers: PNG `iTXt` (compressed, Go) and MP4 tags (ffmpeg, from an ffmetadata file so a big value does not hit the argument limit), the
  readers in `genmeta` with the bounds of D3, and the old `mo-extended` comment still read. Verify: written, read back equal; files still play
  (ffprobe, a decode); fuzz-style tests (truncated, oversized, wrong version).
- [x] P1.3 Every PNG and MP4 of those modes carries it: the picture, the clip and the final video of a run, and what the generation, retouch and
  extend API make. Verify: an end-to-end test per path finds the keys.
- [x] P1.4 `veritmo import <file>` and `POST /api/import/file`: a PNG or MP4 with a recipe offers "make it again" (a project or a scene of the open one)
  and "use as a dataset entry"; the models are marked present, missing (with the catalog entry) or needing a licence; a recipe naming a model whose
  licence is not accepted is refused for that item with the reason. Verify: make-again on the same server gives the same picture for the same seed;
  an H3 recipe without the acceptance is refused.
- [x] P1.5 Request to `dashboards-labs` in `docs/requests/`: drop a file to open its recipe; the two buttons; the setting.
- [x] P1.6 `internal/project/comfyimport`: the translator of D3c for the common graphs (text-to-image, image-to-image, LoRA chains, Wan and LTX
  image-to-video), walked from the output node, with the report of what was not translated; models matched by name against the catalog. Verify: golden
  tests with graphs in ComfyUI's API format (the default text-to-image, a two-LoRA graph, a Wan 2.2 image-to-video, an LTX one, one with a custom
  node), each turned into the expected scene; a graph over the bounds refused without error. It goes through the same import (P1.4).
- [x] P1.7 Privacy (D4): the `metadata` setting (server and project), what each level writes, the never-written list, `veritmo strip`, the strip
  option in export and share; `check-docs.sh` checks the public examples' media. Verify: tests per level; no absolute path, user or host in any recipe
  of the end-to-end tests (a grep in the test).
- [x] P1.8 `docs/RECIPES.md` (en/es) and `docs/IMPORT.md`; CHANGELOG; the tests of what was touched and `scripts/check-docs.sh`.
- [x] P1.9 **(owner)** Drop a picture and a clip made on the server, and three of your own ComfyUI images or videos, on Veritmo and make them again.

Commits (one per milestone, in Spanish): `Cada PNG y MP4 que hace Veritmo lleva su receta (parámetros, entrada de dataset y receta completa)`,
`Abrir un PNG o MP4 de Veritmo trae su receta: rehacerlo o usarlo como dataset`, `Los grafos habituales de ComfyUI se traducen a escenas de Veritmo`,
`Receta en los archivos: ajuste de privacidad y veritmo strip`.

## Phase 2 (after the launch): the rest

What follows is what Phase 1 leaves: WebP, MOV/WebM, the audio and GLB containers and the other modes (songs, motion renders, 3D, the videoclip's pieces,
joins and edits), the install plan with dependencies (D3b), the models of ComfyUI workflows through that plan (2b.2), the strip in the remaining
paths, and the close.

## 1. Recipe and writers

- [x] 1.1 `veritmo.recipe` v1 and its builder from a project item (D1), with the resolved settings and hashes; `veritmo.dataset` from the export's
  own code. Verify: golden JSON for a scene, a song, a graphic, a 3D model and a piece.
- [x] 1.2 Writers per container (D2): PNG `iTXt`, WebP XMP/EXIF, MP4/MOV/WebM tags via ffmpeg, ID3v2 TXXX, Vorbis comments, WAV chunk, GLB extras;
  the `mo-extended` comment moves into the recipe (read both for old files). Verify: each written file read back by `genmeta` gives the same
  recipe; the chop's PCM check passes with the WAV chunk; files still play (ffprobe, a decode).
- [x] 1.3 Every output writes it: picture and clip generation, music export, motion renders, 3D export, video edit, the videoclip chop and
  assembly, the final export; joins list their parts (D5). Verify: an end-to-end test per mode finds the keys in every output.

Commit: `Cada archivo que hace Veritmo lleva su receta: parámetros, entrada de dataset y receta completa`

## 2. Reading back

- [x] 2.1 `genmeta` readers for the new keys and containers with the bounds of D3. Verify: fuzz-style tests (truncated, oversized, wrong version).
- [x] 2.2 `veritmo import <file>`, the sources and `POST /api/import/file`: "make it again" and "use as dataset", models marked
  present/missing/licence. Verify: make-again on the same server gives the same file hash for a picture with the same seed; an H3 recipe without
  the acceptance is refused for that item only.
- [x] 2.3 Request to `dashboards-labs` in `docs/requests/`: drop a file anywhere to open its recipe; the two buttons; the setting.

- [x] 2.4 The install plan with dependencies (D3b): needs from the recipe; resolution by hash, then catalog, then the set's files, the engine's
  components and minimum versions and a LoRA's base, recursively without duplicates; the plan (install, upgrade, present, licences, tokens, disk,
  capability verdict, unresolved); install through downloads and setup with SHA-256 checks; outside the catalog only allowed hosts and safe formats
  after the user sees them; drop-a-file matched by hash; `veritmo import <file> --install [--yes]`. Verify: resolver table tests (a Wan clip on an
  empty server, a Krea picture where the text encoder is already there, an H3 clip without acceptance, a LoRA from Hugging Face and its base, a
  `.ckpt` refused, a wrong hash, a host not allowed); an end-to-end test that installs a small model from a fake catalog and makes the item again.
- [x] 2.5 **(owner)** On the laptop with an empty install: drop a clip made on the server, install what the plan proposes, make it again.

Commit: `Abrir un archivo de Veritmo trae su receta: rehacerlo o usarlo como dataset, e instalar lo que falte con sus dependencias`

## 2b. ComfyUI workflows

- [x] 2b.1 Translator (D3c): the node table for text-to-image, image-to-image, LoRA chains, Wan and LTX image-to-video, walked from the output node;
  the report of what was not translated. Verify: golden tests with real workflows exported from ComfyUI (the default text-to-image, a two-LoRA
  graph, a Wan 2.2 image-to-video template, an LTX template, one with a custom node), each turned into the expected scene; a graph over the bounds
  refused without error.
- [x] 2b.2 Their models through the install plan (D3b): matched by name and size; the workflow's `models` URLs only on allowed hosts, safe formats,
  after the user sees them, checked against Hugging Face's SHA-256 when it publishes one; unverifiable files marked so. Verify: resolver tests (a
  model in the catalog, one by URL with its hash, one with no URL, a `.ckpt` refused, a host not allowed).
  Done: ComfyUI records no size, so a model is matched by its base name and, when the workflow gives a hash, by that; the tests are in `installplan` and `workspace/importplan_test.go`.
- [x] 2b.3 **(owner)** Drop three of your own ComfyUI images or videos on Veritmo and make them again.
  - 2026-12-12, found opening a PNG made from the real workflow `ai-on-the-lot-2026-ltx-2-3-i2v` (LTX 2.3 image-to-video, 46 nodes; the PNG was built by hand
    with the API graph as its `prompt` chunk, not a real ComfyUI output). The dialog opens and lists the models and what will differ, but **asks for no input
    picture**: `comfyimport.Translate` returns `Inputs` empty. Why: the graph prepares the picture with `ResizeImageMaskNode` and `ResizeImagesByLongerEdge`, which are
    not in `imagePassThrough` (`comfyimport/tables.go`), and the node that uses it, `LTXVImgToVideoInplace`, is reported as "not translated", so `image()` is never
    called for it. Open: add those nodes and a golden test with this workflow; and check whether the clip's prompt (the translator has it) reaches the answer of
    `POST /api/import/file` or the dashboard does not draw it.

Commit: `Los workflows de ComfyUI se traducen a escenas de Veritmo y lo que falte se instala con el mismo plan`

## 3. Privacy

- [x] 3.1 The `metadata` setting (server and project), what each level writes, the never-written list (D4), `veritmo strip`, the strip option in
  export and share. Verify: tests per level; no absolute path, user or host in any recipe of the end-to-end tests (a grep in the test).
- [x] 3.2 `check-docs.sh`: the public examples' media are checked for paths and private data in their metadata.

Commit: `Receta en los archivos: ajuste de privacidad y veritmo strip`

## 4. Close

- [x] 4.1 `docs/RECIPES.md` (en/es) and `docs/IMPORT.md`; CHANGELOG; tests of what was touched and `scripts/check-docs.sh` (the archive waits for the owner tasks P1.9, 2.5, 2b.3 and 4.2).
- [x] 4.2 **(owner)** Make a picture, a song and a videoclip piece; open each in another installation (the laptop) and make it again.
