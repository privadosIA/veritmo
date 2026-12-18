# Request to dashboards-lab: arranger, best take, effects per clip and stems

> **For the dashboard side (change to open in `dashboards-lab`).** Server side: OpenSpec change `add-music-arranger-and-takes`. The contract is in `internal/server/openapi.yaml`; the fuller text is in `docs/MUSIC_MODE.md` (sections "The best take of a track", "Arranger: add a part, or complete a sketch", and under Mixes "Effects per clip" and "Stems"). What the server does is tried with real audio; **what the dashboard shows is not yet** (and the arranger's output is still to be judged by ear: see "What to know").

Four things reach the music page. Nothing here changes an existing route.

## What the server does now

| Need | Where |
|---|---|
| Add a part to a song, or complete a sketch | a track of the project's definition with `task: add` (`source`, `part`, `variants`) or `task: complete` (`source`, `parts: [...]`). Run it like any track (`POST .../runs`). Parts: `drums`, `bass`, `guitar`, `keyboard`, `percussion`, `strings`, `synth`, `fx`, `brass`, `woodwinds`, `vocals`, `backing_vocals`. `source` is `song:<track>[/<take, from 1>]`, `mix:<id>` or a file of `sources/` |
| Mark the best take | `PUT /api/projects/{id}/songs/{track}/best` with `{"variant": n}` (**0-based**, like every route of a song); the library marks it `best: true` (`GET /api/library`) |
| Keep one take, delete the rest | `POST /api/projects/{id}/songs/{track}/{variant}/keep` with `{"confirm": true}`; answers `{track, kept, deleted, mixes: [{id, clips}]}`. `400` without `confirm`, `404` for a take never made, `409` while the project has a run |
| Effects of a clip | in the project's definition, on a clip of a mix: `highpass`, `lowpass` (Hz), `eq {low, mid, high, mid_freq}`, `compressor {threshold, ratio, attack, release, makeup}`, `reverb {amount, size}`, `pan`. Ranges are in `docs/MUSIC_MODE.md`; a value out of range is a validation error naming the mix, clip and field |
| Download the mix as stems | `GET /api/projects/{id}/mixes/{mix}/stems` → a zip: one WAV per clip that is not muted (all of the mix's length, so they line up), plus a `README.txt` |

## How the dashboard would use it

1. **"Añadir una parte"** on a song: pick the part (and, for several at once, "Completar" with a list), the number of takes (`variants`), and write the track. When it runs, the takes appear as new tracks of the project; offer them **as lanes over the song in a mix**, to compare.
2. **Takes**: an A/B player on the takes of a track, starting at the same position (keys 1 to 4 for the take, Space to pause), a **star** that calls `PUT .../best`, and **"Quedarme con esta"** that calls `POST .../songs/{track}/{variant}/keep` after a confirmation that says what is deleted (the other takes, with their audio). The answer says which mixes were moved to the kept take: say so.
3. **Effects per clip** in the mix editor: simple controls (a low-cut, three bands, "compresión", a room amount and size, a balance), each with a reset, written as the YAML fields above. A clip with none renders exactly as before.
4. **"Exportar pistas"** on a mix: it downloads the zip. It is made when asked (it renders every clip again with ffmpeg, so a long mix takes longer; asking again for an unchanged mix answers the same file at once), so show a wait on the first click. `422` says why it cannot be made (a song not made yet, a missing source, every clip muted); `409` while the project has a run.

Both languages, as the rest of the page.

## What to know

- **The effects are heard only after the mix is rendered.** The "listen without mixing" preview of the dashboard (the browser sums the clips) does not know them; say so next to the effects, and offer "Mix" to hear them. The reverb is a room (a generated one, the same on every run), not an echo.
- **The stems have no master**: the mix's `gain`, normalisation and limiter are not applied, so added together they can peak a little higher than the mix (measured: +0.1 dBFS against -0.4 dBFS in the sample).
- **The arranger regenerates the whole audio**: the part it makes is a new song of the same length, tempo and key, and whether it comes alone or with the source in it depends on the model. Offer it next to the song to **compare** before laying it over it; do not promise "just the drums". The tempo of a song is never measured: if it is not in the song's track, the engine is not given one.
- `variant` in the YAML counts from 1 (as the clips of a mix) and in the routes from 0 (as the rest of the song routes).

## Samples

In the `deploy/music-arranger/` folder of the server's machine:
- `effects/`: the same two-clip mix with no effects (`fx-0-dry`), and with a low-cut, an equaliser, a compressor, a small and a big room, a balance and all of them (`fx-1` to `fx-7`), with `LEEME.md`.
- `stems/fx-7-all-stems.zip`: the stems of the last one, with their `README.txt`.
- `e2e/out/arr/`: a song, two takes of drums made over it (`drums_v1`, `drums_v2`) and a band made from them, with the `manifest.json` and the project's `scenes.yaml` (in `e2e/`).
- `spike-lego-sft/` and `spike-complete-sft/`: what the engine returned for one part and for a completed sketch, with the source.
