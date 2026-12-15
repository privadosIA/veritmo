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

A JSON with `nodes` and `links` lists (what the Save button of ComfyUI writes) cannot be made again, because its widgets are by position and not by name. When it names
models with an address (`properties.models` of its nodes or of the nodes of its subgraphs) `POST /api/import/file` SHALL answer `200` with `source: comfyui`,
`kind: workflow`, the `models` it names, the `install` plan to download them, no `again` or `dataset`, and `refused` saying why. When it names none it SHALL be refused
with `422` and a message that says to save it again with «Save (API format)».

#### Scenario: An editor workflow that names models
- **WHEN** a `.json` with `nodes`, `links` and models with an address inside a subgraph is sent
- **THEN** the answer is 200 with `kind: workflow`, a non-empty `refused`, no `again`, and an `install` plan with each model and its address

#### Scenario: The editor format
- **WHEN** a `.json` with `nodes` and `links` and no model with an address is sent
- **THEN** the answer is 422 and its message names «Save (API format)»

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
