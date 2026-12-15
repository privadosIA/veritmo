# server-side-paging Specification

## Purpose
What the server answers so that a dashboard pages every list against it, with the search, the sort and the filters of the screen done by the server and the total in `X-Total-Count`, and never reads a list whole to cut it itself.

## Requirements

### Requirement: The songs can be paged by track

`GET /api/library/songs` SHALL accept `group=track` (and answer `400` naming the values for any other). With it the page SHALL count tracks, not songs: `limit` and `offset` take tracks, `X-Total-Count` holds how many tracks match, and each item SHALL be `{project, track_id, title, versions}` with every version of the track that matches the filters, in the order the songs have without `group`. The tracks SHALL come newest first (the newest version of each) unless `sort` says another order; `q`, `project`, `client`, `min_rating`, `favorite`, `playlist` and `generator` SHALL apply to the versions, and a track with no version that matches SHALL NOT appear. Without `group` the list SHALL answer exactly what it answered before.

#### Scenario: A track with three versions is one item

- **WHEN** a project has a track with three versions and `GET /api/library/songs?group=track&limit=10` is asked
- **THEN** the track is one item with its three versions inside, and `X-Total-Count` counts it once

#### Scenario: A filter that keeps one version

- **WHEN** `group=track&min_rating=4` is asked and one of the three versions of a track has four stars
- **THEN** the track comes with that version only, and the other tracks with no such version are not in the answer or in the total

#### Scenario: The second page of tracks

- **WHEN** there are 25 tracks and `group=track&limit=10&offset=10` is asked
- **THEN** the answer has tracks 11 to 20, with all their versions, and `X-Total-Count: 25`

### Requirement: The generations and the video edits have one history

`GET /api/video/history` SHALL answer, in one list that can be paged (see `api-listing`), the generations and the video edits together, newest first by `created_at` (the only sort), with `client` (comma separated) and `q` (searched in what each of them is searched by on its own route). `kind` SHALL be `generation` or `video_edit` (`400` for any other) and keep only that kind. Every item SHALL carry `kind` and the body its own route (`GET /api/generations`, `GET /api/video-edits`) answers for it, and `X-Total-Count` SHALL count both kinds under the filters. What the server does not show (content for adults on a server that hides it) SHALL be left out and not counted, as in the lists of each kind.

#### Scenario: Two kinds in the order they were asked for

- **WHEN** a generation made at 10:00 and a video edit made at 10:05 exist and `GET /api/video/history` is asked
- **THEN** the video edit comes first, each item says its `kind`, and `X-Total-Count` is 2

#### Scenario: One kind

- **WHEN** `GET /api/video/history?kind=video_edit` is asked
- **THEN** only video edits come back, and the total counts only them

### Requirement: The runs can be paged and filtered by client

`GET /api/runs` SHALL accept `offset` next to the `limit`, `project` and `mode` it has, and `client` (one or several, comma separated), and SHALL answer `X-Total-Count` with how many runs match all the filters. The runs SHALL come newest first, and `sort` SHALL accept `created_at`. A request with none of `offset`, `client` and `sort` SHALL answer exactly what it answered before, the runs filtered by `mode` and `limit` as they were counted.

#### Scenario: The music runs of one dashboard

- **WHEN** `GET /api/runs?mode=music&client=music-studio&limit=20` is asked
- **THEN** the answer has at most 20 runs of the music mode made for that client, newest first, and `X-Total-Count` says how many there are in all

#### Scenario: Two clients

- **WHEN** `client=music-studio,video-studio` is asked
- **THEN** the runs of both clients come back

### Requirement: The drafts can be filtered by kind

`GET /api/music-motion/part-drafts` SHALL accept `kind`, `scene` (a draft written for a scene of a piece) or `part` (a draft of a part of the catalog), and `400` for any other value, next to `state` and `piece`; the filters combine, and `X-Total-Count` counts the drafts that match all of them.

#### Scenario: Scene drafts that are ready

- **WHEN** `kind=scene&state=ready` is asked
- **THEN** only the drafts of scenes that are ready come back, and the total counts only them

### Requirement: The prices can be paged

`GET /api/usage/prices` SHALL be a list that can be paged: `limit`, `offset`, `sort` (`model`, `provider`) and `q` (searched in the model and the provider), with `X-Total-Count`. Without any of them it SHALL answer the whole table as it did.

#### Scenario: A search over the table

- **WHEN** `q=gemini&limit=25` is asked
- **THEN** at most 25 prices whose model or provider contains `gemini` come back, and the total counts all that match

### Requirement: A piece is found by the title of its song

`q` of `GET /api/music-motion/pieces` SHALL match the title of the piece and the title its song had when the piece was made; renaming the piece SHALL NOT change the second. A piece made before this was kept SHALL be searched by the title it has.

#### Scenario: A renamed piece

- **WHEN** a piece made from the song "Night Drive" is renamed "Version B" and `q=night` is asked
- **THEN** the piece comes back

### Requirement: The state of a piece is kept with it

The state of a music-motion piece (`draft`, `queued`, `running`, `done` or `failed`) SHALL be kept with the piece and be the one the piece answers in `GET /api/music-motion/pieces` and `GET .../pieces/{id}`, so that the lists and the cards never disagree. It SHALL be updated when the run of the piece is queued, starts, succeeds, fails, is cancelled or is interrupted, when the server starts, when the storage of the piece is cleaned, and when the video of a finished render is no longer in its folder (`failed`, "the video is not there any more") or is there again (`done`). A piece with no run SHALL be `draft`.

#### Scenario: A render ends

- **WHEN** the run of a piece succeeds and the video is in its folder
- **THEN** the piece is `done` in the next list, with no read of the piece in between

#### Scenario: The video is taken away

- **WHEN** the video of a `done` piece is deleted from disk and the storage of the piece is cleaned
- **THEN** the piece is `failed` and no `state=done` list has it

#### Scenario: The video comes back

- **WHEN** the same video is put back and the server starts
- **THEN** the piece is `done` again

### Requirement: The pieces can be filtered by state and counted by state

`GET /api/music-motion/pieces` SHALL accept `state`, one or several of the five states comma separated (`400` naming them for any other), and it SHALL combine with `client`, `project`, `track_id`, `variant`, `q`, `sort`, `limit` and `offset`; `X-Total-Count` counts the pieces that match all of them. `GET /api/music-motion/pieces/counts` SHALL accept the same filters except `state`, `limit`, `offset` and `sort`, and answer `{draft, queued, running, done, failed, total}`, the number of pieces in each state and in all, leaving out what the server does not show.

#### Scenario: Pieces that are done or failed

- **WHEN** `state=done,failed` is asked
- **THEN** only the pieces in either state come back, and the total counts them

#### Scenario: The chips of a screen

- **WHEN** `GET /api/music-motion/pieces/counts?project=songs&track_id=night` is asked and the song has two done pieces and one draft
- **THEN** the answer is `{draft: 1, queued: 0, running: 0, done: 2, failed: 0, total: 3}`

### Requirement: The lists a screen searches or sorts accept what it asks

Every list that a dashboard draws in pages SHALL accept `q` over the text a person sees in its rows and `sort` over the fields a screen orders by, and the contract SHALL name them for each. A list that did not (`GET /api/music-motion/learnings` has no `q`, `GET /api/runs` no `sort`) SHALL be given them without changing what it answers with no parameters.

#### Scenario: A search in the learnings

- **WHEN** `GET /api/music-motion/learnings?q=beat` is asked
- **THEN** only the learnings whose listed text contains `beat` come back, and the total counts them
