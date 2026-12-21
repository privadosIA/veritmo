# Tasks: add-music-arranger-and-takes

**When**: after `add-cpp-music-engines`, as phase 2 of `docs/MUSIC_STUDIO_PLAN.md`. Commit messages in Spanish. **(owner)** marks the owner's tasks.

## 1. Arranger

- [x] 1.1 Read the pinned acestep.cpp: the task types its synthesis takes (lego, complete), the part names, how `complete` takes its parts. Write the
  findings in design D1. If neither task is there, move group 1 to a change of its own, `add-music-arranger` (with the note and the upstream request), and go on with
  groups 2 to 4; note the move when this change is archived.
  Done 2026-12-18: both tasks are there and run with the SFT model already in the catalog; findings in D1, samples in `deploy/music-arranger/`. The arranger stays here.
- [x] 1.2 `task: add` and `task: complete` (D1): sources from a song, a mix or a file; tempo and key given; validation; staleness by the source's
  hash. Verify: config tests; pipeline tests with a fake engine (request fields, source rendered first, takes as variants).
  Done 2026-12-18, and run for real with the SFT model (`add` with 2 takes and `complete`, 3 runs: the third makes nothing again). The real run found two
  things the fake engine could not: the exported song changes its bytes at every run (so the take reads the cached synthesis, D1), and a measured tempo can be
  wrong with a confidence that looks fine (so the tempo is only given when known, D1). Samples in `deploy/music-arranger/e2e/`.
- [x] 1.3 **(owner)** Add drums and bass to one of your songs, and complete a voice-and-guitar sketch; listen.
  Done 2026-12-19: the owner listened to `deploy/music-arranger/spike-lego-sft` and `spike-complete-sft`. The `lego` (`add`) output is **the whole song with the new part in it**, not the part
  alone; he prefers `lego` to `complete` (little difference). Written in design D1; `add-song-parts` builds on it (change and add use `lego`, then an `extract` of the part on its output).

Commit: `Arreglista: añadir una parte a una canción o completar un boceto con las tareas de ACE-Step`

## 2. Takes

- [x] 2.1 `best`, the best take by default in mixes and sources, `PUT .../best`, `POST .../keep/{variant}` with confirmation (D2); openapi. Verify:
  route tests (keep, no confirmation, busy project, the kept take keeps its number and file, clips of a mix moved to it, the mixes touched listed).
  Done 2026-12-18 (route `POST .../{variant}/keep`, see D2; plus `keep` so that a run does not make the deleted takes again). The busy-project answer (409) is
  not covered by a test: the run manager that tells it cannot be set from the route tests; the handler uses the same check as the song delete.

Commit: `Tomas: marcar la mejor y quedarse solo con ella`

## 3. Effects and stems

- [x] 3.1 Clip effects (D3): validation, filter graph in fixed order, cache key. Verify: a test that a mix without effects keeps its bytes and key; a
  filter-graph golden per effect; range errors; the reverb's impulse response is the same on every run, and a listening check of it: if it does not pass
  for a room, rename the effect `echo` (D3). Done except that last listening judgement, which is the owner's (4.2): samples in `deploy/music-arranger/effects/`.
- [x] 3.2 Stems export (D4). Verify: a test with two clips at different starts; muted clips left out.

Commit: `Mezclas: efectos por clip (ecualizador, compresor, reverb, panorama, filtros) y exportar las pistas por separado`

## 4. Docs, dashboard, close

- [x] 4.1 Docs ES and EN (MUSIC_MODE), CHANGELOG; request to `dashboards-lab` (D5) with real samples.
- [ ] 4.2 **(owner)** Choose the best of three takes, add effects to a voice, export the stems and open them in another program. Also judge the reverb of 3.1 by ear (`effects/` in the deploy folder): a room, or rename it `echo`. (2026-12-18: the owner listened to `fx-4` and `fx-5` and it sounds like a room: it stays `reverb`.)
- [x] 4.3 `go build ./...`, `go vet ./...`, the full `go test ./...` in both editions with exit codes checked; `openspec validate
  add-music-arranger-and-takes`. Archive in its own commit after 1.3 and 4.2.
