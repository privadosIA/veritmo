# comfyui-workflow-import Specification

## Purpose
A ComfyUI workflow saved as a .json file can be opened in Veritmo like the pictures that carry the same graph: it is read by its content, translated to a scene to make it again or to use as a dataset entry, and the files that are not a workflow, or are one that cannot be read, are refused with a message that says why.

## Requirements

### Requirement: A ComfyUI workflow saved as JSON is opened like the picture that carries it

`POST /api/import/file` SHALL read a file that is JSON by its content (its first character, after a byte-order mark and blanks, is `{` or `[`), whatever its
name or `Content-Type`. When it is the API graph of a ComfyUI workflow (an object whose keys are node ids, each with a `class_type` and its `inputs`, or
`{"prompt": graph}` with an optional editor graph as `workflow`), it SHALL answer what it answers for a picture that carries the same graph: `source:
comfyui`, `kind`, `models`, `report`, `differs`, `inputs`, `again`, `dataset` and `install`. It SHALL create nothing and keep the limit of 512 MB.

#### Scenario: The API graph of a text-to-image workflow
- **WHEN** a `.json` with the API graph of a checkpoint, two prompts, an empty latent, a KSampler, a VAE decode and a save is sent as `application/octet-stream`
- **THEN** the answer is 200 with `source: comfyui`, the model with what this server has of it, a `report` and an `again` equal to those of a PNG carrying the same graph

#### Scenario: The graph wrapped as prompt
- **WHEN** the file is `{"prompt": <graph>, "workflow": <editor graph>}`
- **THEN** the `prompt` is translated and the `workflow` only supplies the addresses of the models

### Requirement: A workflow in the editor format asks to be saved again in API format

A JSON with `nodes` and `links` lists (what the Save button of ComfyUI writes) SHALL be converted to the API graph and opened like an API workflow.
Widget values SHALL be named from the widget table of their node class. Links SHALL be rebuilt. Reroute, Primitive, muted, bypassed,
converted-widget, group and subgraph nodes SHALL be resolved. A node class with no widget table SHALL keep its links. When the translation needs its
values, that node SHALL be reported. A node whose widget count does not match its table SHALL be reported as unreadable and never read by guess. Only
a JSON that is neither format SHALL be refused.

#### Scenario: An editor workflow opens
- **WHEN** a `.json` with `nodes` and `links` of a text-to-image workflow that Veritmo translates is sent
- **THEN** the answer has `source: comfyui`, `again` with the scene, and the same prompt, seed, steps, cfg, sampler, size and models as its API export

#### Scenario: Twins give the same scene
- **WHEN** each API golden and its editor-format twin are translated
- **THEN** both give the identical scene

#### Scenario: Plumbing
- **WHEN** an editor workflow has Reroutes, a Primitive feeding two seeds, a muted preview node and a bypassed LoRA loader
- **THEN** the Reroutes are followed, both seeds take the Primitive's value, the muted node is dropped, the LoRA is not applied, and the scene is made

#### Scenario: A subgraph
- **WHEN** the sampler and its encoders are inside a subgraph
- **THEN** the subgraph is expanded and the scene is the same as without it

#### Scenario: An editor workflow that names models
- **WHEN** a `.json` with `nodes`, `links` and models with an address inside a subgraph is sent
- **THEN** the subgraph is expanded, the scene is in `again`, and the `install` plan has each model and its address

#### Scenario: The editor format
- **WHEN** a `.json` with `nodes` and `links` and no model with an address is sent
- **THEN** it is converted and opened like its API export, not refused

#### Scenario: A table that does not match
- **WHEN** a node has more widget values than its table names
- **THEN** that node's settings are reported as unreadable, its links are kept, and nothing is read by position

### Requirement: Any other JSON is refused in words

A JSON that is not a ComfyUI graph (a dataset, a `scenes.yaml` written as JSON, a list, broken JSON) SHALL be refused with `415` and a message that says what is
accepted. A graph larger than 4 MiB SHALL be refused with `422` without being loaded whole.

#### Scenario: A dataset
- **WHEN** a JSON that is not a ComfyUI graph is sent
- **THEN** the answer is 415 and says that Veritmo opens a workflow saved with «Save (API format)»

### Requirement: The models of a workflow are downloaded under their licences

