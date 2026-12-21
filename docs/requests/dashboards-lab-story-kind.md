# Request to dashboards-lab: the kind `story` and `client` when importing

From the server (change `add-story-kind-and-import-client`). Two things reach the dashboards.

## 1. Stories are a kind you can filter

A project that has the story of a film (see [STORY_TO_FILM.md](../STORY_TO_FILM.md)) is listed with `kind: "story"` in `GET /api/projects` and `GET /api/storage`, and `GET /api/projects?kind=story` keeps only those. `kind=` takes a comma list of `story`, `generation`, `image_edit`, `video_edit` and `model_generation` (any other value is a `400` that names them); a managed kind lists the managed projects without `managed=include`; it combines with `client`, `q` and the paging as an AND.

The kind is derived by the server from the project's `story/` folder, so the dashboard never sets it: it appears when the story is written (`POST .../story`) or when a package that brings one is imported, it stays through every save of the project, and it goes with `DELETE .../story`. A duplicate of the project does not carry the story, so it is not one. The project stays `mode: video` and keeps its `client`.

**The owner's instruction on how to apply it**: it is a new filter, so it must be applied in **every window where those lists appear** and in **every associated dashboard**, not in one only. That is: wherever projects (or the storage of the projects) are listed, searched or chosen, offer the same shared selector of kinds (like the one of modes and of clients) and show the tag «historia» on the rows that have `kind: "story"`. Keep the selector in the one shared component so a window cannot forget it.

Needs `veritmo data migrate` on the server (the column is `projects.has_story`). A server without this change ignores the unknown `kind` parameter and lists every project, so look at `kind` of the rows (or at the server's `openapi.yaml`) before trusting the filter.

## 2. `client` when importing

`POST /api/import/confirm` takes `client` in the body and `POST /api/import/package/confirm` takes `client` in the query (the same name rule as `POST /api/projects`: `^[a-z0-9-]{1,32}$`; `422` and nothing created when it is not). It is written as `client:` in the new project's `scenes.yaml`, so the project is listed with your client and is found with `?client=`. Until now an imported dataset was `embedded`. Send your own client name on every import. A package that already carries a `client:` keeps it unless you name one.

## Samples

`GET /api/projects?kind=story`:

```json
[{"id": "film", "name": "film", "mode": "video", "scene_count": 7, "client": "dashboard-full", "kind": "story"}]
```
