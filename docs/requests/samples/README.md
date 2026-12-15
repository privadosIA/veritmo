# Samples for the mock of the videoclip screens

Real answers of the server (a 5-piece song, "lluvia": 3 pieces of "Verse 1" and 2 of "Chorus", LTX-2.3 at 768x416, 25 fps), made on 2026-12-10 with `continuity: continuous`.

- `chop-project-continuous.json`: the answer of `POST /api/projects/{id}/songs/{track}/{variant}/chop/project` with `{"continuity": "continuous", "dry_run": true, "lyrics": "none"}` (`200`; a real creation answers `201` with the same fields plus `id`). (Made before `chain_clips` existed: the pieces of a real answer also carry `chain_clips`, and a piece that starts again because the chain was long adds a line to `warnings`.) Piece 1 and piece 4 start a chain (`cast: "Evan"`, no `continues`); pieces 2, 3 and 5 carry `continues` (the scene they go on from).
- `scenes-depends-on-retouch.json`: `parsed.scenes` of `GET /api/projects/{id}/config` for the created project, only the scenes that show each case (`p001a`: `retouch`, the first of a chain; `p001b`: `depends_on` inside a piece; `p004a`: `retouch`; `p005a`: `depends_on` across pieces, on the last clip of the piece before), and `defaults.retouch`.

## Errors

Every refusal is `{"error": {"code": "validation_failed", "message": "<text>"}}` with status 422. There is no separate `reason` field: the text is the reason, and a config that breaks several rules lists them all in one `message`, one per line, each starting `config: scene "<id>": `. The texts the screens need:

| Case | Where | message |
|---|---|---|
| A member has no picture | `chop/project` with cast or continuous | `the cast member "<name>" has no reference picture yet: generate it or upload yours` |
| Pictures not approved | the same | `the reference pictures of the cast are not approved yet: look at them and approve them` |
| No treatment | the same | `continuity <cast or continuous> needs the treatment of the video: write it and its cast first` |
| No editing model | the same | `no editing model is installed that fits this machine: add FLUX.1 Kontext or Qwen-Image-Edit in Models` |
| Unknown continuity | the same | `continuity "<x>" is not look, cast, continuous or keyframes` |
| `depends_on` with its own picture | saving a config (`PUT /api/projects/{id}/config`) or a run | `config: scene "p001b": depends_on takes the first picture from the scene it goes on from: it cannot have image, clip, init_image, a motion graphic or a Blender scene` |
| `depends_on` with `end_image` or `references` | the same | `config: scene "p001b": depends_on cannot be combined with end_image or references` |
| `retouch` with another picture or `depends_on` | the same | `config: scene "p001b": retouch draws the first picture of the scene: it cannot have image, clip, init_image, depends_on, a motion graphic or a Blender scene` |
| `depends_on` of a scene that is not before, not animated or not made from a picture | the same | `config: scene "<id>": depends_on "<other>" must be a scene before this one` / `... must be an animated scene (animate: true) made from a picture, not a clip, a motion graphic or a Blender scene` / `... is not a scene of the project` |

Creating a project (`POST /api/projects`) does not validate the YAML; saving the config and running do.
