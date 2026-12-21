# Design: add-music-arranger-and-takes

## D1. The ACE-Step tasks for parts

Task 1.1 reads acestep.cpp (the version Veritmo pins) for:
- the task types its synthesis request accepts;
- the names of the parts that "lego" takes;
- whether "complete" takes a list of parts.

What it finds is written into this design before task 1.2 starts. If neither task is there, the arranger (group 1) leaves this change for a change of
its own, `add-music-arranger`, written when acestep.cpp has them, with the upstream request; this change keeps takes, effects and stems, and the move is
noted when it is archived. D1 and the arranger requirements below then go to that change.

### Findings of task 1.1 (read in `third_party/acestep.cpp` at the pinned commit `d881ad2`, and run on 2026-12-18)

- The arranger stays in this change: both tasks are there. `task_type` takes `text2music`, `cover`, `cover-nofsq`, `repaint`, `lego`, `extract` and `complete`;
  the request struct and `BuildRequest` already carry `task_type` and `track`, and `ace-synth --src-audio <file> --request <json>` is how Veritmo already runs
  cover, repaint and extract. There is no CLI flag for lego or complete: the request's `task_type` is enough.
- The part names are the ones `extract` already uses (`config.MusicStems`): `vocals`, `backing_vocals`, `drums`, `bass`, `guitar`, `keyboard`, `percussion`,
  `strings`, `synth`, `fx`, `brass`, `woodwinds`. Other names are passed through with a warning, so Veritmo validates against the list.
- `lego` takes one part in `track` and the song as `--src-audio`; the region is optional (`repainting_start` and `repainting_end`).
  `complete` takes the source as a single isolated stem and `track` for what to add; several parts go in one string, `"drums | bass"`
  (verified: `track: "drums | bass"` runs). The output lasts as long as the source and every frame is regenerated, with nothing spliced or extended.
- Models: the upstream paragraph says lego needs the base DiT and that SFT does not support it, while its compatibility table says base and SFT both do.
  **Measured**: with `acestep-v15-sft-Q8_0.gguf` (already in the catalog) both `lego` (`track: drums`) and `complete` (`track: drums | bass`) ran, in about 6 s for
  30 s of audio on the RTX 5060 Ti, with no language model and with `inference_steps: 50`, `guidance_scale: 1`, `shift: 1`. Turbo is refused, as it is for
  `extract`. So no new model is needed: the check is the same one `extract` has on `defaults.music.synth_model` (not turbo).
- Heard by the owner on 2026-12-19 (task 1.3), listening to the samples below: the `lego` output is **the whole song with the new part in it**, not the part alone, and he
  prefers `lego` to `complete` (little difference). So the output cannot be laid over the song as it is (correlation with the source ≈ 0, and it already holds the song): a
  take is kept as the engine made it and, to get the part alone, the part is extracted from it (`add-song-parts`, D6).
- Samples: `deploy/music-arranger/spike-lego-sft/` and `spike-complete-sft/`.

`config.Track`:
- `Task: add` maps to the engine's lego task with `track: <part>`, and `Task: complete` to the complete task with its parts;
- `Source` may name a song of the project (`song: <track>[/<variant>]`), a mix (`mix: <id>`) or a source file;
- a song is read as the engine made it (the cached synthesis, not the exported file, which is tagged again at every run and would make the take stale at
  every run; an own song has no cache file and is read as exported), a mix is rendered to a WAV in the cache by the existing mix renderer, and a file is
  read as it is; the engine reads mp3 and wav, so a song needs no conversion;
- the length is the source's. The tempo and key given to the engine are the ones the track names, else the ones the source song is known to have (its
  track's `bpm` and `keyscale`, or what its last run recorded, only when that record is of the same audio: the manifest entry holds `synth_sha256`), else the
  key measured with `audiomeasure` when it is sure of it (confidence 0.5 or more). **The tempo is never measured**: on a song made at 125 bpm the measure gave
  82 with a confidence of 0.31, and a wrong tempo misleads the engine; the key was right (A minor, confidence 1.0) in the songs tried;
- a song of the project has to exist before the track that reads it runs (a run does not order the tracks by what they read): a source that is not there is an
  error naming it, and a source that needs the track's own song, directly or through a mix, is refused by validation.

