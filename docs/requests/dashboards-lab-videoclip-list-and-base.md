# Request for dashboards-lab: the videoclips of a song (list, open, edit, delete) and the base of the video project

From veritmo, 2026-12-13. The server side is done and running (commits `0b0e2ab3`, `4d0451e3`, `d8dfadfb`). Contract: `docs/http-api.md`,
`docs/MUSIC_MODE_MOTION.md` (the pieces), `docs/CLI.md` ("The video project of a chopped song"). The owner will decide where the new screen goes; this
says what the server gives and what the dashboard has to do with it.

## 1. A list of the videoclips of a song, to open, edit or delete one

A song can have as many videoclips (music-motion pieces) as the person wants: every piece has its own id, its own folder and its own copy of the
song; making another does not touch the first. Today the dashboard gives no way to see them together or to remove one.

**The list.** `GET /api/music-motion/pieces?project=<music project>&track_id=<track>&variant=<n>` answers only the pieces made from that song, newest
first. `variant` counts from 0 as everywhere in the API: the "v1" of `ms-mwq8hgkq · pista_1 · v1` is `variant=0`. The three go with the filters that
were already there (`client`, `q`, `sort`, `limit`, `offset`; with `limit` the answer is a page, `X-Total-Count` says how many there are). Each piece
carries `source: {project, track_id, variant}`, `title`, `state` (`draft`, `queued`, `running`, `done`, `failed`), `progress`, `style`, `level`,
`created_at`, `video` and `size_bytes` when done. A `variant` that is not a whole number from 0 is a `400` with the reason.

**What the person does with each one** (all of it already exists in the server):

| Action | Route |
|---|---|
| Open | `GET /api/music-motion/pieces/{id}` (everything: design, script, song map, estimate, video) |
| Edit the details | `PATCH /api/music-motion/pieces/{id}` with `title`, `client`, `prompt`, `world`, `device`, `hook` |
| Edit the design or the script | `PUT .../{id}/design`, `PUT .../{id}/script` |
| Delete | `DELETE /api/music-motion/pieces/{id}` → `204` |

Where to put it: the owner has not decided yet. A section "Videoclips de esta canción" in the card of the song, with the list above, a button to
open each one, one to delete it (ask first: it is for good, and it removes the video) and one to make another from the same song, would do.

## 2. Delete a piece: the button that is missing

Besides the list, **there is no button to delete a piece anywhere**, so a piece that cannot be used any more (see 3) stays in the way for good. The
route is `DELETE /api/music-motion/pieces/{id}`. It answers `204`; `404` when it is not there. If a run is drawing the piece, the server cancels it and
then deletes (`409` "the run did not stop in time; try again" if it does not stop): the confirmation should say so ("se está generando; se cancelará").

## 3. A piece that has lost its song

An old piece can be left without its song file (the owner's `api-mm-20261121-102208-e2c67c` was, and had to be deleted by hand).
`POST /api/music-motion/pieces/{id}/transcribe` (the "oír las palabras" of a piece) now answers `409` with this message instead of the raw `ffmpeg`
error: *the piece no longer has its song (song.mp3): make the piece again from the song in the library*. Show that text as it comes and offer two
buttons: **delete the piece** and **make a new one from the song** (`POST /api/music-motion/pieces` with its `source`). The render of such a piece
can fail in the same way; the message will be the server's.

## 4. The base of the video project (`chop/project`)

`POST /api/projects/{id}/songs/{track}/{variant}/chop/project` took the `yaml` base of the dashboard (`DEFAULT_BASE` in
`libs/videoclip-kit/.../project-step.ts`: only `engine: ltx-2.3`, no `output.file`, no model files) and refused it with six lines about fields that
were not set ("The project cannot be made like this: …"). Now the server **completes what the base leaves empty** and what the base writes itself
always wins:

- an empty `output.file` of a video project becomes `out/<id>.mp4`;
- the files of the animation engine (`defaults.animate`: `diffusion_model`, `llm`, `vae`, `audio_vae`, `connectors` for LTX 2.3; the first four for
  MiniMax H3) that are empty become the ones installed on the machine. Wan and AnimateDiff are not completed yet;
- every field it completed comes back in `warnings`, one line each, for example
  `defaults.animate.vae was not set: models/video/ltx-2.3-22b-distilled_video_vae.safetensors`;
- an engine that is not installed is refused with one sentence that names it (*the animation engine ltx-2.3 has files the project does not name and it
  is not installed on this machine: install it, or name its files in defaults.animate*) instead of one line for each field;
- an id that already exists (`409`) is now answered before any of that, so it is the first thing the person knows.

What the dashboard should do:

1. **Nothing is needed to make it work**: `DEFAULT_BASE` can stay as it is. Do not add paths of models to it; they are the server's to know.
2. **Show the `warnings` that start with a field name and "was not set"** as "Completado por el servidor", apart from the other warnings: the person
   sees which model files and which output the project will use.
3. **Let the person write the base** (an "avanzado" field with the `yaml`, with `DEFAULT_BASE` as its start): what they write there wins over what the
   server completes, so that is how a different VAE, another engine file or another output path is chosen.
4. The text `checkFailed` ("The project cannot be made like this:") stays; now there is usually one line under it.

## 5. Not for the dashboard

For the record, so nobody looks for it there: `veritmo serve` makes `--projects-dir` absolute at start (a relative one made the paths of `ffmpeg` and
Whisper depend on the directory the server was launched from), and the server of the owner's machine is started with `scripts/serve.sh`.
