# Design

## D1. The whole duration, when it fits

`planVideo` works out the frames for the duration asked for at the engine's rate, rounded to what the engine accepts, and compares them with **the maximum measured for that option on this card** (resolution and tier included), not with a figure of the engine alone. If they fit, those are
the frames, and the clip is stored forward (`BuildForwardArgs`). `estimate` counts them: a longer clip costs more, and the option already scales the time by frames.

The levels of quality keep their meaning. If the frames fit only at a lower resolution, the resolution is not lowered without asking: it is the case of D2.

## D2. When it does not fit

- `playback` in the request: `loop` or `forward`. Without it, `loop`, as today, and the answer carries it with a line in `warnings`: "The model makes 2.0 s: the video goes forward and then backwards. A movement with a direction (walking, falling, pouring) will be seen in reverse."
- `forward` plays it once and holds the last frame, as a clip with an end image already does.
- `GET /api/generation/options` says for each option the longest pass on this machine (`max_pass_seconds`), so a client can say it **before** asking.
- The fields of the answer: `playback` (`once`, `loop`, `hold`) and `clip_seconds`, which stays the length of the stored clip.

## D3. In a project

`playback: forward` in `defaults.animate` or in a scene. Without it nothing changes, neither the file nor its hash; with it, the hash of the animation includes it. A scene with an end image or with the model's own voice is already forward.

## D4. What it does not do

It does not look at the prompt to guess whether the movement has a direction, and it does not chain clips. Extending a video is another tool (`video-edit-extend`).
