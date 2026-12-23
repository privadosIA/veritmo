# Request for the dashboards: a video that does not go backwards

> **For the dashboard side (change to open in `dashboards-lab`).** Server side: OpenSpec change `play-clips-forward`. The contract is in `internal/server/openapi.yaml`.

A generated clip used to be shown forward and then in reverse to fill the duration. With a person walking, half of the video went backwards. The server now makes the whole duration in one pass when it fits, and says what it did.

## What the server does now

| Need | Where |
|---|---|
| How long an option can make in one go | `max_pass_seconds` of each video option in `GET /api/generation/options` (not sent by `blender` nor by an option that cannot run) |
| What was done | `playback` of a generation: `once` (all of it, forward), `loop` (forward and back) or `hold` (forward once, last frame held); absent in generations from before |
| What to tell the person | `warnings` of a generation (in English) |
| Ask not to go back | `playback: "forward"` in `POST /api/generations`, for durations over one pass (`loop` is the default) |
| In a project | `playback: forward` in `defaults.animate` or in a scene (`loop` overrides the project's) |

## How the dashboard would use it

1. **Next to the duration**, say when it goes over `max_pass_seconds`: the video will repeat the same motion, and let the person choose between going back and forth and holding the last frame (`playback`).
2. **In the result**, show `warnings` when there are any.
3. **In the scene editor**, a choice for `playback` beside the frames of the animation.

## What to know

- `estimate` of an option is now that of the default duration, which for LTX 2.3 is made whole: it is higher than before. It scales with the frames and tends to overestimate the long ones.
- `clip_seconds` of a generation is the length of the stored clip; `clip_seconds` of an option is still the engine's own clip.
