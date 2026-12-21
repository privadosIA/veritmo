# Design: add-song-parts

## Context

See `proposal.md` for why. What exists, read in the code on 2026-12-19:

- `extract` (`config.Track.Stem`), `add` (`Part`) and `complete` (`Parts`) are tasks of a track, with a `Source` of `song:<track>[/<variant>]`, `mix:<id>` or a
  file. The three refuse the turbo model in `config` validation. `config.MusicStems` is the list of part names.
- A song of the project has to exist before a track that reads it runs: `PrepareTask` (pipeline) reads its exported or cached file and errors when it is not
  there. `runItems` takes the tracks in project order but, with several GPUs, one worker per card, so two tracks of a run can run at once.
- The routes under `songs/{track}` edit the definition text in place (`SetBestTake`, `AddTrack`, `SaveProjectDefinition`) and the own-song route is the
  model of "add tracks, launch a run for them, undo the edit if the launch is refused" (`handleSongOwn`).
- A mix is a list of clips (`track` and `variant`, `gain`, `mute`, effects) rendered by the pipeline; the stems zip renders each clip on request.
- The takes of a song are the variants of its track (`best`, `keep`); a clip with no variant follows `best`.

## Goals / Non-Goals

**Goals:** one set of routes through which a client never writes a track, a mix or a source; the parts of a song survive restarts and are read from the
project, not from memory; the same code path serves a split, a new song with parts, a change and an add.

**Non-Goals:** a new engine or model; a residual part; making the sum of the parts equal the song; screens.

## Decisions

### D1. The model: tracks and one mix, marked

Everything is written to the project's definition, so a part is a track and a client that reads the definition sees the same thing as the routes.

- `Track.PartOf string` (`part_of`): the song this track is a part of. Set on every track the routes write.
- `Track.PartRaw bool` (`part_raw`): the track is an intermediate output (the whole-song output of an `add` or `complete`, see D6); it is never a take.
- `Track.SongParts []string` (`song_parts`): on a song, the parts it asks for (D3). It is the list of parts of the song that are in its parts mix.
- `Mix.PartsOf string` (`parts_of`): the song this mix is the parts of (also set on the helper mix of a change, D5).
- `Clip.Solo bool` (`solo`), see D7.

Ids: the first take of a part is the track `<song>-<part>` (an `extract`, one variant), the next ones `<song>-<part>-<n>` with `n` from 2 (an `add`, one
variant, or the extract that follows it), an intermediate output `<song>-<part>-<n>-raw`, the parts mix `<song>-parts`, the helper mix
`<song>-without-<part>`. They keep to `config.ValidTrackID`. A mix or a track with one of those ids that the routes did not write (no `part_of` or
`parts_of`) makes the route answer `409`, so a person's own work is never taken over.

Validation: `part_of` names a track that exists, is not itself a part and comes **before** it in the project (D4); `song_parts` has no repeats and only
names of `MusicStems`, and is refused on a part; `part_raw` needs `part_of`.

*Alternatives*: a separate store of parts, outside the definition (rejected: a second place to keep true, lost by an export of the project); parts as
variants of one track (rejected: variants share one task, and a change is another task).

### D2. The take of the song the parts come from

A part is the extract of one take of the song. The tracks carry the take in their source (`song:<track>/<variant>`, 1-based as everywhere in the
definition), resolved when the split is asked (`variant`, 0-based in the route, default the best take) and never left to follow `best`, so changing
the best take does not change what the parts are. A second split with another take answers `409` (spec). A part is `stale` when the hash of the audio it
read (`source_sha`, already recorded in the manifest) is no longer the song's; it is not made again by itself.

### D3. Split, and the song that asks for its parts

One function, `ensureSongParts(song, parts, variant)`, adds to the definition, in one edit, what is missing: the extract tracks, the parts mix and the
clips, and the names in `song_parts`. It is used in two places:

- the split route calls it, then `Launch` with `Only` the new tracks and the mix (`only` is a comma-separated list of ids: `cache.OnlyFilter` and the checks of the run take it, a single id means what it always did); if the launch is refused the edit is undone with
  `SaveProjectDefinition`, as `handleSongOwn` does;
- `Launch` itself calls it for every track that has `song_parts` that are not yet tracks, so a definition that only says `song_parts: [drums, bass]` gets its
  parts when its run is launched. It is idempotent: what is there is skipped.

So the parts of a new song need no second request, and a client that writes the definition by hand gets what the route would have written.

