# Design

## Context

Today the unit of work on a card is the whole scene. `runItems` (`pipeline/scenes.go`) starts one worker per listed GPU and each takes the next scene; `gpuStage` in `runVideoOverlap` draws the picture and then animates it on that card. `runStaged` overlaps only CPU stages with a single card. Without `--gpu`, `defaultGPU` (`workspace/runs.go`) picks the card with the most free memory and pins the run to it, so with a 12 GB and a 16 GB card the 16 GB one does everything. `GPUStatus` already carries free and total memory, Ollama's share and a measured `speed_factor` per card. Footprints of the models (`renderFootprint`, `animateFootprint`) and the RAM budget (`sched.Budget`) already exist. See proposal.md for the motivation.

Measured before (not now): LTX 2.3 takes 116 s per clip on the 4070; a picture takes about 20 s. So the picture is cheap next to the video and a plain split by phase saves little when both cards can animate; the gain is in using the second card at all and in models that only fit in one.

## Goals / Non-Goals

**Goals:**
- Decide the placement from what is detected, with no setting to touch, and say what was decided and why.
- No card able to work stays idle.
- Same output (hashes, order, seeds) whatever the plan.

**Non-Goals:**
- Splitting one model across cards (tensor or pipeline parallelism inside `sd`).
- Changing music mode, which already shares songs among cards.
- Planning across several projects or runs at once (one run at a time stays the rule).
- Making the card the 5060 Ti is "faster" a reason to starve the other one: speed only orders the choice.

## Decisions

### D1. A pure planner, in its own file

`pipeline.PlanGPUs(cards []Card, need Needs, opts PlanOptions) Plan` takes the cards (index, total, free, ollama, speed factor), what the project needs (`Render`, `Animate` bytes, number of drawn and animated scenes, whether it has scenes the planner cannot split) and the user's overrides, and returns the mode, the cards for each kind of job and the reason. No I/O, so it is tested with fake cards and never touches a GPU. The server fills `Card` from `QueryGPUs`; the CLI fills it from the same detector (`machine`).
Alternative: decide inside `GPUForRun`. Rejected: the CLI would not get it and it could not be tested without the server.

### D2. Capacity from free memory, from the capability table

A card can run a job when the memory it can offer covers the job's need: `min(total - 400 MB, free)`, with no extra gigabyte. (The first version asked `free - 400 MB >= need + 1 GB`; videoclip2 showed it was too strict: the 12 GB card ran LTX 2.3 33 times, peaking at 11 282 MB against the 11 520 MB of the table, and the plan would have left it out. Free memory already holds what the desktop and other programs use, so the 400 MB is not taken off twice.) Free memory is read at the start of the run, so what Ollama or another program holds counts. `need` is the `vram_mb` of the row of the capability table that the project's engine has (`videoRowID`, `ideogramRowID`), or the size of the model files when the row has no figure (an upper bound: it counts the text encoder). **The low-VRAM mode is not counted**: a card that would run the video only in the low mode is not a video card, and when no card takes the model as it is the plan is `none` and the run goes on the best card with the handling it has.

### D2b. The RAM decides how many videos run at once

Two LTX videos need 2 x 27.6 GiB of RAM by the budget (`files x 1.15`, against what is available minus 4 GiB), more than a 62 GiB machine has, so the second video waits for the first: in videoclip2 the 67 animations overlapped for 0 s although both cards animated, and the cards took turns. `Needs.AnimateSlots` is how many videos fit the budget at once (at least 1; 0 when the RAM or the files are not known, and then no limit is applied). When there are more cards able to animate than slots, the fastest ones animate (as many as slots) and the others draw the pictures: with one slot the second card animating would only wait. The speed that decides is `Card.AnimateSpeed`, the median ratio of the card's own `animate` samples (calibration), else the general `Speed`; videoclip2 measured the 4070 at 108 s per clip and the 5060 Ti at 137 s while the general factor said the opposite (pictures weigh in it).

### D2c. Which card ran a phase

`phase_start` and `phase_end` of `render` and `animate` carry `gpu` (the index of the card, from `CUDA_VISIBLE_DEVICES`) when the run pinned one. Calibration attributes each phase to the card of its `gpu`, so a run on several cards feeds the speed of each; before, a run on several cards fed none (its `GPU` option was not one index).

### D3. Modes, in this order

1. One card, or none readable: `single` (today).
2. The run names its GPUs: `scene` over them (today). A `gpu_plan` other than `auto` wins over the choice below.
3. No animated scene: `scene` over every card able to draw.
4. Two or more cards able to run both jobs: `scene`, unless the RAM lets fewer videos run at once than there are cards able to animate: then `phase`, with the fastest cards animating and the rest drawing (D2b).
5. At least one card for video and at least one for pictures only: `phase`.
6. No card for video: `none`, the best card, today's behaviour and warnings.
Order of cards inside a mode: by `speed_factor` when known, else by free memory, only to break ties of who takes the next job; the cards that animate, by `AnimateSpeed`.
Alternative: always `phase` when two cards. Rejected: when both can animate, every card animating is the larger gain; the picture job is short.