Validation:
- `part` must be in the list the engine takes, and `parts` must be non-empty for `complete`;
- `add` and `complete` refuse the fields of a new song, as the other tasks do.

The result is a new track whose entry records `task`, `part` or `parts`, and the source with its hash (`source_sha`). A source that changes makes it stale, as a
regenerated song does for a mix.

## D2. The best take

- `Track.Best` (1-based, optional, like the `variant` of a mix clip) names the variant that is the best take; `Track.Keep` makes a run make only that one.
- `GET /api/library` marks it (`best: true`, only for a track with several takes: with one it would mean nothing), and a mix clip or a song source (`song:<track>`)
  with no variant takes it, or 1 when there is none. A mix is made again when its best take changes: the hash holds the variant the clip plays.
- `PUT /api/projects/{id}/songs/{track}/best {variant}` sets it. **`variant` is 0-based here**, as in every other route under `songs/{track}/{variant}` and in the
  manifest and the library, while the definition (`best`, a clip's `variant`) is 1-based; the route translates.
- `POST /api/projects/{id}/songs/{track}/{variant}/keep {confirm: true}` (**deviation**: the plan said `.../keep/{variant}`, which Go's router refuses next to
  `.../{variant}/chop` because the two overlap on `/songs/x/keep/chop`; the variant goes before the verb, like `chop`):
  - deletes the other variants' files and entries, as the existing song delete does (the cover stays if another song uses it);
  - does not renumber: the kept take keeps its number and its file, `best` is set to it and `keep: true` is written, **so that a run makes only that one**
    (without it the next run would make the deleted takes again, from the cache, and the keeping would last until then); `variants` stays as it was;
  - every mix clip that named another variant of this track is moved to the kept one, and the answer lists the mixes touched (id, clips changed);
    a clip with no variant already follows `best`;
  - answers `409` while the project runs, `400` without `confirm` or for a variant that is not the track's, `404` for a take that was never made.
- Both routes edit the text of the definition in place and only check that it still loads: choosing a take is about the songs that exist, and must work
  on a machine with no music models installed (the whole-definition check of a run would refuse it there).

## D3. Effects per clip

`MixClip` gets optional `eq`, `compressor`, `reverb` (or `echo`, see below), `pan`, `highpass` and `lowpass`. Each one is validated in range:
- `eq` gains −24 to 24 dB, mid frequency 100 to 8000 Hz;
- `compressor`: threshold −60 to 0 dB, ratio 1 to 20, attack 0.1 to 200 ms, release 10 to 2000 ms, makeup 0 to 24 dB;
- `reverb` amount 0 to 1 and size 0 to 1;
- `pan` −1 to 1;
- cut-off frequencies 20 to 20000 Hz.

They are rendered per clip with ffmpeg in a fixed order: high-pass, low-pass, eq, compressor, reverb, pan, then the existing gain and fades:
- the eq uses `equalizer` bands at fixed low and high shelves and the given mid;
- the compressor uses `acompressor`;
- the reverb builds an impulse response on the fly (white noise with an exponential decay whose length follows `size`, seeded so it is the same every
  time), applies it with `afir` and mixes it by `amount`; no file is shipped. If a listening check (task 3.1) says it does not pass for a room, the
  effect is named `echo` in the API and the dashboard (the same `aecho` taps, amount and size) and no `reverb` is offered;
- the pan uses `pan` with constant power.

The cache key of a mix includes the effects. A clip with none produces the same filter graph, and so the same key and bytes, as today.

**Built (3.1, 2026-12-18), and where it differs from the text above:**
- The shelves are `bass` (low, 120 Hz) and `treble` (high, 6 kHz), the middle band an `equalizer` peaking at `mid_freq` (default 1 kHz); a band at 0 dB adds no filter. A tone well inside a shelf moves by its gain (measured +6 dB at 10 kHz, -9 dB at 50 Hz); one at 5 kHz moves by about half of the high shelf's, because the corner is at 6 kHz.
- The compressor takes its threshold and make-up in dB and converts them (`acompressor` wants linear); defaults threshold -18 dB, ratio 3, attack 20 ms, release 250 ms, make-up 0. A reverb defaults to amount 0.3 and size 0.5; an `eq` to 0 dB everywhere.
- The reverb: `afir` does not mix the dry sound in this ffmpeg and its default normalisation leaves the wet one 40 dB down, so the graph splits the clip (`asplit`), convolves one copy (`afir=irnorm=2`, which brings it to the level of the dry one: measured -14.2 dB against -14.7 dB), scales it by `amount` and sums the two (`amix normalize=0`). The impulse response is two seeded white noises (one per side), an exponential decay that falls 60 dB in `0.3 + 2.2 x size` seconds, a low-pass at 5 kHz and a 10 ms fade-in, so it is not a hiss nor a click; it is byte-identical on every run (checked). The tail is cut at the end of the clip: the clip does not grow.
- The pan is a balance, not a constant-power law: the clip keeps its own level at the centre and on the side it is moved to, and the other side follows a quarter sine (pan -0.4 gives left 1, right 0.642). A constant-power law would lower a centred clip by 3 dB and make a clip with `pan: 0` sound different from one with none.
- The key: the clip is described with its effects **resolved** (defaults filled in), so writing a default or leaving it out is the same key, and a clip with none is described exactly as before (checked against the hash the code before this change gave for a fixed mix). `mixGraphVersion` stays `1`.
- The listening check of the reverb needs a person: the measurable part is done (it rings, a bigger room rings longer, `amount: 0` adds nothing, same bytes every time) and samples are in `deploy/music-arranger/effects/`. Whether it passes for a room is the owner's (task 4.2); if not, the effect is renamed `echo` as above. The owner listened on 2026-12-18 and it sounds like a room: it stays `reverb`.
- Found on the way, not part of this change: the exported mp3 of a track carries `veritmo.recipe` with a `made` timestamp, so its bytes change on every run and a mix that uses a track is rendered again on every run (about 250 ms each) although nothing changed.

## D4. Stems export

`GET /api/projects/{id}/mixes/{mix}/stems` gives a zip of one WAV per clip that is not muted, named `<nn>-<clip track or file>.wav`:
- each one rendered with its effects, gain, fades and trims;
- padded with silence to its `start`, so that all start at 0 and line up in any program;
- the mix's sample rate;
- the zip also holds a short `README.txt` with the tempo and key when they were measured.

The zip is built on request and kept in the cache by the mix's key. Large mixes stream.

**Built (3.2, 2026-12-18):**
- The files are named by the number of the clip in the mix (`01-base.wav`, `02-voz.wav`; a muted clip's number is skipped, so a number is always the clip's place in the YAML) and a track with several takes adds `_v<take>`. WAV 16-bit at 44.1 kHz, the rate every mix is made at.
- Each stem is the very chain the clip has in the mix (the function that builds it is shared, and the golden graphs of the mixes did not change), then `apad` to the length of the mix. No master volume, normalisation or limiter: measured, the sum of the stems of a real two-clip mix peaks at +0.1 dBFS where the mix peaks at -0.4 dBFS, the 0.95 ceiling of its limiter.
- Kept in `cache/stems/<mix>-<key>.zip`, the key being the mix's own hash (clips with their effects, content of every file read, master settings) and a stems version. The master volume is not in a stem but is in that hash, so changing it makes the zip again for nothing; harmless. The zip a new one replaces is removed. It is served with `http.ServeContent`, so it streams and answers ranges.
- The tempo and key in the README are the ones recorded for each track (its definition, else its last run), not measured: a stem has no engine to feed.
- Refused with 404 (unknown mix), 409 (a run is active: it could be rewriting the songs), 422 (not a music project, a song not made yet, a source gone, every clip muted). The 409 has no test, as with `keep`.

## D5. Dashboard (request)

The request goes in `docs/requests/dashboards-lab-music-arranger.md`:
- **"Añadir una parte"** on a song: the part, the number of takes, then the takes as lanes over the song in a mix, to compare and keep.
- **Takes**: an A/B player at the same position (keys 1 to 4, Space), a star for the best, and "Quedarme con esta" with a confirmation.
- **Effects** per clip of a mix: simple controls, and a reset.
- **"Exportar pistas"** on a mix.

Both languages, with real samples.
