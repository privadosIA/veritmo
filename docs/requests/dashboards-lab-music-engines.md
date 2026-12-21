# Request for the dashboards: three new song generators (ACE Music, YuE2, Stable Audio 3)

> **For the dashboard side (change to open in `dashboards-lab`).** Server side: OpenSpec change `add-cpp-music-engines`. The contract is in `internal/server/openapi.yaml`; the fuller text is in `docs/MUSIC_MODE.md` (section "audio.cpp generators") and `docs/MODEL_LICENCES.md`. Nothing here is tried with a dashboard; the songs were made for real with the CLI and the pipeline on 2026-12-17.

The music page offers three generators besides ACE-Step, HeartMuLa and DiffRhythm2: **`ace-music`** (ACE Music V1 Flash), **`yue2`** (YuE2-3B) and **`stable-audio`** (Stable Audio 3). They run as one program per song (no service to start), so there is no start/stop button for them.

## What the server does now

| Need | Where |
|---|---|
| Which generators this machine has | `GET /api/environment`: the binary `audiocpp_cli` in `binaries`, and `music_engines: {ace-music: [...], yue2: [...], stable-audio: [...]}` with the installed files of each (empty list: none). A generator is usable when the program is present and its folder has a model |
| Whether a generator fits the card | `GET /api/machine`: the rows `music.ace-music` (about 8.3 GB of video memory), `music.yue2` (5 GB) and `music.stable-audio` (1.7 GB), each with its fit. Offer a generator only where its row fits |
| Install a model | the catalog entries `music-ace-music-flash-q8`, `-q4`, `music-yue2-3b-q8`, `music-stable-audio-3-small-music`, `-small-sfx`, `-medium` (`GET /api/assets/catalog`); each carries `licence` and needs `accept_licence` in `POST /api/downloads` |
| Choose one | `defaults.music.generator`: `ace-music`, `yue2` or `stable-audio`; `defaults.music.cot` (`full`, `melody`, `off`; yue2) and `defaults.music.kind` (`music`, `sfx`; stable-audio) |
| The score of yue2 | the manifest entry has `score` (a project-relative path of an `.abc` text file, beside the song in `out/<project>/`); it is also in the project's files |
| Filter the library | `GET /api/library?generator=ace-music\|yue2\|stable-audio` |

## How the dashboard would use it

1. **The generator selector** of the music page lists the three when the machine has them, each with its fields:
   - `ace-music`: description, lyrics (empty = instrumental), language, length up to 600 s (a ceiling), seed.
   - `yue2`: style tags, lyrics in sections (required, no instrumental), `cot` (a plan with a score, melody only, or none), seed. The length is not chosen.
   - `stable-audio`: description, length (up to 120 s; up to 380 s when the medium model is installed), `kind` music or sound effects, seed; with a source and a range, a repaint (`task: repaint`, `repaint_start`, `repaint_end`).
   None of the three offers covers, continuation or a reference (a track that asks is refused `422` naming the field), nor bpm, key or time signature.
2. **Licences in the model list**, accepted as the others are: each model's `licence` has `name`, `url`, `summary`, `commercial`, `version` and, for ACE Music, `policy`. Show them above the install button and send `accept_licence` with the licence `id` only after the person agrees. Never preselect.
3. **The "non-commercial" mark of YuE2.** Its entry has `commercial: "no"` and a `commercial_note`: show it next to the generator and on every song it makes (the manifest `synth_model` starts with `yue2/`).
4. **ACE Music notice.** When the server answers to other hosts and ACE Music is installed, `GET /api/environment` carries a line in `notices` saying that offering it as a music service needs its own licence. Show it where the other notices are shown. A product that uses ACE Music shows "ACE Music" linked to https://acemusic.ai on the screen where the music is made: the licence asks for it.
5. **The score as text under the song**, with a download button: read it from the file named by `score` (a project file) and show it in a monospaced block.

## What to know

- `duration_seconds` of ACE Music is a ceiling: a track asked for 40 s came out at 35 s. YuE2 writes what it decides (27 to 90 s in the tests).
- The first song of a generator loads its model (a few seconds); later songs of the same run load it again (one process per song).
- Samples: `deploy/music-cpp-engines/pipeline/` (the four generators, their `scenes.yaml` and manifests; `real-yue2/cancion.abc` is a score).