### D4. One run, in order

In `runMusic` every item gets a "done" signal. An item whose source is `song:<X>` with `X` also in this run waits for it (cancelled with the run), and fails
with "the song <X> did not finish" if `X` did not. Validation requires `X` to come first in the project order (D1), so that with several GPUs a worker never
holds a part while the song has not been taken by another: items are taken in project order. With one GPU nothing changes (project order already). The wait
holds one card idle at worst, the one that took the part; the other cards go on with other items. The run events already carry the phases per track id, so
"the phases visible in the run" is the events of the song and then of each part.

*Alternative*: run the parts inside the song's own item (rejected: the parts would not be tracks of the run, would not show as their own phases and could
not be retried alone).

### D4b. One press, one run, and a fast one

The client shows a song with parts only when everything is done, so one press is **one run** and the run has to be quick:
- a song with `song_parts` is one run (the song, then every part), a split is one run (every part), a change or an add is one run (the `add` and then the
  extract, D6); the parts mix is rendered by the same run (`runMixes` at its end, named in `only`), not by a second request. Each part is its own track, so its
  phases are its own in the run events (D4).
- **Keeping the model loaded does not make it faster, so it is not done.** The idea was to use `ace-server` with its models kept in memory (`engine: server`) instead of
  one `ace-synth` launch per part. Measured on 2026-12-19 (RTX 4070 12 GB, SFT Q8, a 2-minute song, the 5 parts `drums`, `bass`, `guitar`, `vocals`, `keyboard`, and
  their mix; `deploy/add-song-parts/timing/`):

  | Engine | Total | Each part | Notes |
  |---|---|---|---|
  | programs (`engine: cli`, one launch per part) | 68.8 s | 12.72 s | the default |
  | `ace-server`, models not kept loaded | 68.1 s | 12.4 to 12.8 s | a process that stays, a model that does not |
  | `ace-server`, models kept loaded, tiles of 256 frames | 70.7 s | first 15.0 s, then 12.6 s | one load costs about 2.4 s, once |
  | `ace-server`, models kept loaded, default tiles | fails | | the decoder asks for a 6.3 GB graph beside the loaded models and a card of 12 GB runs out of memory |

  The time of a part is the 50 steps of the model, not loading it (the weights are in the page cache after the first run), so five loads cost nothing that can be measured,
  and a resident server only saves what it would then have to give back in memory. The run therefore keeps the project's own engine (`cli` by default; a project that sets
  `engine: server` keeps it, and the hint of the OOM message already says what to change).
- **Two cards.** `runItems` already gives the tracks of a run to one worker per card, and `musicGPUs` chooses the cards when a run names two or more songs (now counted
  from the list in `only`). For a split no part waits for another, so two cards take two parts at once and the total falls towards half; in a run that also makes the song,
  the parts wait for it (D4) and then both cards take them. **Measurement on the 5060 Ti and on both cards: pending**, because that card has 7.7 GB taken by a HeartMuLa
  service that was running (not started by this work) and the decoder needs about 6.7 GB; the figures go here when the card is free (task 2.5).

### D4c. Small cards and CPU: an estimate before the run, nothing refused

The same run has to be usable on a card of 8 GB (the 8 GB pass of `extend-8gb-video`) and on a machine with no usable card. Nothing is refused for being slow:
the person is told how long it will take and can ask for fewer parts.

- **Measure** (task 2.6) the run of a song with five parts on an 8 GB card (the owner's 8 GB machine; whether the SFT model that `extract` needs fits there
  at all, and in which quantisation, is part of the result) and on CPU only (`CUDA_VISIBLE_DEVICES` empty), as in D4b: total time, time of the first part and of
  each next one, peak memory. Written here with the machine named. `GET /api/estimate` does not cover music projects, so this has its own estimate.
- **The estimate** is a function of what was measured and of the machine: for each part, seconds from the machine's own history of the phases of the same
  task when there are enough runs (the source `history`, as `GET /api/stats/phase-duration`), else from a table of the measures above scaled by the card's VRAM
  tier (`table`), or mixed. The tiers are the ones of D4b: a card that fits the SFT model, a small card (8 GB) and no card. The song itself, when the run makes
  it, adds the time of a song of its length.
- **Where it is given:** `GET .../songs/{track}/parts/estimate?action=split|change|add&parts=a,b` answers before anything is written, and every `202` of the actions
  carries the same `estimate`. It says `seconds`, `per_part_seconds`, `device` (`gpu`, `gpu-small` or `cpu`), `vram_mb`, its `source` and `notices`. The client chooses
  fewer parts by asking again with a shorter `parts` list: the route is cheap and does not touch the project. For a song that asks for its parts and is not made yet, the
  estimate includes the song.
