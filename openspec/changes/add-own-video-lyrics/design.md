# Design: add-own-video-lyrics

## Context

- **Own songs** (`add-own-song`): a track with `own_song: <source>` and `rights_confirmed: true`. The run copies the source as it is, with no engine,
  and the song is `origin: "own"`. `POST /api/projects/{id}/songs/own` adds one.
- **Sources**:
  - `PUT /api/projects/{id}/sources/{name}?as=clip` keeps a video as it is;
  - without `as=clip`, a video upload becomes an MP3 of its audio.
  - Own songs accept MP3 and WAV.
- **Music-motion**:
  - `POST /api/music-motion/pieces` makes a piece from `{project, track_id, variant}`, with `transcribe` (word timing, Whisper on the CPU) and
    `preset`;
  - `PUT /api/music-motion/pieces/{id}/backgrounds/{name}` keeps a video in the piece;
  - the script has a video track (`video: [{id, clip, start, end, clip_start, clip_end, clip_speed, scrim}]`), and pieces over it are drawn as
    layers;
  - the song is the soundtrack and "the sound of the clip SHALL NOT be in the video";
  - `verse_style`: `plain`, `highlight`, `karaoke`.

## D1. The route does the five steps

`POST /api/projects/{id}/songs/own-video`

```json
{ "clip": "mi-video.mp4", "title": "Mi canción", "lyrics": "…", "instrumental": false, "vocal_language": "es",
  "verse_style": "karaoke", "preset": "", "scrim": 0.15, "transcribe": true, "rights_confirmed": true, "track_id": "" }
```

1. **Checks.** The project must be a music project and not busy. `clip` must be a kept video of the project's sources. `rights_confirmed` must be
   `true` (`400 rights_confirmation_required`, as for own songs). `verse_style` must be one of the three. `scrim` must be 0 to 0.8 (default 0.15:
   a light veil, since the picture is the person's). The video must have an audio stream (`422` otherwise).
2. **Audio.** ffmpeg decodes the video's first audio stream to `sources/<clip base>.wav` (PCM, the stream's own sample rate and channels): lossless,
   so the song map hears exactly the video's sound. An existing source of that name gets a numbered name.
3. **Track.** An own-song track is added (as `songs/own` does), with `own_song: <that wav>`, `own_video: <clip>`, the title, the lyrics, the
   language and the confirmation. A run of only that track starts.
4. **Piece.** When the run ends (the route waits for it: it is a copy and a measurement), a music-motion piece is made from `{project, track_id, 0}`:
   - `transcribe` as asked, default true;
   - the preset if given;
   - the video's resolution and frame rate (D3);
   - the design's `verse_style`;
   - `client` from the request.
5. **Script.** The video is copied into the piece's backgrounds. The script gets:
   - one locked track item `{id: "own-video", clip, start: 0, end: min(video, song), clip_start: 0, clip_speed: 1, scrim}`;
   - the pieces of the fixed rule, choosing parts that show the lyric and are marked `over_video`.

The answer is `202 {track_id, piece_id, run_id}`. The words are heard in the background, as `transcribe` already does for a piece, and the piece says
when they are ready. Each failed step answers with what failed and leaves nothing half done: the track and the WAV are removed if the piece cannot
be made.

## D2. The locked item

The track item with `locked: true`, written only by this route, follows these rules:
- `PUT .../script` SHALL refuse a script that changes its `clip`, `start`, `clip_start` or `clip_speed`, or removes it, with `422` naming the item;
- its `end` may only be shortened, never moved past the song;
- its `scrim` may change;
- a proposal (`propose`, the assistant) keeps it as it is;
- other items may not overlap it.

This keeps the words on the picture: second *t* of the song is second *t* of the video. Unlocking is not offered (out of scope).

## D3. Size and frame rate of the piece

The piece takes the video's width, height and frame rate when music-motion accepts them, portrait videos included (a phone video is usually
1080x1920 or 720x1280). Otherwise it takes the closest size with the same aspect, never larger than the video, and the frame rate capped by the
style's limits. The video is scaled, never cropped or stretched. If music-motion's resolutions cannot express the video's aspect, this change adds
that aspect rather than letterboxing.

## D4. The sound is the video's

A piece whose song is an own song with `own_video` renders with the video's original audio stream as its sound:
- `-map` of the source video's audio stream, copied (`-c:a copy`) when the output container accepts its codec (MP4: AAC, MP3, Opus, ALAC, FLAC);
- otherwise encoded once at high quality (AAC 320k), and the render says so in its notes.

The rendered video ends where the song ends. Nothing else of the render changes: pages, layers, cache and crossfades. The WAV stays the song of the
track, for the word timing and the song map.

## D5. Rights, provenance, recipe

- `rights_confirmed` covers the video, its music and its lyrics, and is recorded with its date and client, as for own songs.
- The song is `origin: "own"` and the track records `own_video`.
- The recipe of the rendered video names the video as a source to bring (`own_video {title, sha256, seconds}`), beside the own song, and never
  embeds either.
- Docs (ES and EN, in the music-motion doc): "Letra sobre tu vídeo", the rights paragraph, the locked item, and that the sound is the video's.

## D6. Dashboard (request)

The request goes in `docs/requests/dashboards-lab-own-video-lyrics.md`. In a music project, "Letra sobre tu vídeo" offers:
- upload of the video (as a clip);
- title;
- lyrics: a textarea, plus "Transcribir" calling the existing transcription on the extracted audio once the route has run, or the route's own
  `transcribe`;
- style (karaoke, highlight or plain) with a preview frame;
- preset;
- the rights box, never preticked.

Then the existing piece editor, with the locked item shown as locked, the word review and render. Both languages, with real samples of the API.

## Risks

- **Videos with variable frame rate.** These are common from phones, and the timing would drift. The background copy is normalised to a constant
  frame rate when the video is kept in the piece (the existing ffprobe check reads it), and the frame rate of D3 is that constant rate.
- **Long videos.** The word timing takes about a third of the song's length on the CPU. This is already said by `transcribe`.
