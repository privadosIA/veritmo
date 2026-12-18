# generator-import Specification

## Purpose
TBD - created by archiving change import-every-generator. Update Purpose after archive.

## Requirements

### Requirement: Pictures made with A1111, Forge or SD.Next open as a scene

A picture whose `parameters` text is in the A1111 format SHALL open with `source: a1111` and a scene with:
- its prompt and negative prompt;
- its steps, sampler and schedule, CFG, seed and size;
- its base model and VAE, found by name and short hash;
- its LoRAs taken out of `<lora:name:weight>` tags with their weights;
- its embeddings as models to find.

`Denoising strength` without hires fix SHALL make it image-to-image and ask for the input picture. Hires fix SHALL map to Veritmo's upscale-and-refine
when it has one, and SHALL be reported as approximated otherwise. ADetailer, ControlNet units, hypernetworks and unknown keys SHALL be reported with
their effect. A ControlNet unit whose module exists in Veritmo SHALL ask for its picture.

#### Scenario: A Civitai picture
- **WHEN** a PNG with "a castle <lora:detail:0.6>\nNegative prompt: blurry\nSteps: 30, Sampler: DPM++ 2M, Schedule type: Karras, CFG scale: 6, Seed: 7,
  Size: 832x1216, Model hash: abcdef1234, Model: juggernaut, ADetailer model: face_yolov8n.pt" is opened
- **THEN** the scene has the prompt "a castle", the LoRA `detail` at 0.6, those settings, the model found by `abcdef1234`, and the report says the
  faces will not be redrawn

#### Scenario: img2img
- **WHEN** the text has `Denoising strength: 0.4` and no hires fix
- **THEN** the scene is image-to-image with strength 0.4 and the input picture is asked for

### Requirement: Pictures made with SwarmUI or InvokeAI open as a scene

A picture with SwarmUI's `sui_image_params` SHALL open with `source: swarmui`, and one with InvokeAI's `invokeai_metadata` with `source: invokeai`.
Each SHALL map its prompt, negative prompt, model, seed, steps, CFG, size, LoRAs with weights and init picture with its strength, and SHALL report what
has no equivalent.

#### Scenario: SwarmUI
- **WHEN** a PNG carries `sui_image_params` with a model, two LoRAs and an init image at creativity 0.5
- **THEN** the scene has the model, both LoRAs with their weights, image-to-image at 0.5, and the input picture is asked for

#### Scenario: InvokeAI
- **WHEN** a PNG carries `invokeai_metadata`
- **THEN** the scene has its prompt and settings and the model found by its hash

### Requirement: Models are found by hash as well as by name

The server SHALL keep an index of the SHA-256 and the AutoV2 (first 10 hex characters) of the installed model files, updated in the background when
a file's size or time changes. A model that a file names SHALL be matched by name, then full hash, then AutoV2, then the catalog's known hashes. A
model not found SHALL be listed with its name, its hashes and the Civitai version id when the file gives one. In the private edition it SHALL be
offered for download under its licence. In the public edition it SHALL be named with a sentence saying this edition does not download from Civitai,
and nothing SHALL be fetched.

#### Scenario: A renamed model
- **WHEN** a picture names `Model: jugger_v9` with `Model hash: abcdef1234` and the installed file `juggernautXL_v9.safetensors` has that AutoV2
- **THEN** the model is found as installed

#### Scenario: Not installed, public edition
- **WHEN** the model is not installed nor in the catalog and the file gives a Civitai version id
- **THEN** the plan lists it with its name, hash and id, says the public edition does not download it, and makes no request

### Requirement: What is not translated is said with its effect

Every opened file SHALL report each part that was not translated, approximated or needs an input as an entry with the part, what it was and what the
result will lack or how it will differ. The person SHALL be able to save a redacted file of the untranslated parts: the node classes, settings and
extensions with how many times each appears, with no prompt, file name or path. The server SHALL NOT send it anywhere.

#### Scenario: The effect is said
- **WHEN** a workflow has `KSamplerAdvanced` with `start_at_step: 10`
- **THEN** the report has an entry saying it was approximated and the whole run is sampled

#### Scenario: The file to send
- **WHEN** the untranslated parts are saved
- **THEN** the file lists the unknown node classes and keys with their counts and contains no prompt, file name or path

### Requirement: An opened file can be kept as a template

The scene made from an opened file SHALL be able to be saved as a named template whose prompt, negative prompt and input pictures are left to fill,
and whose other settings are fixed. A template SHALL be listed and applied to a project with new values to make a new scene.

#### Scenario: Reuse a workflow
- **WHEN** an opened LTX image-to-video workflow is kept as the template "ltx-i2v" and applied with another picture and prompt
- **THEN** the new scene has the template's model, settings and LoRAs with the new picture and prompt
