# Request for the music dashboard: the parts of a song

> **For the dashboard side (change to open in the dashboard's repository).** Server side: OpenSpec change `add-song-parts`. The contract is in `internal/server/openapi.yaml` (tag Music; the commit that carries it is named at the end of this file). The explanation of what a part is lives in [docs/MUSIC_MODE.md](../MUSIC_MODE.md#parts-of-a-song-a-stem-player).

A song can be shown as a **stem player**: one row for each part (drums, bass, vocals...) with its own volume, mute and solo, a play button for the mix, a way to ask for another version of a part with a text, and a "download all".

## What the server does now

| Need | Route |
|---|---|
| Split | `POST /api/projects/{id}/songs/{track}/parts` `{parts, variant?}` |
| Read | `GET .../parts` |
| Time first | `GET .../parts/estimate?action=split\|change\|add&parts=a,b` |
| Mixer | `PATCH .../parts/mix` `{drums: {volume, mute, solo}}` |
| Another version | `POST .../parts/{part}/change` `{prompt, seed?}` |
| A part the song lacks | `POST .../parts` `{part, prompt, seed?}` |
| Remove | `DELETE .../parts/{part}` |
| Takes | `PUT .../parts/{part}/current` `{take}`, `POST .../parts/{part}/takes/{take}/keep` `{confirm: true}` |
| Download all | the `mix.stems` URL of the answer |

Every action that makes audio is **one run**: it answers `202 {run_id, run, tracks, mix, estimate}` and the screen follows the run as it does for any other (`GET /api/runs/{id}` and its events; each part shows its phases under its own track id). Reading `GET .../parts` again after the run gives the new state, audio URLs included (they need the usual `?ticket=` or token).

## How the dashboard would use it

1. **Before asking, show the time.** Call `parts/estimate` with the parts the person ticked and show `seconds`. When `notices` is not empty (a card under 10 GB, or only the processor) show its `message` plainly. **Nothing is refused for being slow:** offer fewer parts and ask again.
2. **The rows.** One for each `parts[]`: its `state` (`pending` and `running` with a spinner, `failed` with `reason`, `stale` with "the song changed since this was made"), the player of `audio`, the three controls and the takes (`takes[]`, the `current` one marked; a text field for the prompt of a new one).
3. **The mixer** sends only what changed to `parts/mix` and plays the `mix.audio` it answers (the mix is rendered again by the server at once, so the sound is what the person set; a part with solo silences the others in what is heard, not in the stems zip).
4. **Say what a part is.** A split part is a cut of the song; a changed or added one is new.
5. **Slow machines.** `device: cpu` means about 4 s of work for each second of song for each part: show it before the person presses.

## Undoing a split (2026-12-22)

- **Delete all the parts**: a button with a confirmation, `DELETE .../songs/{track}/parts` `{confirm: true}`. A `409` naming mixes of the person means those mixes play a part: show the names and, if they insist, send `force: true`.
- **Cancelling** the run of a split, add or change takes out by itself what was not made: read the parts again after it.
- `reason` is now one short sentence (at most 200 characters); the engine's log is in `log` (on a part and on a take): show it only on demand.

## The split is a cut now (2026-12-22): what changes on the page

- A split gives **`vocals`, `drums`, `bass` and `other`** ("rest", with guitar and keyboard inside), always the four. Offer only those to split; offer the instruments to **add** with a prompt.
- **Remove the four notes about the parts being regenerated**: the parts of a split are the song's own audio and add up to it. A changed or added part is new material: say that there.
- `warning` (on a part and on a take): the take was kept but is not current because the instrument barely appears. Show it, and let the person listen and choose it (`PUT .../current`).
- `stale` with "old method": offer "split again". The estimate of a split is time on the processor (`shared_seconds`), with no notices.
- `422` naming `acestep-v15-base-Q8_0.gguf`: offer to install "ACE-Step DiT base" from the models screen.

## What to know

- `409` while the project has an active or queued run: wait for it, or show it.
- A song that is itself a part cannot be split again (`422`).
- `variant` in the routes is 0-based; `take` is the number in the track id (1 for the first) and never changes when other takes are deleted.
- A split needs demucs (`422` saying how to install it); change and add need an ACE-Step base model.
- Real samples (answers of a real run on an RTX 4070 of a 30 s song with drums, bass, vocals, strings, brass and synth) are in `docs/samples/song-parts/`.

## Where it is

The routes, the schemas and the pipeline are in the `veritmo` commits of `add-song-parts` (`main`, local until it is pushed).
