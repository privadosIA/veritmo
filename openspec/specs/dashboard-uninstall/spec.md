# dashboard-uninstall Specification

## Purpose
This capability defines how the dashboard uninstalls an installation made by `veritmo setup`: the server tells what the folder it runs in holds (programs and libraries, models, and what the person owns), plans a removal that touches nothing, and removes exactly the plan that was confirmed, in three ways (everything, only the models, a chosen set). The person's data is never removed unless they remove everything, tick it and type the word. A removal that touches a program stops the server and a helper started apart finishes it. The dashboard shows it in four screens.

## Requirements

### Requirement: The server says what is installed, in groups

`GET /api/install` SHALL answer what the install record of the server's folder holds, in the groups *programs*, *models* and *data*, with the size of each, and SHALL never list what was in the folder before the first install.

Answer (200):

```json
{
  "installed": true,
  "dir": "/home/ana/Veritmo",
  "mode": "native",
  "version": "0.1.0",
  "groups": [
    { "id": "programs", "size_bytes": 3200000000, "items": [
        { "key": "archive/sd/cuda", "name": "sd (CUDA)", "kind": "archive", "size_bytes": 610000000, "files": 12 } ] },
    { "id": "models", "size_bytes": 11800000000, "items": [
        { "key": "model/sd-1-5/", "name": "Stable Diffusion 1.5", "kind": "model", "size_bytes": 4000000000, "files": 1, "features": ["pictures.sd15"] } ] },
    { "id": "data", "size_bytes": 920000000, "items": [
        { "path": "projects", "size_bytes": 820000000 }, { "path": "models/mi-modelo.safetensors", "size_bytes": 100000000 } ] }
  ],
  "total_bytes": 15920000000,
  "server": { "pid": 4242 },
  "launchers": ["Veritmo.app"]
}
```

`installed` is false (and `groups` empty) when the server does not run from an install of the setup (`mode` is `docker` for a Compose stack); the plan and the removal then answer 409 `no-record` (or `unsupported` for Docker). `name` is the catalog's name for a model and the component's name for a program. `features` are the features of the setup that need the item.

#### Scenario: A person who installed the essentials
- **WHEN** the dashboard asks `GET /api/install`
- **THEN** the models group holds the four essential models with their sizes, the programs group their engines, and the data group the projects and the database, never a name that was in the folder before the install

#### Scenario: A checkout of a developer
- **WHEN** the server runs without an `install-record.json` in its folder
- **THEN** `installed` is false and nothing else is claimed

### Requirement: A plan says what a removal would do and touches nothing

`POST /api/install/uninstall/plan` SHALL take the way to remove and answer what would happen, without writing anything.

Request:

```json
{ "mode": "all | keep-programs | custom", "keys": ["model/sd-1-5/"], "with_data": false }
```

`keys` is read only with `custom`. `keep-programs` is every item whose key starts with `model/`. `with_data` is read only with `all`.

Answer (200):

```json
{
  "plan_id": "9c1e…",
  "mode": "keep-programs",
  "items": ["model/sd-1-5/"],
  "files": 3,
  "freed_bytes": 4000000000,
  "kept": [ { "path": "models/x.gguf", "why": "it was changed after it was installed" } ],
  "data": [ { "path": "projects", "size": 820000000 } ],
  "data_deleted": false,
  "everything": false,
  "icons": [],
  "stops_server": false
}
```

`stops_server` is true for `all` and for any removal that includes a programs item. `kept` is why each file stays; `data` is what the person owns in the folder (it is listed in every plan so the screen can say "this stays"); `data_deleted` is true only for `all` with `with_data`.

#### Scenario: Keep the programs
- **WHEN** the plan is asked with `keep-programs`
- **THEN** only `model/…` items are in it, `stops_server` is false and the programs, the libraries and the data are not mentioned as removed

#### Scenario: A model the person put there
- **WHEN** the models folder holds a file the setup did not install
- **THEN** it is in `data`, never in `items` or `files`, whatever the mode

### Requirement: The removal does exactly the plan that was confirmed

`POST /api/install/uninstall` SHALL take the body of the plan plus the `plan_id` it answered, and SHALL do that plan and nothing else.

Request: the body of the plan and

```json
{ "plan_id": "9c1e…", "confirm_text": "delete my data" }
```

`confirm_text` is required only with `with_data: true` (`delete my data` or `borrar mis datos`).

Answers:

- **200** `{ "state": "done", "removed_files": 3, "freed_bytes": 4000000000, "kept": [ … ] }` for a removal that does not stop the server (the server goes on).
- **202** `{ "state": "scheduled", "result_file": "<config>/veritmo/last-uninstall.json" }` for one that does: the server answers, stops, and a detached helper removes it; the page can no longer ask the server.
- **409** `{ "error": { "code": "plan-changed", … }, "plan": { … } }` when what the folder holds is not what the plan said (the new plan comes in the answer).
- **409** with `code` `busy` (a run is queued or running, or a setup install is active in the folder), `no-record`, `unsupported` (an install made with Docker) or `not-installed`.
- **400** `confirm_required` when `with_data` has no right `confirm_text`; **400** `invalid_request` for a mode that is not one of the three or `with_data` outside `all`.

#### Scenario: The folder changed after the plan
- **WHEN** a file of the plan was changed between the plan and the confirmation
- **THEN** nothing is removed and the answer is `plan-changed` with the new plan

#### Scenario: Data needs the typed word
- **WHEN** `all` with `with_data: true` arrives without `confirm_text`
- **THEN** the answer is 400 `confirm_required` and nothing is removed

#### Scenario: Models only
- **WHEN** `keep-programs` is confirmed
- **THEN** the models are removed in the server, the answer is 200 and the server keeps running

#### Scenario: Everything
- **WHEN** `all` is confirmed
- **THEN** the answer is 202, the server stops, the helper removes every item, the launcher and the files of the setup, and the folder if it ends empty, and `last-uninstall.json` says what it did

### Requirement: The dashboard shows four screens

`dashboard-full` SHALL offer the uninstall in four screens, reached from Settings (*Manage the installation*), that follow the API above. (This is the work of `dashboards-labs`; the API does not depend on it.)

1. **What is installed**: the three groups, closed, each with its size and the number of items; opening one lists the items with their sizes; the data group says in plain words that it is the person's and is not removed unless they choose it.
2. **What do you want to do**: three choices — *Remove everything* (programs, libraries and models; the data stays unless ticked), *Keep programs and libraries, remove the models* and *Choose what to remove* (the items, ticked) — and, only under *Remove everything*, a box *Also delete my data* off by default, with the warning that it cannot be undone.
3. **Confirm**: what the plan says (what is removed, the space it frees, what stays and why, whether the server stops) and, with the data box, the word to type; the button is named for the action (*Remove*), not *OK*.
4. **The end**: for a removal that does not stop the server, what was removed and the space freed; for one that does, a screen shown before the call that says the page will stop answering, and where `last-uninstall.json` is.

#### Scenario: Cancelling
- **WHEN** the person leaves the screens before confirming
- **THEN** nothing was written: only the plan was asked
