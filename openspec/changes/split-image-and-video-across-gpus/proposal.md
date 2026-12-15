# Proposal

## Why

A machine with two cards of different size (here an RTX 4070 of 12 GB and an RTX 5060 Ti of 16 GB) uses them badly today. With `--gpu 0,1` every scene runs whole (picture, then video) on one card, so a video model that only fits in the bigger card cannot be used by both. Without `--gpu`, a video project runs on the single card with the most free memory (`defaultGPU`), so the 5060 Ti carries all the work and the 4070 sits idle; the user sees it on every run. Nobody tells the program "draw on this one, animate on that one": it should look at the cards it finds and decide for itself where each kind of job goes, and say what it chose.

## What Changes

- A **placement plan** is made at the start of every video run from the cards detected (`QueryGPUs`: index, total and free memory, measured `speed_factor`) and the sizes of the models the project needs (`renderFootprint` and `animateFootprint`). It has one of four modes: `single` (one card), `scene` (what `--gpu 0,1` does today), `phase` (cards that cannot animate draw the pictures; cards that can animate take the videos and, when no video is ready, draw a picture too) or `none` (no card fits: today's low-VRAM behaviour).
- In `phase` mode the GPU stage of a scene is split in two jobs, `image` and `video`, pulled from two queues by the cards that can run each. A video job waits for its picture (`depends_on`, `end_from`), reusing the picture lock and `sceneDone`. A card still runs one job at a time.
- The plan is the default when the run names no GPU and the machine has two or more cards (today it picks one card). A run that names its GPUs (`gpu: "0,1"`) keeps its meaning (`scene` mode); a new `gpu_plan` field (`auto`, `scene`, `phase`, `single`) overrides the choice.
- The plan and the reason for it are shown: in a `warn` event at the start of the run (the stream has no event for information, as with the low-memory mode) and in a read-only `GET /api/projects/{id}/gpu-plan` that answers what a run would do now, without starting anything. The run record is not given a new column (that would need a database migration): the events keep it.
- The plan is made over the cards **no other run holds or waits for**, so two projects launched together still go to different cards, as they do today.
- With one card, with no animated scene, or in a project with motion graphics, overlays or Blender scenes, the run behaves as today (the last two with a warning, as `--overlap` does).
- No card that can do some of the work is left idle: a card too small for the video model draws pictures, and one that can do both takes whichever job is waiting.
- Nothing changes for music mode (it already shares songs among cards) or for the local assistant's use of the cards.

## Capabilities

### New Capabilities
- `gpu-job-placement`: how the cards of the machine are read, how each kind of job (picture, video) is assigned to the cards that can run it, what the plan says and how to see it before running.

### Modified Capabilities
- `parallel-scenes`: today every phase of a scene runs on the one GPU the scene was given; in `phase` mode the picture and the video of a scene may run on different cards. The one-job-per-card, RAM budget, ordered output and stop-on-failure requirements keep holding.

## Impact

- `internal/project/pipeline`: `gpus.go` (plan type and pure planner), `scenes.go` (a two-queue runner next to `runItems` and `runStaged`), `pipeline.go` (`gpuStage` split into `drawStage` and `animateStage`; the plan is announced).
- `internal/server/workspace`: `runs.go` (`PlanRun` asks the planner over the free cards; `gpu_plan` in `RunRequest`), `gpuplan.go` (the route), `environment.go` (reads cards, unchanged), a new `GET /api/projects/{id}/gpu-plan`; `docs/openapi.yaml`, `docs/cli` (EN/ES), `CHANGELOG`.
- `cmd/veritmo`: a `--gpu-plan` flag next to `--gpu`.
- Interacts with `share-gpu-with-local-llm` (a card that Ollama holds counts for the memory it leaves) and with the low-VRAM profile (a card that only animates in low mode is a video card).
- Not touched while this is only planned: the real server on :4666 keeps rendering; nothing is restarted and no card is used to make the plan or the tests (fake cards).
