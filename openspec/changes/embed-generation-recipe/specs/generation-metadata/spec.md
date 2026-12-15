# generation-metadata

## ADDED Requirements

### Requirement: Every file Veritmo writes carries its recipe

Every picture, clip, video, song, stem, animated graphic render, 3D model and videoclip piece Veritmo writes SHALL carry, in the container's own
metadata, its `parameters` text (pictures and clips), its dataset entry (`veritmo.dataset`, the format `veritmo export` writes) and its full recipe
(`veritmo.recipe`: version, mode, engine, model with its hash, resolved settings, LoRAs, references by hash, place in its project, licences, adult
flag), as the `metadata` setting allows. A file made from others (an edit, a join, the final video) SHALL list the recipes of its parts.

#### Scenario: A picture made by Veritmo
- **WHEN** a scene picture is generated with the default setting
- **THEN** the PNG has `parameters`, `veritmo.dataset` with the scene's entry and `veritmo.recipe` with the engine, the model's SHA-256 and the seed,
  and reading it back with `genmeta` gives the same values

#### Scenario: A song
- **WHEN** a song is exported as MP3 and FLAC
- **THEN** both carry the song's dataset entry (`Lyrics:`, `BPM:`, `Seed:`, `Tags:`…) and its recipe, in ID3 `TXXX` and Vorbis comments

#### Scenario: A videoclip piece
- **WHEN** a song is chopped and piece 7 is animated
- **THEN** `007.mp4` carries the piece's times, frames, prompts and the animation's recipe, and its audio samples are unchanged

### Requirement: Opening a Veritmo file brings its recipe back

Importing, dropping or adding to the sources a file that carries `veritmo.recipe` SHALL offer to make it again (the item or the whole project
of its parts, with the models it needs marked present, missing or needing a licence) or to use its dataset entry; the recipe SHALL be validated
like any import and SHALL never be executed or used to follow a path.

#### Scenario: Make it again
- **WHEN** the user drops a clip made by Veritmo on another installation that has the same model
- **THEN** a project with that scene and its settings is offered, and generating it with the same seed gives the same clip

#### Scenario: A model with a licence not accepted
- **WHEN** the recipe names MiniMax H3 and the server has not accepted its licence
- **THEN** that item is refused with the reason and the link, and the rest of the recipe can still be imported

### Requirement: What a recipe needs is installed with its dependencies

When a file's recipe needs models, LoRAs, voices or components the server lacks, the import SHALL show one plan resolved like a package manager:
what is missing and what it brings along (the files of its model set, the components and minimum versions its engine needs, the base model of a
LoRA, recursively and without duplicates), what is reused (matched by hash), sizes against free disk, licences to accept and tokens needed, and
whether it fits the machine. On the user's approval it SHALL install the plan through the existing downloads, verifying every file's SHA-256.
A file outside the catalog SHALL be downloaded only from its recorded address on an allowed host and in a safe format, after the user has seen it;
otherwise the user SHALL be asked for the file, matched by its hash. Licences SHALL never be accepted for the user.

#### Scenario: A clip whose model is missing
- **WHEN** a clip made with Wan 2.2 5B is dropped on a server without that model
- **THEN** the plan lists the Wan 2.2 5B set (model, text encoder, VAE) with sizes, the sd version it needs if the installed one is older, the
  free disk, and the capability verdict, and one action installs it all and then offers to make the clip again

#### Scenario: A LoRA from outside the catalog
- **WHEN** a recipe names a LoRA from `huggingface.co` with its hash and the server does not have it
- **THEN** the plan shows the host and the file, downloads it only after approval, checks the hash, and resolves its base model too

#### Scenario: No address
- **WHEN** a recipe names a LoRA with no recorded address
- **THEN** the plan asks the user to drop the file, and a dropped file with the same hash is accepted

#### Scenario: Wrong hash
- **WHEN** a downloaded file's SHA-256 does not match the recipe's
- **THEN** the file is deleted, the plan stops, and the reason names the file

### Requirement: The recipe respects privacy

The `metadata` setting (`full`, `dataset`, `basic`, `none`; server and project) SHALL decide what is written, and no setting SHALL write absolute
paths, user or host names, tokens, keys or the content of private sources. Export and share SHALL offer to strip it, and `veritmo strip` SHALL
remove it from a file.

#### Scenario: Nothing written
- **WHEN** a project has `metadata: none`
- **THEN** its outputs carry no `parameters`, no `veritmo.*` keys, and the pieces' audio checks still pass

#### Scenario: No paths
- **WHEN** a recipe is written for a picture made from a reference in `/home/user/private/face.png`
- **THEN** the recipe holds only the reference's hash and role, never its path or name

### Requirement: ComfyUI workflows are translated into scenes

A file or a workflow JSON made by ComfyUI SHALL be translated into a Veritmo scene for the known node patterns (text-to-image, image-to-image, LoRA
chains, Wan and LTX image-to-video), listing by name what could not be translated, without executing anything of the workflow; the models and LoRAs
it names SHALL go through the install plan, downloaded only from Veritmo's catalog or from an address the workflow carries on an allowed host, and
custom nodes SHALL never be installed.

#### Scenario: A ComfyUI picture with two LoRAs
- **WHEN** a PNG made by ComfyUI with a checkpoint, two LoRA loaders and a KSampler is dropped on Veritmo
- **THEN** a scene is offered with the same prompt, negative prompt, seed, steps, cfg, sampler, size and both LoRAs with their weights, and the plan
  lists any of those models that is missing

#### Scenario: A custom node
- **WHEN** the workflow uses a custom node Veritmo does not know
- **THEN** the scene is made from the rest, the report names the node and says the result will differ, and nothing is installed for it
