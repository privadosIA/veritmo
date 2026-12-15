# Request for the dashboards: an optional, experimental lip sync for the singer's shots

> **For the dashboard side (change to open in `dashboards-lab`).** Server side: OpenSpec change `add-optional-lipsync`. The contract is in `internal/server/openapi.yaml` (`lipsync` on `POST .../chop/project`, `experimental` in `GET /api/music-motion/catalog`). **The server works without any of this**: nothing here is needed for a run, and a dashboard that ignores it simply never turns lip sync on.

The server can re-sync the mouth of the shots where the singer is on camera while a line is sung to the voice of the song. It is the only lip-sync model that fits the cards of this project, and **it is poor**. So it is a toggle that is **off by default**, and it must say what it is wherever it is shown.

## The words to show

Show the server's own sentence, never a rewritten one, next to the control that turns it on:

> Lip sync is experimental and the result is poor (the mouth is redrawn at low resolution and can look soft or pasted on). Leave it off unless you want to try it.

It comes in `GET /api/music-motion/catalog` as `experimental[].warning` (for the entry whose `feature` is `lipsync`).

## What the server does now

| Need | Where |
|---|---|
| Know that the server has it | `lipsync` in `features` of `GET /api/music-motion/catalog` |
| Show the warning, and whether it can be used now | `experimental: [{feature: "lipsync", warning, available, reason?}]` in the same answer. `reason` says why not (service not installed or stopped, a model file missing with the command that makes it, no card with the memory) |
| Turn it on for a video | `"lipsync": true` in the body of `POST /api/projects/{id}/songs/{track}/{variant}/chop/project`. Default `false`. Only the shots with the singer on camera in a `close` or `medium` size are marked (`wide` and `detail` are not; a piece with no size is marked and a warning says so) |
| What it did | `lipsync_scenes` (how many scenes were marked) and the same sentence once in `warnings`; with the service unavailable, a second warning says why and that a run keeps the plain clips |
| In a scene | `lipsync: true` in the scene of `scenes.yaml` (the editor of a scene may show a checkbox under the same warning, only for scenes that are a picture, an animation or an own clip) |
| In a run | each lip-synced scene emits a `warn` with the sentence; the phases `lipsync` (per scene) and `vocals` (once) appear in the run's events; any reason it could not be done is a `warn` and the scene keeps its clip, so a lip sync never fails a run; the service also leaves a clip as it is, scenes marked by hand included, when the face is under about 100 px tall in most frames or goes away for longer than its hold, and the `warn` says which |
| The service | `musetalk` in `GET /api/music/engines` and `POST /api/music/engines/musetalk/start|stop`, like `videovision`: the Environment card must say «experimental» (the engine's name already does) and show `missing` files with the command that makes them (`bash scripts/export-lipsync-models.sh`; they are not downloaded, so the model screen has nothing to download) |

## How the dashboard would use it

1. **The dialog that makes the video of a song** gets one checkbox, unchecked, *Lip sync (experimental)*, with the warning text under it. Disabled (with `reason`) while `available` is false; it still may be sent, the server makes the project and says why it will not run yet.
2. **After the video is made**, if `lipsync_scenes` is above 0, say so (*3 shots will be lip-synced*), and if it is 0, say that no shot has the singer on camera.
3. **While it runs**, show the `lipsync` phase of those scenes like any other, and the `warn` events as they come.
4. **Not to do**: no default on, no "recommended", no hiding the sentence behind a tooltip.

## What to know

- The first lip-synced scene of a run makes the vocal stem of the song with demucs (a few minutes the first time, kept afterwards).
- The service needs about 11 GB of free memory on one card and does one clip at a time: a 5 s shot takes about 12 s on an RTX 4070.
- Turning the flag off gives back the plain clip without drawing anything again.
