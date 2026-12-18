# The recipe in every file

Every picture, video, song and 3D model that Veritmo makes says how it was made, the way the pictures of the usual image tools do: open the file in Veritmo and you can make it again, or use it as an entry of a dataset. The same goes for the pictures and videos that **ComfyUI** made, for the common graphs.

By default **a file carries its prompts** (as ComfyUI's do): what you write in the scene is in the picture. The [privacy setting](#privacy) lowers that, and `veritmo strip` takes it out.

## What a file carries

Three layers, each in its own place of the container:

| Layer | What it is | Where |
|---|---|---|
| `parameters` | The text of the usual image tools: the prompt, `Steps`, `CFG scale`, `Seed`, `Size`, `Model`. Any tool that reads those reads it. | PNG `tEXt` chunk `parameters`; MP4 tag `parameters` |
| `veritmo.dataset` | The entry of the dataset that [`veritmo export`](IMPORT.md#export-take-a-project-to-another-installation) writes for this scene: `[id, title, lora_info, full_prompt]`. It is what `veritmo import` reads, so the file can be used as a dataset entry. | PNG `iTXt` `veritmo.dataset`; MP4 tag `veritmo_dataset` |
| `veritmo.recipe` | The recipe (JSON, `v: 1`): the engine, the resolved settings (the ones the cache keys are built from), the model files with their SHA-256 and the licences they need, the LoRAs, the pictures it was made from (by hash), and, for a final video, the recipes of its scenes. | PNG `iTXt` `veritmo.recipe`; MP4 tag `veritmo_recipe` |

Values over 2 KiB are compressed (`deflate:` and base64) so a long recipe does not hit the limits of the tools that read the file. The readers are bounded (1 MiB of metadata, 4 MiB once inflated, 2000 parts): a file that exceeds them is read as having no recipe, never trusted blindly. A recipe of a newer version is read for what this one knows.

What gets one: the pictures and clips of scenes in `video` and `images` mode, the final video of a project (with the recipes of its scenes as parts: pictures, clips and the graphics a page or Blender draws), the songs of `music` mode, the models of `models3d` mode, the pieces a song is chopped into for a videoclip (each WAV and MP4), what `POST /api/generation/*` and the image-edit API make, and what the video-edit tools produce (extend, scale, interpolate, reframe, motion control, remove background, depth), which list the recipe of the video they started from as a part. A song the person brought is theirs: it is copied as it came and never rewritten.

### Where each container keeps it

The container is read from the content of the file, never from its name.

| Container | `parameters` | `veritmo.recipe` and `veritmo.dataset` |
|---|---|---|
| PNG | `tEXt parameters` | `iTXt` (compressed) |
| WebP | EXIF `UserComment` | XMP attributes `veritmo:recipe` and `veritmo:dataset` (a plain WebP becomes the extended format, the picture is not re-encoded) |
| MP4, MOV, WebM, MKV | tag `comment` | tags `veritmo_recipe`, `veritmo_dataset` (streams copied) |
| MP3 | none | ID3v2 `TXXX` frames (the other frames and the audio are copied byte for byte) |
| WAV | none | a RIFF chunk `vrtm` with the JSON after the audio, and a `LIST/INFO` note that says so; the samples do not change |
| FLAC, Ogg, Opus | none | Vorbis comments `VERITMO_RECIPE`, `VERITMO_DATASET` |
| GLB | none | `asset.extras.veritmo` |

The recipe of a song holds its track (with the seed it was made with) and the generator's settings, so it can be made again; the one of a 3D model holds its entry of `models` with the seed and the detail it was made at; the one of a graphic holds its scene. A piece of a chopped song names the song by its hash and says where it was cut: it is put back by chopping the song again.

**Never written**, whatever the level: a directory (only file names), a user name, a host, a token or a provider's key, the text of a private source (its hash only) or the labels of a dashboard.

## Make it again, or use it as a dataset entry

```bash
bin/veritmo import picture.png                       # describes the recipe and the models
bin/veritmo import picture.png -o again.yaml         # writes the scenes.yaml that makes it again
bin/veritmo import clip.mp4 --as dataset -o entry.json   # writes the dataset entry
```

Or `POST /api/import/file` (the file as the body, or as the `file` part of a form), which answers the same plan; `again` goes to `POST /api/import/confirm` and `dataset` to `POST /api/import/preview`. See [IMPORT.md](IMPORT.md#a-picture-a-video-a-song-or-a-model-as-the-source).

The models of the file are marked with what **this** server has of each:

- `present`: installed.
- `missing`: the catalog has it and it is not installed (`catalog_id` says which entry).
- `unknown`: not in the catalog; the file only names it.
- `licence`: it needs a licence nobody accepted here (MiniMax H3, Ideogram, Krea 2, FLUX.1 Kontext…). **That item is refused** (`refused` says which licence) until it is accepted (`POST /api/licences/{id}/accept` records it without installing anything, also when the model is already on disk); the dataset entry is still offered, since it needs no model.

Making it again uses the same settings and the same seed, so on a server with the same models it gives the same picture (the settings a picture is cached by are the same). A picture that was an edit of another one, or an animation that started from a picture, lists that picture in `inputs`: it is not in the file, and without it the result differs.

## Files made by ComfyUI

ComfyUI writes the **API graph** in its pictures (`prompt`) and, saved with *Save (API format)* or *Save*, in a `.json` workflow file, which `POST /api/import/file` opens like a picture that carries it (read by its content). Both formats open: the API one (an object whose keys are node ids, each with `class_type` and `inputs`; `{"prompt": graph}` also works) and the editor one (`nodes` and `links`), which is turned into the API graph first: its widgets are read by position from a table of each node class (a node whose widget count does not match its table is reported as unreadable, its links are kept and nothing is read by guess), and subgraphs, group nodes, bypassed and muted nodes, Reroute, Set/Get nodes and converted widgets are resolved. Any other JSON is `415`. Veritmo walks the graph from the output node and translates the common ones to a scene: text to image, image to image (the denoise becomes the strength), chains of LoRAs, and image to video with Wan 2.2 (two experts included) and LTX 2.3, with the usual custom nodes (Video Helper Suite loaders and savers, KJNodes, IPAdapter as a reference picture; the ControlNet preprocessors are known and reported with what the result will lack). The checkpoint, the UNETs, the text encoders and the VAE become the models of the scene, matched **by name** against the catalog. The ComfyUI code is never run and no custom node is loaded. [From ComfyUI](FROM_COMFYUI.md) says what to expect, with the coverage measured on 851 real workflows ([COMFYUI_COVERAGE.md](COMFYUI_COVERAGE.md)).

The models a workflow names with an address (`properties.models`, the ones ComfyUI offers to download) are proposed in the `install` plan, and each goes through the same licence check as a catalog model: Veritmo reads the licence on its Hugging Face page, shows a permissive one (Apache, MIT…) and asks for the person's acceptance of any other (also when the page cannot be read or the host is not Hugging Face); a model Hugging Face gates needs the key of an account that agreed to its terms. Nothing is downloaded from an address the person has not confirmed. A model downloaded this way is kept with a record of where it came from (`origin: comfyui` and its licence, in `GET /api/assets`), so a client can label it and delete it like any other model.

What is not translated is listed in `report`, and `differs` is true: ControlNet, inpainting, regional conditioning, custom nodes, hires and refiner passes, upscales, the scheduler (Veritmo has none), LoRAs on a video engine that takes none. Each line says its **effect** (what the result will lack), and the same report is in `entries` as data: `{part, what, effect, kind}` with `kind` one of `untranslated`, `approximated` (a hires fix, a sampler that starts at step 10 and is sampled whole) or `asked` (a picture the file did not carry). A graph with more than 2000 nodes or 4 MiB is refused.

## Pictures made by AUTOMATIC1111, Forge, SD.Next, SwarmUI and InvokeAI

The same route opens the pictures of the other generators, by what they write in the PNG, and answers the same shape with `source` `a1111`, `swarmui` or `invokeai`:

- **AUTOMATIC1111, Forge, SD.Next** (the `parameters` text): the prompt and negative prompt, steps, sampler (and the schedule, which Veritmo has none of and is reported), CFG, seed, size, `<lora:name:weight>` tags, embeddings, image to image (`Denoising strength`, the picture is asked for in `inputs`), hires fix (approximated: it is made once at the size, reported), and the hashes of the model, the LoRAs and the embeddings, and the Civitai resources the picture lists. ADetailer, ControlNet units, inpainting masks, hypernetworks and any setting Veritmo does not know are reported with their effect.
- **SwarmUI** (`sui_image_params`): the same settings with their LoRAs and weights and the init image with its creativity; what has no equivalent is reported.
- **InvokeAI** (`invokeai_metadata`): the same; its hashes are BLAKE3, which cannot be searched, so its models are matched by name only.

### Finding the models by their hash

A model is looked up among the installed ones by its **name**, then by its **SHA-256**, then by **AutoV2** (the first 10 hexadecimal characters of the SHA-256, what A1111 writes as `Model hash`) or a shorter prefix, and then against the hashes of the catalog. The hashes of the models folder are kept in the database (table `model_hashes`) and refreshed in the background at the lowest priority: a file is read again only when its size or its date change, so a models folder of many gigabytes is read once. A model installed under another name is `present` (`installed_as`, `matched_by`) and the scene points to that file. A model that is not installed is listed with its name, its hashes and its `civitai_version_id`; **only the private edition** offers to download it from Civitai (under the licence of its page, with the key of the account); the public edition says it does not download from Civitai and fetches nothing.

## What was not translated, to send

`POST /api/import/file?report=export` answers only the file `untranslated.json` (also in `untranslated` of the normal answer): each node class, setting or extension that was left out, with how many times it appeared, and how many entries of each kind the report had. It holds no prompt, no file or model name and no path, and Veritmo sends it nowhere: the person saves it and decides whether to send it. It is what tells which node to translate next.

## Keep an opened file as a template

`POST /api/templates {from_import: <the answer of the import>, name}` keeps the scene as a template: the prompt, the negative prompt and the pictures it asks for are what is filled, and the settings, LoRAs and size are fixed. `GET /api/templates` lists them and `DELETE /api/templates/{id}` removes one. `POST /api/projects/{id}/scenes/from-template {template, values: {prompt?, negative_prompt?, seed?, inputs?}, scene_id?, with_defaults?}` adds a scene to a project with new values (a picture is a file of the project's sources). The model, sampler, steps and size are the project's settings: they are copied only with `with_defaults`, and `defaults_differ` says which ones the project has otherwise.

## A song you brought

The video of a [song of your own](MUSIC_MODE.md#your-own-song) (a videoclip or a music motion piece) names the song in its recipe: `own_song` with its title, the
SHA-256 of its audio and its length in seconds. The audio is never in the file, and neither are its lyrics beyond what the dataset layer has of the scenes.
Opening that video lists the song under `sources` as `{kind: "song", state: "bring"}` and says so in `report`: nobody can download it, the one who has the
video has to bring the song (the hash tells whether it is the same one) to make the video again. It is written only at the `full` level, like the rest of the recipe.

A [lyric video over a video of your own](MUSIC_MODE.md#lyrics-over-your-own-video) also names that video: `own_video` with the same three fields (`{kind: "video",
state: "bring"}` in `sources`), the hash being that of the copy the piece kept (the same file unless the video had a variable frame rate, which is written again at a
constant one). The video is not in the file either, and nobody can download it.

## Privacy

`metadata` sets how much each file carries:

| Level | `parameters` | `veritmo.dataset` | `veritmo.recipe` |
|---|---|---|---|
| `full` (default) | yes | yes | yes |
| `dataset` | yes | yes | no |
| `basic` | yes | no | no |
| `none` | no | no | no |

It is set for the server (`PUT /api/settings {"metadata": "basic"}`, empty removes it) and for a project (`metadata:` in `scenes.yaml`); **the project wins**. It applies to the files made from then on.

To share a file that already carries it:

```bash
bin/veritmo strip picture.png clip.mp4        # in place: takes out the recipe and the generation text of other tools
bin/veritmo strip --all picture.png           # every text of the file too (title, author, description)
```

or ask the server for a copy: `GET /api/projects/{id}/artifacts/out/…?strip=true` (`all` for every text). The file in the project keeps its recipe. The streams of a video are copied, not re-encoded. The zip of a project (`GET /api/projects/{id}/export?format=zip&strip=true`) leaves the recipe out of its `sources/` the same way.

What no level ever writes: a directory, a user name, a host, an address of this machine, a key or token, the text of a private source (a song the person brought), or a path inside the models folder (only the file name and its hash).

`scripts/check-docs.sh` fails when a picture or a video of the repository (`README`, `docs/`, the examples) has in its metadata a directory, a user or a host of a machine; it looks in pictures, videos, songs and 3D models.

## A ComfyUI workflow becomes a project that can be created here

The model files a graph names come as bare names; `again` gives them the path they have on this machine (a file of the catalog where the catalog puts it, any other under `models/`, LoRAs under `models/loras/`). For an LTX 2.3 or MiniMax H3 clip, the files of the engine that a graph never carries (the text encoder, the VAEs, the connectors) are filled from the entry installed here, and what the graph names (its checkpoint, its LoRAs) stays: those are the needs of the install plan below. The answer lists what it wrote in `notes`; with the engine not installed, `notes` says so and `again` keeps what the graph named.

## Install what a file needs

A file opened on another installation may need models, LoRAs or programs that installation does not have. The answer of `POST /api/import/file` then carries `install`, the **plan**, made before anything is downloaded:

- **What is resolved, and how.** Each model is matched by hash against what is installed (a file with another name and the same content is reused), then against the catalog. A catalog entry brings its whole set (model, text encoder, VAE, a turbo LoRA) and the program its engine runs on; a LoRA brings the model it goes on; nothing is listed twice.
- **What the plan says.** What to install (with its size), what is already here, the licences to accept, the keys missing (Hugging Face, Civitai), the disk it takes against the room there is, how the result runs on this machine (`yes`, `tight`, `no`) and, apart, what cannot be resolved with what to do.
- **Outside the catalog.** A file that is not in the catalog but whose address the recipe or a ComfyUI workflow recorded is proposed only on an allowed host (huggingface.co, civitai.com, github.com and the ones added in `import_hosts` of the settings: `PUT /api/settings {"import_hosts": ["host.example"]}`, host names only) and in a safe format (`.safetensors`, `.gguf`); a pickled `.ckpt` or `.pt` is never installed. The address is followed only after the person has seen the host and the file. Without a hash it is marked as not verifiable, except on Hugging Face, whose own SHA-256 is used. Without an address, the plan asks for the file: any file with the hash the recipe recorded is accepted under the recipe's name (`POST /api/import/drop`). A ComfyUI workflow saved in API format only names its models, with no address and no hash (the editor format, saved with "Save", carries `models: [{name, url, directory}]` and is read): the person can say where one is with `urls` in `POST /api/import/plan` (the plan is made again, with the host and licence to read before anything is confirmed) or in `POST /api/import/install`, or give the file itself by name (`POST /api/import/drop?name=…`: no hash to compare, so only a whole `.safetensors` or `.gguf` file is accepted and it is marked unverified).
- **Finding where a missing file is.** `POST /api/import/find {install_id}` asks Hugging Face, only when called, which repositories hold a file with exactly the name the plan is missing and suggests up to three (the publisher's own first, with its licence and size). Only the name of the file is sent; nothing is downloaded or chosen: the one the person picks goes as `urls` to `POST /api/import/plan`, with the same host, licence and hash checks as an address typed by hand. `PUT /api/settings {"import_search": false}` turns the lookup off. `sources` (`["huggingface", "civitai"]`) chooses the sites; without it Civitai is searched only for what Hugging Face does not have, and only in the private edition (the public one does not download from Civitai). A Civitai suggestion says it needs your Civitai key and gives the page of the model, where its licence is; models Civitai marks for adults are left out by a server that hides them.
- **An installed equivalent.** For a checkpoint of LTX 2.3, MiniMax H3 or Wan 2.2 that the plan cannot get and the machine has another build of, `install.unresolved[].alternatives` offers the installed one and what differs (for example a Q4 instead of the fp8 checkpoint). It is used only when the person asks (`use` of `POST /api/import/plan`), which answers the `again` with the installed path.
- **Installing.** `POST /api/import/install` starts the downloads of what the person accepted: a licence only if the request lists it (the server never accepts one), an outside address only if it is confirmed. Every file is checked against its SHA-256; one that does not match is deleted and that download fails. When it ends, make the item again.

From the terminal: `veritmo import file.png --install` prints the plan and asks; `--yes` answers the question "install this?" but never a licence (its id must be typed) or an outside address.

The programs (engines) of the plan are named, and checked by whether they are on the machine; installing them is the job of the Environment page and `veritmo setup`.
