# Request for the music dashboard: the step patterns of a song

> **For the dashboard side (change to open in the dashboard's repository).** Server side: OpenSpec change `add-song-patterns`. The contract is in `internal/server/openapi.yaml` (tag Music: `Kit`, `KitSound`, `SongPattern`). The explanation is in [docs/MUSIC_MODE.md](../MUSIC_MODE.md#song-patterns-a-step-sequencer). It builds on the stem player of [music-dashboard-song-parts.md](music-dashboard-song-parts.md).

Two screens: a **kit library** (sounds to listen to, add and delete) and a **step grid** on a song.

## Routes

| Need | Route |
|---|---|
| Kits | `GET|POST /api/music/kits`, `GET|DELETE .../kits/{kit}` |
| Listen to a sound, delete it | `GET .../kits/{kit}/sounds/{sound}/audio`, `DELETE .../kits/{kit}/sounds/{sound}` |
| Upload a sound | `POST .../kits/{kit}/sounds` (multipart `file`, `name`, `kind`, `replace`) |
| Sounds by prompt | `POST .../kits/{kit}/sounds/generate` `{prompt, kind, variants?}` |
| A whole kit by prompt | `POST .../kits/{kit}/generate` `{prompt, kinds?}` |
| Kit from a song | `POST /api/projects/{id}/songs/{track}/kit` `{name?, replace?}` |
| Patterns of a song | `GET .../songs/{track}/patterns`, `GET|PUT .../patterns/{name}`, `DELETE .../patterns?name=` |
| Where each step falls | `GET .../patterns/{name}/grid` |
| Make it sound | `POST .../patterns/{name}/render` |

## How the dashboard would use it

1. **The grid.** A row for each sound of the pattern, a column for each step, beats and bars marked. A click turns a step on or off; velocity and repeat (1 to 4) as a secondary action. Volume, pan, mute and solo per row.
2. **Save and render are two things.** `PUT` keeps the pattern (no sound); `render` makes the part. After a `PUT`, the part of a rendered pattern is `stale` in `GET .../parts`: offer to render again. `render` takes about a second and needs no GPU.
3. **The part.** A rendered pattern is a row of the stem player (`pattern: <name>`, key `pattern-<name>` in `PATCH .../parts/mix`), with no takes. Show its `licence` as for any song.
4. **The song needs its parts** before a kit from the song or a render (`409`): offer to split.
5. **Offer to mute the drums.** A pattern adds to the song; over its own drums it sounds odd (heard by the owner, 2026-12-22). A switch "replace the drums" that mutes the `drums` part is enough. It mutes the whole song, not only the bars of the pattern.
6. **By ear.** `offset_ms`, `offset_steps` and `tempo_ratio` as "a bit earlier / later" and "faster steps", for when the grid does not land. Show the `source` of the grid (`drums` or `bpm`): with `bpm` it is more likely to need it.

## What to know

- Generating sounds uses the GPU (`409` with a run queued or active, `503` without the program or the weights of Stable Audio 3) and may answer `422` when no clip was a single hit: show the message, it suggests a wording.
- A kit holds 64 sounds, a song 16 patterns, a pattern 16 rows and 64 steps.
- The hat of a kit cut from a song is often missing: offer to generate one.
