## MODIFIED Requirements

### Requirement: Scenes are distributed across the listed GPUs

When more than one GPU is listed, the pipeline SHALL run one scene at a time on each listed GPU, handing the next unprocessed scene (in project order) to whichever GPU becomes free first. Every phase of a scene (narration, render, animate, clip, export) SHALL run for that scene on the GPU it was assigned, with that GPU as the only visible device for `sd`, unless the placement plan is `phase` (see `gpu-job-placement`), in which case the render and the animate of a scene MAY run on different GPUs, each phase with its own GPU as the only visible device. With zero or one GPU listed the run SHALL behave exactly as before: scenes processed one after another, same invocations, same event order.

#### Scenario: two GPUs process two scenes at once
- **WHEN** a project with 4 scenes runs with GPUs `0,1` in `scene` mode
- **THEN** scenes 1 and 2 start on GPUs 0 and 1 respectively before either finishes
- **AND** scene 3 starts on whichever GPU finishes its scene first
- **AND** every `sd` invocation of a scene carries the `CUDA_VISIBLE_DEVICES` of its assigned GPU

#### Scenario: single GPU is unchanged
- **WHEN** a run lists one GPU or none
- **THEN** the sequence of subprocess invocations and events equals the current sequential run

#### Scenario: render and animate on different GPUs
- **WHEN** the plan is `phase` with GPU 0 for pictures and GPU 1 for videos
- **THEN** the render of a scene carries `CUDA_VISIBLE_DEVICES=0` and its animate carries `CUDA_VISIBLE_DEVICES=1`
- **AND** a GPU never has two `sd` invocations at once