A model that a workflow names with an address SHALL go through a licence check before it is downloaded. The licence SHALL be read from the model's page on
Hugging Face; a permissive licence SHALL be shown in the plan and need no acceptance; any other licence, a licence that cannot be read and any other host SHALL
need the person's acceptance first (`licence` of the item, with its name and link), and a model that Hugging Face gates SHALL need the key of the person's account. Nothing SHALL be
downloaded from an address the person has not confirmed, nor under a licence they have not accepted. A LoRA SHALL be installed in the LoRAs folder by its role in the workflow.

#### Scenario: A permissive and a restrictive licence
- **WHEN** a workflow names a model under Apache-2.0 and another under a licence of its own, and the plan is installed without accepting
- **THEN** only the Apache-2.0 model is downloaded, and the other is skipped with the reason that its licence has not been accepted

#### Scenario: A licence that cannot be read
- **WHEN** the model's page cannot be read
- **THEN** its licence is unknown and is asked for, never taken as accepted

#### Scenario: A LoRA whose name does not say so
- **WHEN** a model named with the directory `loras` is installed
- **THEN** it goes to the LoRAs folder

### Requirement: A model downloaded from a workflow is labelled and can be deleted

A model downloaded from the address a workflow named SHALL be recorded beside the file (where it came from, the address and the licence), and `GET /api/assets` SHALL list
it with `origin: comfyui`, its `licence` and `licence_url`. A model installed any other way SHALL have none. `DELETE /api/assets/{kind}/{name}` SHALL remove the record with the model.

#### Scenario: Label and delete
- **WHEN** a model is downloaded from a workflow, listed, and then deleted
- **THEN** the listing shows `origin: comfyui` and its licence, and after the delete neither the model nor its record is left

### Requirement: The files of the engine a workflow leaves out are completed from the installed one

When a ComfyUI workflow is made into a scene whose animation is LTX 2.3 or MiniMax H3, the files of that engine that the workflow does not name (the VAEs, the text encoder, the connectors) SHALL be completed from the installed entry of the catalog, as the project of a story does, and what the workflow names SHALL stay as it names it. A checkpoint or LoRA that the workflow names and that is not installed SHALL NOT be replaced: it SHALL remain a need of the install plan. With the engine not installed the preview SHALL say so.

#### Scenario: An LTX workflow that names two files
- **WHEN** a workflow names `ltx-2.3-22b-distilled-fp8.safetensors` and a LoRA, and LTX 2.3 is installed
- **THEN** the scene has the engine's VAE, audio VAE, text encoder and connectors filled, the two named files are needs of the plan, and nothing says the VAE is missing

#### Scenario: The engine is not installed
- **WHEN** the same workflow is opened and LTX 2.3 is not installed
- **THEN** the report names the engine to install

### Requirement: The model files a workflow names get their path on this machine

The scene that a ComfyUI workflow becomes (`again`) SHALL give the model files the graph names by their bare names the path they have on this machine (a file of the catalog where the catalog puts it, any other under `models/`, LoRAs under `models/loras/`), so that the project passes the validation of the confirmation once the files are installed. A name that already has a folder SHALL stay as it is. The answer SHALL list what it wrote in `notes`.

#### Scenario: A checkpoint that is installed
- **WHEN** a workflow names a checkpoint that the catalog knows and that is installed
- **THEN** `again` has its path under `models/` and the confirmation creates the project

### Requirement: ComfyUI coverage is measured on a corpus

A test SHALL translate a corpus of real workflows in both formats and write a coverage document that lists, per workflow, whether it was translated
whole or in part and which nodes were missing, and every node class with how many workflows use it and whether Veritmo knows it. The workflows kept in
the repository SHALL be only those whose licence allows it.

#### Scenario: The report
- **WHEN** the corpus test runs
- **THEN** `docs/COMFYUI_COVERAGE.md` lists each workflow with its result and the node classes ordered by use

### Requirement: The common custom nodes are translated

The translator SHALL know the loaders and savers of Video Helper Suite, the frequent KJNodes, IPAdapter (as a reference picture where the engine
takes one) and the ControlNet preprocessors that map to Veritmo's control inputs. Each one SHALL have a widget table and a golden test. A node with no
Veritmo function SHALL be reported with its effect.

#### Scenario: A video workflow with Video Helper Suite
- **WHEN** a workflow loads a video with `VHS_LoadVideo` and saves with `VHS_VideoCombine`
- **THEN** the video is asked for as the input, the frame rate and format of the combine are kept, and the scene is made
