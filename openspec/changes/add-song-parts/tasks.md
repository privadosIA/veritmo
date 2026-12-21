# Tasks: add-song-parts

**When**: after `add-music-arranger-and-takes` (its tasks `add`, `complete`, `extract`, the best take, effects and the stems zip are used here). Commit messages in
Spanish, one commit per group. **(owner)** marks the owner's tasks. Tests use the fake engine and the fake runner, never the real system, and name nothing
private (the repository is public).

## 1. The model in the definition (D1, D2)

- [x] 1.1 `Track.PartOf`, `PartRaw`, `SongParts`, `Mix.PartsOf` and `Clip.Solo` in `config`, with the validation of D1 (the part's song exists, is not a part and comes
  first; names from `MusicStems`; no repeats; `song_parts` refused on a part; `part_raw` needs `part_of`). Verify: config tests for each refusal, the message naming the
  track and the field; a definition with none of the new fields loads and marshals to the same text as before.
- [x] 1.2 The names of D1 (`<song>-<part>`, `-<n>`, `-<n>-raw`, `<song>-parts`, `<song>-without-<part>`) and the rule that a track or mix with such an id that the routes
  did not write is never taken over. Verify: unit tests of the naming (valid ids, next free `n`, a name taken by a person's own track gives the conflict).
- [x] 1.3 The objective check of D6 as a one-off measurement script and a recorded result: the ten-band spectrum of the `add` output against the song and against an
  `extract` of the same part, on the spike pair. Write the numbers in D6 ("Result of the objective check"). Verify: the figures are in the design and the script is
  in `scripts/` with a test of its band function on generated tones (no real engine in the test).
  Done 2026-12-19: `scripts/partsband`; the check is inconclusive (controls 0.83 dB apart) and so is the level of another part (the engine regenerates, never returns silence): see D6.

Commit: `Partes de una canción: campos de la definición y validación`

## 2. The pipeline (D4, D7)

- [x] 2.1 `--only` and the run's `only` name several ids separated by commas (a run for a song, its parts and their mix; done 2026-12-19, it was a single id). A track whose source is `song:<X>`, with `X` also in the run, waits for `X`'s item and fails with "the song <X> did not finish" if it failed; cancelled with the
  run. Verify: pipeline tests with the fake engine on one GPU and on two (the part never starts before its song is exported; the failing song gives a failing part, no part reads
  a song that is not there); the events carry the phases of the song and then of each part under their track ids.
- [x] 2.2 `solo` in the mix renderer and its key (D7). Verify: a golden of the hash and the filter graph of a mix without solo equal to the ones before this change; a mix with
  one solo clip leaves out the others; the stems zip ignores `solo` and leaves out only muted clips.
- [x] 2.3 The chain of D6 in the pipeline: an `add` track marked `part_raw` followed by its `extract` in one run, and `complete` followed by one `extract` per part; the raw
  output is kept and the take records the `add` and its source. Verify: pipeline test with the fake engine that the take is the extract's audio, the raw file is kept, the
  entries say how each was made, and a repeated run with the same seed makes nothing again.

- [x] 2.4 A split, a song with parts, a change and an add are each one run whose events show the phases of every part and which renders the parts mix (`only` names the tracks and
  the mix). The idea of a resident model was measured and dropped (D4b: no time saved, and out of memory on 12 GB with the default tiles). Verify: pipeline test of a run of two parts and
  their mix (the phases of each part, the mix rendered by the same run, the manifest with the mix).
- [ ] 2.5 Measure (D4b): the 2-minute song, 5 parts, SFT model: the 4070 alone is done (68.8 s with the programs, 12.7 s a part); the RTX 5060 Ti alone and both cards together are
  still to do once that card is free of the HeartMuLa service that holds 7.7 GB of it; choose the default (one card or two) from the fastest and write the times in D4b. Verify: the
  table is in the design and the choice of cards for a run of parts follows it; samples of the parts in a deploy folder.
- [ ] 2.6 Measure (D4c) the same song with 5 parts on CPU only and **(owner)** on the 8 GB machine (does the SFT model fit, in which quantisation, the times and the
  memory); write them in D4c. Verify: the figures are in the design and in the table of the estimate with the machine and the date; samples in a deploy folder.

Commit: `Partes de una canción: un run por acción y medida del tiempo`

## 3. Writing the parts (D3, D5)

- [x] 3.1 `ensureSongParts` in `workspace`: the extract tracks, the parts mix with a clip per part and the names in `song_parts`, in one edit of the definition, idempotent, with
  the undo of `handleSongOwn` when the launch is refused; `Launch` calls it for the tracks that have `song_parts` not yet tracks. Verify: workspace tests (what is written,
  twice gives the same text, a refused launch leaves the definition as it was, a name taken by a person's own mix gives `409`, a definition with only `song_parts` gets its parts when launched).
- [x] 3.2 The helper mix `<song>-without-<part>` (current take of every other part with the volume and mute of the parts mix, no solo; the song itself when there is no other
  part) and the next free `n`. Verify: tests with one, two and no other part, with a muted part left out, and a repeated request with the same prompt and seed that writes nothing.

Commit: `Partes de una canción: escribir pistas y mezclas desde el servidor`

## 4. The routes (spec)

- [x] 4.1 `POST .../songs/{track}/parts` (split, `variant`, the model check, `200` when everything is there, `409` for another take, `422`, `404`) and
  `GET .../songs/{track}/parts` (states, URLs, takes, reasons, mix, volume, mute, solo). Verify: route tests for every scenario of "A song can be split" and "The parts can be read".
- [x] 4.2 `POST .../parts/{part}/change` and `POST .../parts` with `{part, prompt}` or `{parts, prompt}`: `add` for one part and `complete` for several, the extract chain, the current
  take moved, `409` for a part already there or a run active. Verify: route tests for the scenarios of "changed" and "added", the second take current and the first kept.
- [x] 4.3 `DELETE .../parts/{part}` and `PATCH .../parts/mix` (range of `volume`, `mute`, `solo`, the render, `409` with a run). Verify: route tests, including remove then split
  again without a run, and the stems zip of the parts mix with a muted and a soloed part.
- [x] 4.4 `PUT .../parts/{part}/current` and `POST .../parts/{part}/takes/{take}/keep`. Verify: route tests (back to the first take; keep with and without `confirm`; the mixes touched;
  the take numbers do not change after a keep).

- [x] 4.5 `GET .../songs/{track}/parts/estimate` and the `estimate` in every `202` (D4c): history, table by VRAM tier, the song included when it is not made, the notices for CPU
  and small cards, nothing refused. Verify: route tests with a fake machine of each tier (fits, 8 GB, no card), fewer parts giving less, the notice present on CPU and the action
  still `202`, the history taking over from the table when it has enough runs.

Commit: `Partes de una canción: dividir, leer, cambiar, añadir, quitar, mezclar y elegir tomas`

## 5. Contract and docs

- [x] 5.1 `openapi.yaml`: every route, schema, state and error of the spec, and the contract tests of `internal/server` covering them. Verify: the contract tests pass and fail when a
  route is taken out of the description.
- [x] 5.2 Docs: `docs/MUSIC_MODE.md` and `.es.md` (what the parts are, the four honest notes, the chain, the take), `docs/http-api.md`, `CHANGELOG` in both languages; the request for the
  dashboards in `docs/requests/music-dashboard-song-parts.md` with real samples (stems of one song). Verify: `scripts/check-docs.sh` passes.
- [x] 5.3 Close task 1.3 of `add-music-arranger-and-takes` with the owner's listening of 2026-12-19 (the `lego` output is the whole song; he prefers `lego` to `complete`) and write it in its
  design D1. Done 2026-12-19, while writing this change. Verify: the task is checked with its note and D1 has the finding instead of "not known without ears".

Commit: `Partes de una canción: contrato, documentación y petición al panel`

## 6. Close

- [x] 6.1 `go build ./...`, `go vet ./...` and the tests of the packages touched and of those that depend on them, in both editions, with exit codes checked; `openspec validate add-song-parts`.
- [ ] 6.2 **(owner)** Split one of your songs, change the drums with a prompt, add strings, mute and solo parts, download all; listen and judge whether the parts are good enough.
  Archive in its own commit after this.
