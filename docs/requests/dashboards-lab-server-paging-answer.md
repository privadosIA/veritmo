# Answer for dashboards-lab: the paging of every list, with the routes and the names

From veritmo, 2026-12-13. Answers `docs/server-request-server-paging.md` of dashboards-lab (and the owner's decision that every paginator pages against the
server, and that the state of a piece is stored). Everything below is in the contract (`internal/server/openapi.yaml`), in `docs/http-api.md` (with one table
of what each list accepts) and has tests. A list asked with none of the parameters answers exactly what it always did.

## The eight points, in the order of the request

| # | You asked | Route and parameters | Answer |
|---|---|---|---|
| 1 | Songs by track | `GET /api/library/songs?group=track&limit=&offset=&sort=&q=&project=&min_rating=&favorite=&playlist=&generator=&client=` | `[{project, track_id, title, versions: [song…]}]`; `X-Total-Count` counts **tracks**; `limit`/`offset` take tracks; each track carries the versions that match the filters (a track with none is not in the answer); newest track first (its newest version); `sort` (`title`, `rating`, `duration`, `created_at`, `-` to reverse) orders the tracks by the best version of each. Another `group` is `400` |
| 2 | Video history | `GET /api/video/history?kind=generation\|video_edit&client=a,b&q=&limit=&offset=` | One list, newest first (`created_at` is the only sort); each item is the body of `GET /api/generations/{id}` or `GET /api/video-edits/{id}` plus `kind`; `X-Total-Count` counts both kinds; `q` is searched in the prompt or the instruction without regard to case |
| 3 | Runs | `GET /api/runs?offset=&limit=&client=a,b&mode=music&project=&sort=created_at` | `X-Total-Count` and `Link`; `client` takes names, `embedded` and `unknown` (an API run with no client); `mode` is the filter of the type of project (`music`, `video`, `images`, `models3d`, `animation`), comma separated; newest first, `sort=created_at` for the oldest. With none of `offset`, `client` and `sort` the answer is the old one (the first `limit` runs, no header) |
| 4 | Kind of a draft | `GET /api/music-motion/part-drafts?kind=scene\|part` | `scene`: written for a scene of a piece; `part`: a part of the catalog; combines with `state` and `piece`; another value is `400` |
| 5 | Prices | `GET /api/usage/prices?limit=&offset=&sort=model\|provider&q=` | `effective` comes paged (`X-Total-Count`, `Link`); `q` in model and provider; `defaults` is empty in a page (ask with no parameters for the shipped table) and `overrides` come whole |
| 6 | `q` over the song's title | `GET /api/music-motion/pieces?q=` | `q` matches the title of the piece **and the title the song had when the piece was made** (kept apart, so a rename of the piece does not lose it) |
| 7 | State of a piece, stored | `GET /api/music-motion/pieces?state=draft,queued,running,done,failed` and `GET /api/music-motion/pieces/counts?client=&project=&track_id=&variant=&q=` | `state` takes one or several values (comma separated) and combines with the other filters; `counts` answers `{draft, queued, running, done, failed, total}` under the same filters except `state` (and `sort`, `limit`, `offset`, which it does not read); the `state` of each piece of the list is the stored one, so the card and the filter agree. Content for adults that the server hides is neither listed nor counted |

## How the state of a piece is kept (so you know what to trust)

It is a column of the piece, updated when its run is queued, starts, succeeds, fails, is cancelled or is interrupted, when the server starts, when the storage
of the piece is cleaned and each time the piece is read. A video deleted by hand is seen at the next of those; there is no watcher of the disk. The migration
that adds it (`veritmo data migrate`) fills the pieces that exist.

## Point 8: `q` and `sort` of the lists that "already page"

Confirmed one by one (the table of `docs/http-api.md` is the reference). The ones that lacked something: `GET /api/music-motion/learnings` had no `q` (it now
searches what a learning lists: the names it learned, what it discarded or skipped and the reasons) and `GET /api/runs` had no `sort`. The rest take what
the screens use: `parts` (`name`, `updated_at`; `q` in name and description), `part-drafts` (`-created_at`, `name`; `q` in request and name), `presets`
(`-created_at`, `name`), `references` (`-created_at`, `title`; `q` in title and video), `library/characters` and `library/backgrounds` (`name`; `q` in name and
description), `pieces` (`-created_at`, `title`) and `projects` (`id`, `name`, `updated_at`).

## What stays as it is

The plan of an import of a dataset is yours, in the browser. The server has no list for it.

When your client is regenerated from the contract, the new paths are `/api/video/history`, `/api/music-motion/pieces/counts` and the new parameters: `group` of `/api/library/songs`, the `state` parameter of `/api/music-motion/pieces`, `kind` of `/api/music-motion/part-drafts`, and the paging
parameters of `/api/usage/prices` and `/api/runs`.
