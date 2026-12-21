# Request to dashboards-lab: look for a missing file, and the animation an import now brings

From the server (change `import-complete-animation-and-find-models`). The owner could not import two things that now work on the server; two of the three points below need the dashboard.

## 1. «Buscar» on each file the plan is missing

Today, for a file the plan cannot resolve (`install.unresolved[]` with `action: "drop"`, "…the file did not say where to get it") the dashboard shows «¿Dónde está?» with a field for an address. Add a **«Buscar»** button on each of those files (and one for all of them):

- `POST /api/import/find {install_id}` → `{install_id, needs: [{file, role, suggestions: [{url, repo, official, licence, gated, size}], note}]}`. It asks Hugging Face **only when called** (never while the plan is shown) and only the file's name leaves the machine. Up to three suggestions per file, the publisher's own repository first.
- Show each suggestion with its repository, **«oficial»** when `official` is true (and the `note` when none is: «son copias de otras personas»), the licence, the size and a lock when `gated`. Choosing one **does not download anything**: put its `url` in the same field «¿Dónde está?» and send it as `urls` to `POST /api/import/plan`, the call you already make for a typed address (host, licence and hash checks are the same, the person still confirms the host and accepts the licence).
- When the list is empty show `note` (nobody has a file of that name, no connection, or the search is off) and keep the field for the address and the option to drop the file.
- `PUT /api/settings {"import_search": false}` turns the lookup off (`GET /api/settings` gives `import_search`); offer it in Settings, next to the allowed hosts. With it off, hide the button or show the note.

## 2. The equivalent that is already installed

For a checkpoint of LTX 2.3, MiniMax H3 or Wan 2.2 the plan cannot get, `install.unresolved[].alternatives` lists the installed build of the same family: `{catalog_id, name, file, differs: true, note}`. Show it next to «Buscar» as **«Usar el que tienes: <name>»** with `note` (it says what is different: a Q4 instead of the fp8 checkpoint, so the clip will not come out the same). Choosing it is a request, never a default: `POST /api/import/plan {install_id, use: {"<file>": "<catalog_id>"}}`; the answer's `install` no longer lists the file and `again` is the scenes.yaml with the installed path, which is the one to confirm (`POST /api/import/confirm`) from then on.

## 3. What an import brings now (nothing to build, but it changes what you show)

- **The preview of a dataset with `Motion:`** writes `defaults.animate` in `yaml` with the animation engine of this machine, and `warnings` lists each field it wrote (`defaults.animate.<field> was not set: <path>`). Show those warnings as «se ha puesto…». With no engine installed the example stays commented, `warnings` says which to install, and `POST /api/import/confirm` refuses with the same words in `422`: show the message, do not rephrase it.
- **`POST /api/import/file` of a ComfyUI workflow**: `plan.again` now has the **path** of every model the graph names (before, bare names that the confirmation could not find, which is why «Crear el proyecto» failed with `does not exist: stat …/projects/<id>/<file>`), and for LTX 2.3 / MiniMax H3 the files of the engine that the graph never carries. `plan.notes` lists what the server wrote or says the engine is not installed: show it with the report. **If the dashboard added `models/` to those names itself, stop: they come with it.**

Samples: the story dataset the owner imports is `deploy/story-to-film/importar-nuevos/historia-prompts-nuevos-dataset.json`.
