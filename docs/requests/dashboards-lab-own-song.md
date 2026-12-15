# Request for dashboards-lab: add a song of your own to a music project

From veritmo, 2026-12-12 (change `add-own-song`). A music project can now hold **a song the person already has**: an MP3 or WAV that a run copies as it is,
with no music engine and no model. It then works like any other song: the library, the chop, the videoclip with its karaoke, the music motion pieces.
Details in `docs/MUSIC_MODE.md` ("Your own song") and the contract in `openapi.yaml` (`POST /api/projects/{id}/songs/own`).

## What changed in the API

- `POST /api/projects/{id}/songs/own`, body (JSON):

  ```json
  {"source": "mi-cancion.mp3", "title": "Mi canción", "lyrics": "[Verse]\n...", "instrumental": false, "vocal_language": "es",
   "rights_confirmed": true, "client": "dashboards-lab"}
  ```

  `source` is a file already in the project's `sources/` (upload it first with `PUT /api/projects/{id}/sources/{name}`: an MP3 or WAV, or a video, whose audio is
  taken). `track_id` is optional (it comes from the title: `mi-cancion`, `mi-cancion-2`…). `rights_confirmed` must be the JSON `true`: a string, a number or
  its absence is refused. Answers:

  | Status | When |
  |---|---|
  | `202` `{"track_id": "mi-cancion", "variant": 0, "run_id": "…"}` | Added; a run of only that track copies the file. |
  | `400` `{"reason": "rights_confirmation_required", …}` | `rights_confirmed` is not `true`. Nothing is written. |
  | `404` | No such project. |
  | `409` | The project is busy (a run is active), or `track_id` is in use. |
  | `422` | Not a music project, or `source` is missing, not in `sources/`, or not MP3/WAV (the message says to convert FLAC, M4A or OGG). |

- When the run ends the song is `{track_id}/0` in `GET /api/projects/{id}/songs` and in `GET /api/library`, and **both say `origin: "own"`** and an empty
  `generator` (no engine is attributed to it):

  ```json
  {"key": "songs/mi-cancion/0", "project": "songs", "track_id": "mi-cancion", "variant": 0, "title": "Mi canción", "lyrics": "[Verse]\n...",
   "audio_seconds": 31.5, "file": "out/songs/mi-cancion.mp3", "generator": "", "origin": "own", "client": "dashboards-lab"}
  ```

  `openapi.yaml` already has the new `origin` field and allows `""` as the `generator`.
- The video made on it carries its recipe with `own_song` (title, hash, length) and no audio. `POST /api/import/file` answers a new list `sources`
  (`[{"kind": "song", "title": "Mi canción", "sha256": "…", "seconds": 31.5, "state": "bring"}]`) and says it in `report`: nothing offers to download that song.

## What the dashboard should do

- In a music project, a button **"Añadir una canción tuya"** ("Add a song of your own"): the person picks the file (MP3/WAV; a video is fine) and the dashboard uploads it
  to `sources/`; then asks for the **title**, the **lyrics** (a textarea) with a **"Transcribir"** button that calls `POST /api/projects/{id}/transcribe`
  and fills the box **for review** (never saved without the person seeing it), **instrumental** and the **language**.
- A checkbox **"La canción y su letra son mías o tengo permiso para usarlas"**, never ticked beforehand. The button is disabled until it is ticked.
  Say plainly that the person answers for the song and the lyrics, and that the karaoke burns the lyrics into the video. Send `rights_confirmed: true` only
  from that tick, and `client` as the other calls do.
- Follow the `run_id` like any run; then the song appears in the list with a **"Tuya"** chip (`origin: "own"`) and the usual **"Videoclip"** flow.
  Hide whatever the list shows about an engine for it (`generator` is empty).
- On a refusal show `message`; on `409` say that a run is active or the id is taken.
- When an imported video's plan has `sources`, list the song ("Esta canción no se puede descargar: tráela tú") next to the missing models.
- Both languages.
