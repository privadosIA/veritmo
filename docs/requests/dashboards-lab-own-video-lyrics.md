# Request for dashboards-lab: lyrics over a video of the person's own

From veritmo, 2026-12-12 (change `add-own-video-lyrics`). A person with a video of their own (a phone clip of a band, a recorded song) can now get its lyrics timed
word by word, as karaoke, highlight or plain, in **one request**. Details in `docs/MUSIC_MODE.md#lyrics-over-your-own-video`; the contract is
`POST /api/projects/{id}/songs/own-video` in `internal/server/openapi.yaml`. Real answers are in `docs/requests/samples/own-video-*.json`.

## What the dashboard should do

1. **An entry point on a music project**: "Lyrics over my video". Ask for the video (upload it with `PUT /api/projects/{id}/sources/{name}?as=clip`, the usual route), the
   title, the lyrics (optional: without them the words are what is heard), the style of the verse (`karaoke` by default, `highlight`, `plain`), a style preset
   (optional, `GET /api/music-motion/presets`) and, in an "advanced" fold, the veil over the picture (`scrim`, 0 to 0.8, 0.15 by default).
2. **The rights check is the person's, never preset.** `rights_confirmed` is sent as `true` only after the person ticks "the video, its music and its lyrics are mine, or I may
   use them". Without it the server answers `400` with `reason: rights_confirmation_required` (`own-video-400-rights.json`) and writes nothing. Do not tick it for anyone.
3. **Send it and wait.** `POST /api/projects/{id}/songs/own-video` (`own-video-request.json`) answers `202 {track_id, piece_id, run_id, words_note?}`
   (`own-video-202.json`). With `transcribe` (default) the request takes about a third of the song's length because the words are heard before it answers: show a
   progress state, not a frozen button; send `transcribe: false` to get an answer at once and hear the words later with `POST /api/music-motion/pieces/{id}/transcribe`.
   Open the piece (`piece_id`) in the music motion editor afterwards. `words_note` says why the words were not heard.
4. **Refusals** (`422` has `error.message`, show it): a project that is not a music one, a clip that is not a video of the sources, a video **with no sound**
   (`own-video-422-no-sound.json`), a style or veil out of range. `409`: a busy project or a `track_id` in use. `503`: ffmpeg or ffprobe missing. A refused request wrote
   nothing, and a step that failed removed what the earlier ones had made.
5. **The video item is locked.** In the piece's video track (`GET /api/music-motion/pieces/{id}` → `script.video[]`, see `own-video-piece.json`) the item has `locked: true`
   and the piece has `own_video` (the clip). The words keep the time of the picture only while the item starts at 0 and plays at speed 1, so in the editor:
   - show the item as locked (no drag, no trim handle at the start, no speed control, no delete, no clip change, no "split" that would move the second half);
   - its `scrim` stays editable and its `end` may be dragged **shorter**, not longer than the song or the video;
   - if a `PUT .../script` is refused for it, the answer is `422` naming the item (`own-video-422-locked.json`: *video item "own-video" is locked: it cannot be moved*): show it as is;
   - never send `locked: true` on an item the person made: the server refuses a forged lock.
6. **The render keeps the video's own sound.** `POST /api/music-motion/pieces/{id}/render` makes a video whose audio is the original stream of the person's video (copied
   when the MP4 takes its codec, encoded once at 320k otherwise; the run says so in its notes). Say it in the render dialog ("keeps your video's sound"), so nobody
   looks for a mixer.
7. **The size and the frame rate come from the video** (a portrait video stays portrait, rotation included; long side at most 1920; 24, 30 or 60 fps). Do not ask for them
   on this entry point.

## Recipe

A video made this way carries `own_video` in its recipe (title, SHA-256, seconds) and opening it elsewhere lists it under `sources` as `{kind: "video", state: "bring"}`
(next to the song, `kind: "song"`): the file is not in the video and cannot be downloaded. Show `kind: "video"` like `kind: "song"`.

## Nothing else changes

`MusicVideoItem` gains the optional `locked` and `PieceView` the optional `own_video`; both are absent for every other piece. `kind` of `import` sources gains `video`.
