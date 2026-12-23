# Proposal

## Why

A generated clip is stored forward and then in reverse, so that it can be repeated without a jump until it fills the duration. With water or a candle nobody notices; **with a person walking, half of the video goes backwards**. It happened in the film of the public
page (2026-12-22): a street asked for 4 s came out as 2 s forward and 2 s in reverse, and it was only seen by comparing frames. LTX 2.3 makes up to 121 frames (5.04 s) on the owner's 12 GB card: the whole 4 s fitted in one pass.

## What Changes

- A generation asks the model for **the whole duration in one pass when it fits**, and then plays it once, forward.
- When it does not fit, the request can say what to do: `playback: "loop"` (forward and back, as today) or `"forward"` (played once and its last frame held). The answer always says which one was used.
- The same choice in a scene of a project, off by default: what exists does not change.

## Capabilities

### Modified Capabilities
- `video-generation-api`: how the duration is filled.
- `animate`: a clip can be stored forward only.

## Impact

`internal/server/generation`, `internal/video/animate`, `internal/project/config`, the cache key, the contract and docs. The dashboards have their own change afterwards.
