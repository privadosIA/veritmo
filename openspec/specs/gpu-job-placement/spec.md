# gpu-job-placement Specification

## Purpose
TBD - created by archiving change split-image-and-video-across-gpus. Update Purpose after archive.

## Requirements

### Requirement: The plan is made from the cards detected and the models the project needs

At the start of a video run the program SHALL read every card (index, total memory, free memory, measured speed factor) and SHALL compute the size each kind of job needs: the picture job, from the model files the render loads, and the video job, from the files the animation loads, using the same footprints as the RAM budget. A card SHALL be able to run a kind of job when the smaller of its total memory minus 400 MB and its free memory covers the job's need. The need SHALL be the video memory of the capability-table row of the project's engine, or the size of its model files when the row has no figure; the low-VRAM mode SHALL NOT make a card able. The planner SHALL be a pure function of those inputs, so it can be tested with fake cards and without any card.

#### Scenario: one card is too small for the video model
- **WHEN** the cards are 12 GB and 16 GB and the video model needs 14 GB
- **THEN** the 12 GB card is able to run picture jobs only and the 16 GB card to run both

#### Scenario: the cards cannot be read
- **WHEN** the cards cannot be listed
- **THEN** the plan is `single` with no card pinned, as before, and the reason says the cards could not be read

### Requirement: The plan has a mode and the choice is automatic

The plan SHALL be one of `single`, `scene`, `phase` or `none`. With one card it SHALL be `single`. With two or more cards able to run both kinds of job it SHALL be `scene`. With at least one card able to run videos and at least one able to run only pictures, and at least one scene to animate, it SHALL be `phase`. When no card can run the video job it SHALL be `none`, which keeps today's behaviour on the best card. A project without animated scenes SHALL be `scene` over every card able to draw. When the run names its GPUs the plan SHALL be `scene` over those, and a `gpu_plan` other than `auto` SHALL override the automatic choice.

#### Scenario: automatic phase split
- **WHEN** a run names no GPU, the machine has a 12 GB and a 16 GB card and the video model fits only in the 16 GB one
- **THEN** the plan is `phase` with the 12 GB card for pictures and the 16 GB card for videos

#### Scenario: both cards can animate
- **WHEN** both cards can run both jobs
- **THEN** the plan is `scene` and each scene runs whole on one card, as `--gpu 0,1` does

#### Scenario: a named GPU list wins
- **WHEN** the run names `gpu: "1"`
- **THEN** the plan is `single` on card 1 whatever the other card could do

### Requirement: The RAM limits how many cards animate at once

The plan SHALL count how many videos the RAM budget lets run at once (the available memory minus the margin over the estimate of one video, at least one). When more cards can animate than that, the cards that animate SHALL be the fastest ones at making videos (the median of their own measured `animate` times, else their general speed) as many as the budget allows, and the rest SHALL draw pictures; when the RAM is not known no limit SHALL be applied.

#### Scenario: one video fits the RAM at a time
- **WHEN** both cards can animate and the budget lets one video run
- **THEN** the plan is `phase`, the card measured faster at videos animates and the other draws the pictures

### Requirement: A phase says which card ran it

The `phase_start` and `phase_end` events of `render` and `animate` SHALL carry `gpu`, the index of the card, when the run pinned the process to one, and the calibration of a run SHALL attribute each phase to the card it names.

#### Scenario: a run on two cards feeds both
- **WHEN** a run uses cards 0 and 1 and its animate phases name each
- **THEN** each card gets its own timing samples

### Requirement: Jobs are pulled by the cards that can run them

In `phase` mode each scene SHALL give a picture job and, when it is animated, a video job. A card SHALL take the next job its kind allows, in project order, as soon as it is free: cards that can only draw take picture jobs; cards that can animate take the next video job whose picture is ready and, when none is, take a picture job. A card SHALL run one job at a time with that card as the only visible device. A video job SHALL NOT start before the picture it needs exists, including the first and last frames named by `depends_on` and `end_from`.

#### Scenario: the small card runs ahead
- **WHEN** scene 1's video runs on the large card and scenes 2 and 3 have no picture yet
- **THEN** the small card draws the pictures of scenes 2 and 3 meanwhile

#### Scenario: the large card does not wait for pictures
- **WHEN** no video job is ready because its picture is not drawn
- **THEN** the large card draws a picture instead of staying idle

#### Scenario: a scene that continues another
- **WHEN** a scene has `end_from` naming a later scene
- **THEN** that later scene's picture is drawn first, once, and the video starts after it

### Requirement: No card that can work stays idle

When a run names no GPU and the machine has two or more cards, the plan SHALL be made over the cards that no other run holds or waits for, and SHALL give work to every one of them able to run at least one kind of job the project needs, instead of pinning the whole run to the card with the most free memory. A card is left without work only when it cannot hold any job of the project or when there are fewer jobs than cards.

#### Scenario: the default no longer leaves the second card idle
- **WHEN** a video run names no GPU on a machine with a 12 GB and a 16 GB card, and the project's picture model fits in both
- **THEN** both cards receive work (pictures at least on the 12 GB one)
- **AND** the run is not pinned to the 16 GB card alone

#### Scenario: nothing fits the small card
- **WHEN** neither the picture model nor the video model fits the 12 GB card
- **THEN** the plan gives it no job and the reason says why

### Requirement: The output does not depend on the plan

The video produced, the cache keys and hashes, the manifest, the seeds and the export order SHALL be the same with every mode; only where and when the work runs changes. Cached pictures and clips SHALL be reused whatever card made them.

#### Scenario: same result with two plans
- **WHEN** the same project with fixed seeds runs in `scene` and in `phase` mode
- **THEN** both runs give the same picture and clip hashes for every scene

### Requirement: The plan is shown and can be asked for without running

The plan (mode, card for each kind of job, and the reason in one sentence) SHALL be written in a `warn` event at the start of the run (when the work is shared or the plan has warnings) and returned by `GET /api/projects/{id}/gpu-plan`, which only reads and starts nothing. When a plan falls back (a project with motion graphics, overlays or Blender scenes, or a card with too little free memory) a warning SHALL say why.

#### Scenario: asking before running
- **WHEN** a client calls `GET /api/projects/{id}/gpu-plan`
- **THEN** it receives the mode, the cards of each kind of job and the reason, and no process starts

#### Scenario: a card is busy with another program
- **WHEN** a card has too little free memory because another program holds it
- **THEN** the plan does not give it a job it cannot hold, and a warning names the card and the memory

#### Scenario: another run holds a card
- **WHEN** a run holds card 1 and a second run with no GPU named is launched
- **THEN** the plan of the second run is made over card 0 alone

### Requirement: A run that names its GPUs keeps them

A run that names its `gpu` SHALL get whole scenes on those cards (the scene mode), whatever the other card could do, unless it also asks for a `gpu_plan`, in which case the plan is made over the named cards.

#### Scenario: named cards
- **WHEN** a run asks for `gpu: "0,1"` and no `gpu_plan`
- **THEN** each of the two cards takes whole scenes
