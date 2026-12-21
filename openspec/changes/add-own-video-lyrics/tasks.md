# Tasks: add-own-video-lyrics

**When**: proposed after `add-own-song` and before `extend-8gb-video`; the owner decides. Commit messages in Spanish. **(owner)** marks the owner's
tasks.

## 1. Audio, track and sound

- [x] 1.1 `own_video` in the own-song track (config and validation: a kept video of the sources) and the lossless extraction of its first audio
  stream to a WAV source (D1 step 2, numbered name when taken, `422` for no audio). Verify: tests with small fixture videos (with and without sound,
  48 kHz stereo); the WAV's decoded samples equal the video's.
- [x] 1.2 The render's sound (D4): for a piece whose song has `own_video`, map the video's audio stream and copy it when the container accepts the
  codec, else AAC 320k with a note; cut at the song's end. Verify: a render test whose output audio packets hash equal to the source's; a codec
  that cannot be copied is encoded and noted; a generated song renders as before (hashes unchanged).

Commit: `Letra sobre tu vídeo: el audio del vídeo, sin pérdida, como canción propia, y el render con su sonido original`

## 2. The piece and the locked item

- [x] 2.1 Size and frame rate from the video (D3), portrait included; add the aspect to music-motion's resolutions if missing; constant frame rate
  for the copy kept in the piece. Verify: tests for 1920x1080, 1080x1920, 1440x1080 and a variable-frame-rate fixture.
- [x] 2.2 The locked item (D2): `locked` in the track item, the `PUT .../script` refusals, `scrim` and a shorter `end` allowed, proposals keep it.
  Verify: script tests for each refusal and each allowed change; a proposal test.
- [x] 2.3 The route `POST /api/projects/{id}/songs/own-video` (D1): checks and answers, the five steps, cleanup when a step fails; openapi and
  `docs/http-api.md`. Verify: route tests for each answer, for nothing written on a refusal, and for cleanup after a failure in the piece step.

Commit: `Letra sobre tu vídeo: una ruta que deja tu vídeo con su letra palabra a palabra, con el vídeo fijo al tiempo de la canción`

## 3. Recipe, docs, dashboard, real test

- [x] 3.1 Recipe (D5): `own_video {title, sha256, seconds}` beside the own song; listed as sources to bring by the importer. Verify: recipe tests.
- [x] 3.2 Docs ES and EN (music-motion doc): the flow, the rights paragraph, the locked item, the sound. CHANGELOG.
- [x] 3.3 Request to `dashboards-lab` (`docs/requests/dashboards-lab-own-video-lyrics.md`, D6) with real samples.
- [ ] 3.4 **(owner)** A real video of yours (a phone video if you have one): lyrics pasted, karaoke, render. Check that the sound is the same, that the
  words fall on time from start to end, and that a portrait video stays portrait.
  - 2026-12-12, tried against the 180 from the dashboard (Mac, Chrome), with a video made by hand (the cats' clip with a synthetic voice reading an invented
    text) and with a 20 s cut of a commercial music video the owner brought for the test (deleted afterwards). Done: creation (202), the piece over the video at its
    size, Hear again without separating the voice (35 of 35 and 45 of 45 words heard), the veil saved with the locked item, Draw video with the video's own
    sound (mean volume equal to the original, -11.7 dB), the lyric burnt in as karaoke, and the editor locking the clip (select, "Take the stretch away", "Delete" and
    "Upload a video" disabled). Not done: pasted lyrics (the words were heard, not pasted), checking that the words fall on time from start to end by ear, a
    portrait video, and a real 422 for moving or removing the locked item (the editor does not allow it and the route needs a token; covered by
    `TestOwnVideo_TheLockedItemCannotBeMoved`). The cats' clip has a silent audio track (-91 dB) and is no use for this.

Commit: `Letra sobre tu vídeo: receta, documentación y petición a dashboards-lab`

## 4. Close

- [x] 4.1 `go build ./...`, `go vet ./...`, the full `go test ./...` with its exit code checked (not hidden by a pipe), `openspec validate
  add-own-video-lyrics`. Archive in its own commit after 3.4.

  2026-12-18: build and vet in both editions; the full suite of the private edition (93 packages ok) and of the public one (91 ok, exit codes read from the file, not a pipe). The only failures are two that pass alone: `internal/setup` (a browser test, a different one each run, Chrome's temp dir not empty when it is removed) and `internal/platform/proc` (once, under the load of the whole suite; 3 of 3 alone). Neither package was touched.