- **Plain warning.** On CPU, or when the model has to be offloaded on a small card, `notices` carries `{code: "cpu_slow"` (or `"gpu_small_slow"`)`, message}` saying in
  plain words how long it will take. It is a notice, never an error: the actions answer `202` all the same.
- The table lives with the other capability figures, with the machine and the date of each measure; an unmeasured tier says `source: table` and
  `measured: false`, so a client can say "about" or "not measured here".

**Measurement (task 2.6).**
- *CPU only* (2026-12-19, this machine, `CUDA_VISIBLE_DEVICES` empty, 14 threads, SFT Q8): an `extract` of a 30-second song took **126 s** (the 50 steps of the model 95 s, the decoder
  15 s, the rest loading): about **4.2 s of work for each second of song**, so a call for a 2-minute song is about 8 minutes and five parts about 40 minutes. This is the figure
  of the `cpu` tier of the table. Files in `deploy/add-song-parts/timing/cpu/`.
- *The card that fits* (RTX 4070 12 GB, D4b): 12.7 s a call for 2 minutes of song, 0.106 s for each second of song.
- *An 8 GB card*: **not measured here** (no such card on this machine; it is a task of the owner's 8 GB machine, 2.6). The table says `gpu-small` three times the time of the
  big card with `measured: false`, so a client says "about"; the first runs on such a machine give the history the figures that replace it.
- *Where the estimate lives:* `workspace.Handler.EstimateParts` (tier by the memory of the biggest card: under 10 GB is small, none is CPU), with the history of each call of
  `extract`, `add` and `complete` per second of song (`part-extract`, `part-add`, `part-complete` samples written at the end of every run of parts) replacing the table after
  three runs. The time of making the song itself is three calls of a part and is never marked as measured.

### D5. Change and add

- The source of a change of part `p`: the mix `<song>-without-<p>`, written (or rewritten) at the request: the current take of every other part, with the
  volume and mute the parts mix has (what the person hears), no solo. When there is no other part the source is the song itself (`song:<song>/<variant>`).
- The tracks (D6): `add` (lego) with `part: p`, `prompt` as the caption, `seed` when given (and then the same request is the same take: the track id is derived from
  the next free `n`, and a repeated request with the same seed and prompt finds the track it already has and writes nothing), `variants: 1`.
- Adding a part that is not there is the same with `p` new (`lego`, then the extract of D6); several parts at once is one `complete` track (`parts`), then an
  `extract` per part from its output. A part already there is `409`.
- On success the clip of `p` in the parts mix names the new track (the new take is the current one); the old track and its audio stay.

### D6. The output of `add` holds the whole song — measured by listening

`add` and `complete` regenerate every frame of the source's length. The upstream says the content of the output is model-dependent and unverified; the
2026-12-18 spike found only that the output does not contain the source samples (correlation 0).

**Measurement (2026-12-19, the owner, listening to `deploy/music-arranger/spike-lego-sft` and `spike-complete-sft`, SFT model of the catalog):**
- The `lego` (`add`) output is **the whole song with the new part in it**, not the part alone.
- The owner prefers `lego` to `complete` (little difference). So **change and add of one part use `lego`**, and `complete` is used only when several parts
  are added at once.

So the part is never the engine's output as it is. A change or an add of one part is **two tracks in one run**, in order (D4):
1. `<song>-<part>-<n>-raw`: an `add` of the part (`lego`) on the source (D5), with `part_raw: true`. Its output is an intermediate file: it is kept (so
   the take can be explained and made again) and it is **never shown as a part** or as a take.
2. `<song>-<part>-<n>`: an `extract` of that part on the output of the first (source `song:<raw>`). Its audio is the take of the part.

Several new parts at once: one `complete` track (`part_raw`, `parts`), then one `extract` per part on its output. Both phases of each track show in the run events.

An objective check goes with it, as a guard and not as a gate: a test that, on the spike pair, the output of `add` is nearer to the whole song than to a part-only
file (the ten-band long-term spectrum in dB, centred, against two controls: the song itself and an `extract` of the same part), and that the chained extract
is nearer to the part-only control than the raw output is. Task 1.1 records the numbers here; a result that contradicts the listening is reported to the
owner and does not change the chain, which is correct in either case.

**Result of the objective check (2026-12-19, SFT Q8, RTX 4070, 30 s spike song; files in the deploy folder `add-song-parts/measure/`):** it does **not** separate the
cases, so it neither confirms nor contradicts the listening, which decides.
- *Ten-band spectrum* (`scripts/partsband`): the two controls (the song and an `extract` of its drums) are only 0.83 dB apart, and every output is nearer the part-only
  control by a little: `lego` 1.85 dB to the song and 1.47 to the part-only; `complete` 0.68 and 0.48; the extract of the drums from the `lego` output 2.30 and 1.85, from the
  `complete` output 1.32 and 0.77. A gap that small is inside the margin the method needs to say anything.
- *The level of another part*: an `extract` of `bass` and of `vocals` from the song, from the `lego` output, from the `complete` output and even from the drums-only extract
  all come out at the same loudness (mean volume -10.7 to -12.4 dB; the song's vocals -14.0 dB). The engine does not return silence for a part that is not in the
  input: it **regenerates** one. That is why the check cannot tell the whole song from a part by what an extract finds in it, and it is the reason for the honest notes
  of the spec: a part is something the engine makes, not something it finds. It also means a part asked for that the song does not have comes out as sound.
The chain of this decision stays as it is: extract the part from the `add` output.

### D7. The mixer and solo

`PATCH .../parts/mix` writes `volume` to the clip's `gain` (0 to `MaxClipGain`, 2), `mute` and `solo` to its flags, in the definition, and renders the mix again
(a cheap render with the mix renderer the stems and the sources already use) so that the audio a client plays is the mix as now set. It answers `409`
while a run is active, like the other editing routes.

`solo` is a property of any clip, not only of the parts: when one clip of a mix has it, the clips without it are left out of that mix's sound. It is in
the mix's cache key only when set, so a mix without solo is described, keyed and rendered as before (golden test against the hash the code before this
change gave). The stems zip ignores `solo` and leaves out only muted clips: it is the "download all", not what is heard.

### D8. The takes of a part

A take is a track of the part (D1); its number is the `n` of its id (1 for the first), so deleting others never renumbers it. The **current** take is the
one the clip of the part in the parts mix names. `PUT .../current` rewrites that clip. `keep` deletes the other tracks of the part (files, entries and
mix clips through the helpers the song keep route already uses, which move clips and list the mixes touched) and makes the kept one current. A part that has
a raw track keeps it with its take and removes it with it. Removing a part (`DELETE`) takes its name out of `song_parts` and its clip out of the mix; the
tracks stay, so the take is there to listen to and to delete with the routes that delete a song's take; splitting again finds the tracks and adds the clip
back without a run when its take is current.

### D9. Reading

`GET .../parts` is computed, not stored: the part tracks of the song (by `part_of`), the manifest (audio, hashes), the parts mix and the events of the last run
that named each track (the failure reason). State: `running` when the project's active run names the track, `failed` when the last run reported an error for it,
`stale` by D2, `ready` when its file exists, `pending` otherwise. The audio URL is the one the library already gives for a track's file.

### D10. Contract, docs and tests

`openapi.yaml` gets every route with schemas, states and errors (the contract tests in `internal/server` then keep it true); the notes of the spec go in
`docs/MUSIC_MODE.md` (Spanish copy too) and `docs/http-api.md`; a request for the dashboards says what screens the routes allow, with real samples. The
tests use the fake engine of the pipeline tests and the fake runner of the route tests: no model, no real process, and nothing named in them that is
private (the repository is public).

## Risks / Trade-offs

- [The extract of a part from the lego output is a worse part than the first extract of the song] → the take records how it was made (the `add` and its
  source) in the entry; the person chooses by ear and keeps what is best.
- [A part waits for its song and holds a card] → only in a run that makes both, only the card that took the part; the alternative (parts in the song's item)
  was rejected above.
- [The parts are not a cut of the song] → the notes in the docs and the contract say so; no residual part is offered.
- [Several writers of one definition] → every route works on the definition text in place with the project busy check, like the takes routes.
- [A name taken by a person's own track or mix] → `409`, never overwritten.
- [`solo` changes how a mix is rendered] → the key and the bytes of a mix without it are tested to be unchanged.

## Migration Plan

Nothing is migrated: the new fields are optional, an old definition loads as before, and a definition with them loads in an older server as an error naming the
unknown field, which is the existing behaviour for unknown fields. Rollback is reverting the commits.
