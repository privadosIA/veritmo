# Request for dashboards-lab: drop a picture or a video to open its recipe

From veritmo, 2026-12-11 (change `embed-generation-recipe`, phase 1). Every PNG and MP4 that Veritmo makes now says how it was made, and so do the pictures and
videos ComfyUI made (its API graph). The server opens them. Details in `docs/RECIPES.md`; the API is `POST /api/import/file` and `strip` on the artifacts.

## What changed in the API

- `POST /api/import/file`: the file as the body (`Content-Type: application/octet-stream`) or as the `file` part of a `multipart/form-data` form, up to 512 MB. Only a PNG or an MP4 is
  opened (read by its content, not its name): `415` for another file, `422` when it carries no recipe (`validation_failed`, with the reason). It creates nothing.
  The answer (`200`):
  - `source`: `veritmo` or `comfyui`; `kind`: `picture`, `clip` or `video`; `recipe` (Veritmo's, as it is); `parameters` (the text of the usual image tools).
  - `models`: every model the file names, with `state`: `present`, `missing` (`catalog_id` and `name` say which catalog entry installs it), `unknown` (not in the
    catalog) or `licence` (it needs the licence `licence`, which nobody accepted on this server).
  - `again`: a `scenes.yaml` that makes it again with the same settings and seed → send it as `yaml` to `POST /api/import/confirm` with an `id`, or show it.
    Empty when `refused` says why (a model with a licence that was not accepted, or a kind that cannot be made again yet).
  - `dataset`: the entry of a dataset → send it as `content` to `POST /api/import/preview` (with `project` and `output_mode`) to use it as an entry. Still given
    when `again` is refused.
  - `inputs`: pictures the file was made from that are not in it (an edit's source, a first frame): without them `differs` is true.
  - `report` and `differs`: for a ComfyUI graph, what was not translated.
- `GET /api/projects/{id}/artifacts/{path}?strip=true` (or `all`) serves a copy of a PNG or an MP4 **without** the recipe: use it for "share" and "download
  without metadata". The file in the project keeps its recipe.
- `GET /api/settings` has a new block `metadata: {level, source}` and `PUT /api/settings {metadata}` takes `full`, `dataset`, `basic` or `none` (empty removes it,
  the default is `full`). `metadata:` in a project's `scenes.yaml` is the same per project and wins.

## What the dashboard should do

- **Drop a file anywhere** (or an "Open a file" button) and send it to `POST /api/import/file`. Show what it says: the prompt and settings, and the list of
  models with their state. A model `missing` links to the models page (the catalog entry); a model with state `licence` shows the licence to accept the way the
  downloads dialog does (`accept_licence`), and until then the "make it again" button is disabled with `refused` as its reason.
- **Two buttons**: "Make it again" (confirm `again` as a new project, or as a scene of the open one by sending `dataset` to the preview) and "Use as a dataset
  entry" (`dataset` to `POST /api/import/preview`).
- For a ComfyUI file show `report` as a list of what will differ, and `inputs` as pictures the person has to give.
- In Settings, a selector "What a file carries" with the four levels of `metadata` and a line that says plainly that by default a file carries its prompts, and
  none writes a path, a user or a host.
- Where the dashboard offers to download or share a picture or a video, an option "without metadata" that adds `?strip=true`.

## Phase 2 (2026-12-12): every file, and installing what it needs

**Which files.** `POST /api/import/file` now opens, by content, the pictures (PNG, WebP), videos (MP4, MOV, WebM, MKV), **songs** (MP3, WAV, FLAC, Ogg/Opus), **3D models**
(GLB) and **graphics** Veritmo makes, and the `kind` of the answer says which: `picture`, `clip`, `video`, `song`, `model3d`, `graphic`, `piece` (a piece chopped from a song:
it cannot be made again, `refused` says to chop the song again). A final `video` is made again from the recipes of its parts. `GET …/artifacts/{path}?strip=true` works for all of them.
Only a file that is none of these gets `415`. The drop zone should accept any of them, not only pictures and videos.

**What the file needs.** When it needs models, LoRAs or programs this server lacks, the answer carries `install` (the plan) and `install_id`:

- `install.install[]`: what would be installed or upgraded — `name`, `size`, `files[]`, `licence` (to accept first), `token` (`huggingface` or `civitai` key missing), `for[]`,
  and for a file outside the catalog `outside: true` with its `host` (and `unverified` when there is no hash to check it against).
- `install.present[]`, `install.licences[{id, items, terms}]` (`terms`: `name`, `url`, `summary`, `commercial` and, where the licence has them, `version`, `territory`, `policy`, `policy_url` and `request`: every licence of the plan has them, so no catalog entry is needed to show it), `install.tokens[]`, `install.disk_bytes` / `free_bytes` / `fits`, `install.verdict` (`yes`, `tight`, `no`: how it runs on this machine),
  `install.notes[]`.
- `install.unresolved[{file, role, sha256, reason, action}]`: what cannot be resolved. `action: drop` means "ask the person for the file" (see the drop below); `none` means it is refused
  (a pickled `.ckpt`/`.pt`, a host that is not allowed).

**Show it as a list with a button "Install".** Before it, show what the person has to decide:

1. every entry of `install.licences` with its name and an accept check (the way the downloads dialog shows a licence) — the server **never** accepts a licence for anyone;
2. every item with `outside: true`: its `host` and file name, with a confirm check (the address is only followed when the person confirmed it);
3. the missing `tokens`, linking to where the keys are set.

`POST /api/import/install {install_id, accept_licences: [ids], confirm_urls: [urls], client?}` → `202 {downloads: [{id, item}], skipped: [{item, reason}]}`. Follow each download with
`GET /api/downloads/{id}` (the usual progress). Show `skipped` as it comes (a licence not accepted, an address not confirmed, a key missing, a program to install from the Environment page).
Every file is checked against its SHA-256; a download that fails for that says so in its `error`. When they finish, make the item again. The plan is kept one hour: `404` means open the file again.

**A model nobody can download.** For `unresolved` with `action: drop` show "Drop the file here": `POST /api/import/drop?install_id=…` with the file as the body (`application/octet-stream`). Any file with
the hash the recipe recorded is accepted under the recipe's name; another one gets `422`.

**Settings.** `GET/PUT /api/settings` has `import_hosts`: `GET` returns only the host names the person added (huggingface.co, civitai.com and github.com are always allowed and are not listed); `PUT {import_hosts: [...]}` replaces the list (`[]` empties it) and takes host names only, no scheme or path (`400` otherwise). Put it in the same page as
"What a file carries" with a line saying that an address recorded in a file is only followed on these hosts and after the person confirms it.

**Export without the recipe.** `GET /api/projects/{id}/export?format=zip&strip=true` (or `all`) leaves the recipe out of the `sources/` of the zip: use it for an "export without metadata" option. Another value is `400`.

**Details.** `install` and `install_id` come only when something is missing. `POST /api/import/drop` takes the file as the body with `Content-Type: application/octet-stream` (another type is rejected, as in `/api/import/file`). `POST /api/import/install` does not install programs: it lists them in `skipped` with the reason, so send the person to the Environment page.

The CLI does the same: `veritmo import <file> --install` (see `docs/RECIPES.md`, "Install what a file needs").
