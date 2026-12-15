# Tasks

Nothing here may restart or load the real server on :4666 while it renders, and no test may use a card: the planner and the runner are tested with fake cards and fake runners. Real timings (task 6) wait until the server is idle.

## 1. Planner

- [x] 1.1 Add `Card`, `Needs`, `PlanOptions`, `Plan` and `PlanGPUs` (pure function) in `internal/project/pipeline/gpuplan.go`, following D1 to D3 and D6
- [x] 1.2 Capacity rule of D2 (free memory, margins, low-VRAM need) and ordering of cards by `speed_factor` then free memory
- [x] 1.3 Table-driven tests with fake cards: one card, two cards that both animate, 12 + 16 GB with a 14 GB video model, no animated scene, nothing fits, cards unreadable, named GPU list, `gpu_plan` override, project with motion graphics, overlays or Blender (fallback with warning)

## 2. Splitting the GPU stage

- [x] 2.1 Split `gpuStage` of `runVideoOverlap` into `drawStage` and `animateStage`; the sequential and `runItems` paths call both in a row (no change of invocations or events)
- [x] 2.2 Keep `lockPicture` and `sceneDone` working across the two stages (the picture job holds the lock the video job waits on)
- [x] 2.3 Test that the sequence of invocations and events with one card and in `scene` mode equals the previous one

## 3. Two-queue runner

- [x] 3.1 Add `runPhases` in `scenes.go` (D4): a worker per card, picture-only cards pull pictures, video cards pull a ready video or else a picture, `CUDA_VISIBLE_DEVICES` per job, first error cancels with the "stopped:" events
- [x] 3.2 Tests with fake runners: the small card draws ahead; the large card draws when no video is ready; a card never has two jobs; `end_from` and `depends_on` order; failure cancels and closes open phases; output order by scene index; run under `-race`
- [x] 3.3 Same hashes and manifest in `scene` and `phase` for the same project and seeds (fake runner)
- [x] 3.4 RAM budget: two jobs of different kinds wait for each other when the budget does not hold both, and a job larger than the budget runs alone

## 4. Wiring

- [x] 4.1 `RunPipeline` calls the planner when the run lists no GPU or sets `gpu_plan`, announces the plan in a `gpu_plan` event and picks `runItems`, `runPhases` or the single path
- [x] 4.2 `PlanRun` (and `GPUForRun`) in `workspace/runs.go` plan over the cards no other run holds (the default no longer pins the whole run to the card with most free memory; D9); `musicGPUs` stays for music; `managed.go` and `musicmotion.go` follow
- [x] 4.3 `RunRequest.gpu_plan` (the plan is in the run's events, not a new column: no migration); `GET /api/projects/{id}/gpu-plan` (read-only, no process started); `--gpu-plan` in `cmd/veritmo`
- [x] 4.4 Cards read at the start of the run include what Ollama holds (`OllamaMB`); warning naming a card left out for lack of memory

## 5. Documentation

- [x] 5.1 `internal/server/openapi.yaml` and `docs/http-api.md` (new route, `gpu_plan`), CLI docs in EN and ES (`docs/events.md` unchanged: the plan is a `warn`)
- [x] 5.2 CHANGELOG (EN and ES) under Unreleased
- [x] 5.3 Tests of the two editions of the build (`-tags private` and public) for the touched packages and their dependants only (`pipeline`, `workspace`, `server`, `cmd/veritmo`); do not run `internal/music/...`

## 6. Corrections from videoclip2 (2026-12-14)

- [x] 6.0a The picture to edit of an Ideogram retouch is kept whole (no crop) at the size of the retouch, and its key says so (`ref_fit`); the others fit as before
- [x] 6.0b Capacity rule `min(total - 400, free) >= need` (no extra GB); `AnimateSlots` from the RAM budget; the fastest cards animate (`AnimateSpeed` from the calibration of `animate`)
- [x] 6.0c `phase_start/end` carry `gpu`; calibration attributes each phase to its card
- [x] 6.0d A scene with `retouch` in a project without `defaults.retouch` warns that the reference is ignored

## 7. Measurement (only when the real server is not rendering)

- [ ] 7.1 With the server idle, time one picture and one video on each card alone, and the same short project in `single`, `scene` and `phase`; write the figures in this change's design
- [ ] 7.2 Decide from them whether `phase` stays the automatic choice when one card cannot animate and whether `scene` is right when both can; adjust D3 if not
- [ ] 7.3 Archive the change and, with the user's go, restart the real server so it uses the new plan
