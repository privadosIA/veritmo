# model-finder Specification

## Purpose
Looking for where a file that an import needs can be had, when the catalog does not know it and the file did not say, and offering what is already installed as an alternative, always for the person to choose.

## Requirements

### Requirement: The address of a missing file can be looked for on request

`POST /api/import/find {install_id, sources?}` SHALL answer, for each need of that plan that has no address, up to three suggestions from each site searched of places that hold a file with exactly that name, each saying where it comes from (`source`: `huggingface` or `civitai`). `sources` MAY be `["huggingface"]`, `["civitai"]` or both, in that order; any other name SHALL be `400`. Without `sources` the search SHALL be Hugging Face and then, only for the files it found nothing for and only in an edition that downloads from Civitai, Civitai. Only the name of the file SHALL be sent to either site, and only when the call is made. A suggestion SHALL NOT be downloaded, chosen or written into any project by the call: it goes through `POST /api/import/plan {urls}` with its licence, host and hash checks as an address typed by hand. When a site cannot be reached, a source is not available in this edition, or `import_search` is off, the list SHALL be empty with a note, never an error. An unknown or expired `install_id` SHALL be `404`.

#### Scenario: Two files of an LTX workflow
- **WHEN** the plan has `ltx-2.3-22b-distilled-fp8.safetensors` and `ltx-2.3-22b-distilled-lora-384-1.1.safetensors` with no address and `find` is called
- **THEN** the first has a suggestion in `Lightricks/LTX-2.3-fp8` marked official and the second one in `Lightricks/LTX-2.3`, each with its licence and size

#### Scenario: A name nobody has
- **WHEN** no repository of the sites searched holds a file of that name
- **THEN** its list is empty with a note, and the person can still give an address or drop the file

#### Scenario: No connection
- **WHEN** a site searched cannot be reached
- **THEN** its lists are empty and the note says the site could not be reached

#### Scenario: Hugging Face has it
- **WHEN** `find` is called without `sources` and Hugging Face has the file
- **THEN** the suggestions are Hugging Face's and Civitai is not asked

#### Scenario: Hugging Face has nothing and Civitai does
- **WHEN** `find` is called without `sources`, Hugging Face has no file of that name and the edition downloads from Civitai
- **THEN** the suggestions come from Civitai with `source: "civitai"`, its page, its type and `needs_key: true`

#### Scenario: The person chooses
- **WHEN** `find` is called with `sources: ["civitai"]`
- **THEN** only Civitai is searched, even if Hugging Face has the file

#### Scenario: The public edition
- **WHEN** `sources` names `civitai` in the public edition
- **THEN** the list is empty with a note that this edition does not download from Civitai, and nothing is sent to Civitai

#### Scenario: A censored server
- **WHEN** Civitai answers a model marked for adults and the server hides adult content
- **THEN** that model is not suggested

### Requirement: An installed equivalent is offered, never applied

A need whose file belongs to a family of which the catalog has an installed entry (LTX 2.3, MiniMax H3, Wan) SHALL carry in the plan an `alternatives` list with that entry, `differs: true` and a note of what differs. Using it SHALL be an explicit request (`POST /api/import/plan {use}`) and SHALL rewrite that need to the entry's files; no alternative SHALL be applied by default.

#### Scenario: The fp8 checkpoint and the installed Q4
- **WHEN** a workflow names the fp8 checkpoint and the Q4 GGUF of the same engine is installed
- **THEN** the plan offers the installed entry with a note that it is a smaller quantisation, and the project is made with it only when the person chooses it

### Requirement: A file from Civitai needs the key

A file whose address is on `civitai.com`, however it reached the plan, SHALL carry `token: civitai` in the plan, so that installing it without the key is skipped with the reason instead of failing at the download.

#### Scenario: A suggested Civitai address
- **WHEN** the person sends a Civitai suggestion as `urls` and no Civitai key is set
- **THEN** the item has `token: civitai` and `install` skips it saying the key is needed