### D4. Two queues in `phase` mode, pulled by the cards

A new runner next to `runItems`, `runPhases`, keeps two ordered lists (picture jobs, video jobs in project order). One worker per card. A picture-only card pulls picture jobs. A video card pulls the first video job whose picture is ready; if none is, a picture job; if none, it waits or ends. A job runs with `CUDA_VISIBLE_DEVICES` of its card, exactly as `runItems` does now, so a card never has two jobs. The first error cancels the rest and emits the "stopped:" events as `runItems` does.
`gpuStage` is split into `drawStage` (render) and `animateStage` (animate); the sequential and `scene` paths call both in a row, so their invocations and events do not change. The picture lock (`lockPicture`) and `sceneDone` already serialise the picture needed as first or last frame and the `depends_on` chain; the picture job takes the same lock the video job waits on.
Alternative: static assignment (card A all pictures, card B all videos). Rejected: the small card ends early and idles, which is the complaint; the pull model keeps both busy and lets the big card help.

### D5. RAM and CPU stages are unchanged

Each job reserves its memory from the shared `sched.Budget` as now (the picture reserve is `renderBytes`, the video one `animateBytes`); two jobs of different kinds can be in flight together if the RAM allows, otherwise one waits. Narration, probe and clip stay on the CPU stages as they are; `--overlap` stays tied to a single card and is ignored in `phase` and `scene` modes with the same warning.

### D6. What cannot be split falls back

A project with motion graphics, overlays (a browser and maybe an LLM) or Blender scenes (Cycles takes a card) is planned as `scene` or `single` with a warning, not `phase`. Same rule as `overlapBlocker`.

### D7. The plan is public

`Plan` is written in a `warn` event at the start of the run (scene `_global`, "gpu plan (mode): reason"; the stream has no event for information and the low-memory mode already uses a warning the same way) and returned by a read-only `GET /api/projects/{id}/gpu-plan` (the dashboard can show "pictures: 4070, videos: 5060 Ti" before launching). `RunRequest.gpu` keeps its meaning; `RunRequest.gpu_plan` (`auto`, `scene`, `phase`, `single`) overrides. The CLI gets `--gpu-plan` with the same values. `PlanRun` calls the planner and fills `gpu` and `gpu_plan` of the request, and the other callers (`managed.go`, `musicmotion.go`) use it too; music keeps `musicGPUs`. The record of the run keeps `gpu` (the cards of the plan); a column for the plan would need a migration of the database and is left for later.

### D9. The plan is made over the cards no other run holds

The server gives a card to one run at a time (lanes). Pinning a run to every card would stop two projects launched together from running side by side, as they do today because each picks the card with most free memory at that moment. So `PlanRun` plans over the cards that no active or queued run holds (`busyLanes`); if every card is held it falls back to `defaultGPU` and waits as before. The pipeline plans again when it starts, over the cards the run was given and the memory free by then, to settle the roles (`phase` or `scene`). A run planned over both cards makes a second one wait for them; that is the price of using both.

### D8. Measurement is a separate, later step

The planner is written and tested with fake cards. The real timings (picture and video per card, `scene` against `phase`) are taken only when the server is not rendering, and the result is recorded in this design, as the earlier changes did.

## Risks / Trade-offs

- Two `sd` processes of different kinds in flight raise host RAM and disk traffic; the budget serialises them if they do not fit, so the plan can be slower than expected on a tight machine. The first measurement decides whether `phase` stays the automatic choice.
- Events of picture and video of one scene may interleave with those of other scenes; consumers already correlate by `scene_id` (`docs/events.md`).
- A card whose free memory is read wrong (a transient peak by the desktop) can be left out of a plan. The plan is made once per run and the warning names the card, so it can be forced with `gpu`.
- Changing the default for runs that name no GPU means a second card now gets work where it did not. If a user wanted it free for another program, `gpu_plan: single` or the setting for the default card brings the old behaviour back.
- Different cards give a slightly different picture for the same seed in some drivers; the cache key does not include the card, so a cached picture is reused whichever card drew it (as with `--gpu 0,1` today).

## Open Questions

- Does the 12 GB card hold the video models in use (LTX 2.3 does; Wan 2.2 5B Q4 needs 6 GB per `machine-capabilities`; the 14B ones do not)? The planner answers it per model, but the measurement should confirm.
- Should the dashboard offer a switch ("one card / both") or only show the plan? Proposed: show it, with the override in the launch dialog.
