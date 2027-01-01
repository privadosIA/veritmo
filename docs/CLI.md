# Command line (`veritmo`)

[← Back to the README](../README.md)


Build the CLI once from the project root:

```bash
go build -o bin/veritmo ./cmd/veritmo
```

Then run it:

```bash
bin/veritmo [flags] [scenes.yaml]                 # run the pipeline
bin/veritmo import <dataset> -o scenes.yaml       # convert a scene dataset (see IMPORT.md)
bin/veritmo import --mode motion <dataset> -o scenes.yaml   # animated graphics; --mode music for songs
bin/veritmo import <picture.png|clip.mp4> [-o again.yaml]   # opens the recipe a file carries (see RECIPES.md)
bin/veritmo strip <file.png|file.mp4>...                      # takes the recipe out of the files to share them
bin/veritmo export scenes.yaml -o dataset.json    # write a project as a dataset (or --format zip for a package; see IMPORT.md)
bin/veritmo serve --no-web                         # start the server without the dashboard that travels with the release (what a server-only install uses; --web-dir still serves the folder it names)
bin/veritmo serve --strict                          # start the server hiding every project not marked adult: false (by default only adult: true ones are hidden)
bin/veritmo --version                               # the version of this build
bin/veritmo describe photo.png                       # read a picture or a clip with a local vision model and print its prompt; --split gives one per shot (see ASSISTANT.md)
bin/veritmo check scenes.yaml                     # look at the animated clips of a project that was run: deformed people, colour drift, blur
bin/veritmo --project <id>                        # run a project of the database by its id (also with check and export); see below
bin/veritmo project pull <id> [file]              # write the saved definition of a project to a file; push <id> [file] saves a file as the definition
```

The `scenes.yaml` path may be given positionally or via `--config`; if neither is given, it defaults to `./scenes.yaml`. **Flags must come before the positional path**, not after: Go's standard `flag` package stops parsing flags at the first non-flag argument, so `veritmo scenes.yaml --json` silently treats `--json` as a second positional argument rather than a flag. Use `veritmo --json scenes.yaml`, or pass the path via `--config` if you want flags in any order.

## Projects of the database

The server keeps each project's definition in its database (see [DATA_STORE.md](DATA_STORE.md#the-projects-in-the-database)). The command line runs one of them with `--project <id>` (flags `--projects-dir`, default `projects`, and `--db`, default `.orchestrator/orchestrator.db`, or the database saved in Settings): it writes the saved definition and pages to the project's folder, runs there (the command moves into that folder, so the relative paths of the definition, such as `models/…`, resolve through the links it has) and takes back what the run changed as a new version. `check --project <id>` and `export --project <id>` do the same; a fix applied by `check --fix` becomes a version and no `scenes.yaml.bak` is left. An unknown project exits non-zero naming it before any program runs. `bin/veritmo [scenes.yaml]` and `--config` still run a loose file and open no database.

```bash
bin/veritmo --project demo --keep-tmp
bin/veritmo project pull demo my.yaml     # edit my.yaml with an editor ...
bin/veritmo project push demo my.yaml     # ... and save it (validated like PUT /api/projects/{id}/config; the replaced definition is a version)
```

**Editing `projects/<id>/scenes.yaml` by hand has no effect:** the next run overwrites it with the saved definition. Use `project pull` and `project push`, the editor, or `PUT /api/projects/{id}/config`. `push` exits non-zero with the validation error, and changes nothing, for a file that is not valid.

## The settings of a command

A command reads and writes the same settings as the server, which are in the database (see [DATA_STORE.md](DATA_STORE.md#the-settings-the-prompts-the-blocks-and-the-motions-in-the-database)): `veritmo cors add` is seen by a running server within 5 seconds, and a model routing saved in Settings is the one `check`, `describe` and `assist` use. The database is opened the first time a command needs a setting (the SQLite file `.orchestrator/orchestrator.db` of the folder it runs in, or the MySQL or Postgres saved in Settings); a command that never reads one opens nothing. Before the first start of the server there is no database file and the settings are still `settings.json`. A database that exists and is not migrated is not used: readers are told once (`run veritmo data migrate`) and get no settings, and a command that saves one fails instead of saving over what it could not read.

## Flags

| Flag | Default | Meaning |
|---|---|---|
| `--config <path>` | (positional arg, or `scenes.yaml`) | Path to `scenes.yaml`. |
| `--keep-tmp` | `false` | Preserve `tmp/` after the run instead of deleting it: the intermediates of the run (the join list, the video before the lyrics), for debugging. The cache (its manifest and every scene's `.wav`/`.png`/`.mp4`, in `cache/`) is **always** kept between runs, with or without this flag. |
| `--low-vram` | `false` | Runs `sd` in the low-VRAM mode whatever the card is: the weights offloaded to the RAM, the text encoder on the CPU and the VAE in tiles, for the pictures and the clips. (Wan 5B: 5.5 GB instead of 7.1, 11 % slower; it does nothing for H3, which `--max-vram` does.) A card of 8 GB runs the pictures that way by itself. |
| `--max-vram` | `0` | Caps the video memory `sd` may use on each card, in GiB (`--max-vram 7` is what a card of 8 GB leaves for the work). `sd` then runs by segments and streams the weights from the RAM, prefetching the next segment, so a model bigger than the cap still runs: measured with MiniMax H3 (11.4 GB of weights) it peaks at 7.5 GB in the same time. It is what `scripts/benchmark.py --low` uses to measure a small card on a big one; without it `sd` uses what the card has. |
| `--gpu <index[,index…]>` | (unset) | GPU index to export as `CUDA_VISIBLE_DEVICES` for the `sd` phases only. A comma-separated list (`--gpu 0,1`) runs one scene at a time on each listed GPU (see *Using both GPUs*). |
| (environment) `VERITMO_STORE_MB` | `2048` | The narration and the picture of a video scene are also kept by the hash of their inputs in `cache/store/`, and a scene whose narration (text, voice, speed) or picture (prompt, seed, model, size, steps...) matches one already made, by any scene, takes the file instead of running `piper` or `sd`: the second of two scenes with the same sentence, a renamed or moved scene, a project made again. The phase is reported as `skipped`. `--force` does not read the store (but what it makes goes in). It lives in `cache/store/`, so it lasts across runs like the rest of the cache; the number is the most megabytes it may hold, removing the oldest files when it goes over, and `0` turns it off. Only the narration and the drawn pictures: animation, clips, a given picture and music are not kept this way. |
| `--gpu-plan <mode>` | _(none)_ | How the cards share the work of a video run: `auto` decides from the cards and the models (whole scenes on every card when each can animate; or the pictures on the cards that cannot animate and the videos on the ones that can, a card that animates also drawing when no video is ready), `scene` gives whole scenes to each card, `phase` splits pictures and videos, `single` uses the fastest card. It plans over the cards of `--gpu`, or over every card the machine has when none is given. Without it the listed cards take whole scenes, as always. A card that cannot take any job of the project is left out with a warning; a project with motion graphics, overlays, Blender scenes or lip sync is not split (whole scenes). The plan and its reason are written in a `warn` event (`gpu plan (...)`). Capacity comes from the capability table, or from the size of the model files, with 400 MB for the desktop, and it counts as able when its memory covers the need (the 12 GB card runs LTX 2.3). When the RAM lets fewer videos run at once than there are cards able to animate (LTX 2.3 needs about 27 GiB of RAM per video), the fastest cards at videos animate and the others draw. |
| `--overlap <n>` | `0` | With one GPU or none, narrate and probe up to `n` scenes ahead and encode the clip of a drawn scene while the card renders another one (a video project; 0 is one phase after another, the default; 2 is a good value). The video, the manifest and the seeds are the same; the events of different scenes interleave (correlate them by `scene_id`). It is ignored, with a warning, when several GPUs are listed (each already works on its own scene) and in a project with motion graphics or overlays (they draw with a browser that must not run next to a render). A failure in any phase stops the whole run. |
| `--vram-warn-mb <n>` | `2048` | With `--gpu` set, warn (but don't abort) if a listed GPU's free VRAM is below this many MB (the warning names the GPU). |
| `--json` | `false` | Emit progress as JSON-lines on stdout instead of human-readable text. See `docs/events.md` for the full contract. |
| `--force` | `false` | Bypass the cache and re-run every phase for every scene, even if nothing changed. In images mode this re-renders every variant of the targeted scene(s). |
| `--only <scene-id>` | (unset) | Re-process only the named scene (a track ID in music mode); every other scene reuses its existing cached clip for the final video (they are **not** dropped from the output). In images mode, other scenes' exported PNGs are left untouched and `manifest.json` lists only the processed scene. |
| `--check` | `false` | When the run ends, check the animated clips (see *Checking the animated clips* below). Keeps `tmp/`, which the check reads. |
| `--fix` | `false` | With `--check`: edit `scenes.yaml` to cut or remake the bad scenes and run the project again, up to `--check-attempts` rounds. |
| `--check-attempts <n>` | `2` | With `--check --fix`: how many rounds of fixing and making again. |
| `--check-model <name>` | (unset) | With `--check`: the Ollama vision model that judges the frames (or `$VERITMO_VISION_MODEL`). Without one only colour and sharpness are checked. |
| `--check-provider <id>` | (routing) | With `--check`: the provider that judges the frames, instead of the one routed to the quality check in Settings. A remote one must have been accepted in Settings; the check stops and says so otherwise. `assist`, `describe` and `check` also take `--provider <id>`. |
| `--no-vision` | `false` | With `--check`: colour and sharpness only, even if a model is named. |
| `--mode <video\|images>` | (unset) | Override `output.mode` from `scenes.yaml` (flag takes precedence over YAML). `--mode images` runs the images pipeline even on a video project, without requiring `output.file`. |

## Where the models and what you make are kept

`veritmo folders` shows and changes the folder of the models (`models`) and the one of what Veritmo makes (`media`, the projects). It talks to the server if it answers, and does the same work by itself if it does not.

```bash
veritmo folders show                                  # what is in use, where it comes from, free space, the old folder of the last change
veritmo folders check models /mnt/nas/models --copy   # looks at it and changes nothing: room (what is left to copy), mount, foreign files…
veritmo folders set models /mnt/nas/models --copy     # copies what is in use first (--use takes the folder as it is)
veritmo folders job                                   # progress; resume | cancel | revert go on, cut or undo it
veritmo folders restart                               # applies it (the service restarts itself)
veritmo folders delete-old models --confirm /old/path # a separate act, a job in the background that the console follows (Ctrl-C cuts it; run it again to go on)
```

The subcommand goes before the flags. Exit status: `0` done (or waiting for the restart), `1` stopped or failed, `2` refused. The change never deletes the old folder, nothing is written while it runs and until the restart, and a copy that was cut goes on where it was. `VERITMO_FOLDERS_LOCK=1` (or `--lock-folders` on `serve`) fixes the folders from outside. The HTTP side is in [http-api.md](http-api.md).

## Giving back the space of the cache

The cache of a project (`cache/`, and the intermediates of `tmp/`) lives between runs and **no run ever deletes it**: it is what lets a render that changes one scene find the others made. `veritmo cache clean` is how its space is given back:

```bash
bin/veritmo cache clean --project demo            # all of the cache of one project
bin/veritmo cache clean --project demo --unused   # only what the current scenes.yaml no longer uses
bin/veritmo cache clean --all --unused --dry-run  # say what it would remove from every project
```

`--unused` removes the artifacts of scenes the project's current definition no longer has and keeps everything it still uses (the manifest, the store by hash, the soundtracks). Without `--project` or `--all` nothing is done, and `--all` and `--project` cannot be given together. It never touches `out/`, `sources/` or the definition. `--dry-run` only says what would go. Because a run in progress would lose its files, the command refuses while a server of this machine is running unless `--force` is given: the server answers the same with `POST /api/projects/{id}/cache/clean` and `POST /api/cache/clean` (see [http-api.md](http-api.md)), which leave alone any project with a run. The size of each project's cache is `cache_bytes` in `GET /api/projects`. Flags: `--projects-dir`, `--db`.

## Filling the prompt presets

`veritmo prompts fetch [--source id] [--max n] [--seed n] [--media-dir DIR] [--db file] [--sources file] [--out file] [--dry-run]` downloads public prompt datasets whose licence it reads from their cards and writes them into the database of the server (`--db` is the SQLite file when no other database is saved in Settings; it must be migrated), so a running server lists them at once; the downloads and the report stay in `<prompts>/.cache` (or a bundle with `--out`). It is described in [PROMPT_PRESETS.md](PROMPT_PRESETS.md).

## Checking the animated clips

Wan sometimes deforms faces and bodies, or drifts in colour, from some second of a clip on. `veritmo check scenes.yaml` looks at the animated clips of a project that has been run (it reads `cache/scene_<id>.anim.avi`; the cache folder is kept between runs) and says, for each animated scene, whether it is fine, can be **cut** at some second, or should be **made again**:

```text
$ veritmo check --model qwen3.8:27b scenes.yaml
[check] s01_bench_wide: ok (2.0s clean)
[check] s04c_two_smile: trim to 1.0s of 2.0s — from 1.25s (vision: Extra arm on left person, fused anatomy)
[check] s13_curve_path: retry (bad from the start) — from 1.00s (color)
checked 15 animated scenes: 10 ok, 5 with problems
```

- **What it looks at**: 4 frames per clip second (`--fps`), only the part the scene uses (a silent scene's `silence_seconds`). Per frame it measures the shift of the mean colour and the loss of sharpness against the first frame (a colour cast above 20, or 30 % less sharpness, flags the frame) and, **if you name a vision model** (`--model` or `$VERITMO_VISION_MODEL`), asks it through Ollama whether the people are deformed (it also asks it to locate the faces, enlarges each one and judges it on its own, so a small deformed face in a wide shot is caught; frames are then read at 1280 px) (a defect of severity 7 or more, `--min-severity`, flags it). A model is never chosen for you: without one the check measures only, and lists the vision models Ollama has. Of the three installed ones we tried (`qwen3.8:27b`, `gemma4:26b`, `gemma4:31b`), only the first found most bad frames without flagging the good ones; the last flagged every frame. The model is unloaded from Ollama when the check ends, so the next run has the memory.
- **The verdict**: from the first counted bad frame the clean part is the time before it (minus one sampling step). With at least 0.8 s clean (`--min-keep`) the scene is **trim**; with less it is **retry**. One doubtful frame from the vision model alone is ignored unless it is severe (9 or more). The report goes to `out/<project>/quality.json`.
- **`--fix`** edits `scenes.yaml` (comments kept, the original saved once as `scenes.yaml.bak`): a silent scene with a trim gets that `silence_seconds`, any other bad scene gets its `seed` + 1000 (a narrated scene cannot be cut: its clip is fitted to the narration). Then run the project: only the changed scenes are made again.
- **Exit codes**: 0 when nothing is wrong (or `--fix` edited the file), 3 when there are problems and no `--fix`, 1 on an error.
- **All in one**: `veritmo --check --fix --check-model qwen3.8:27b --gpu 1 scenes.yaml` runs the project, checks it, fixes, runs the changed scenes again and checks again, up to `--check-attempts` rounds. The model needs the memory of its own (17 GB for the ones above), which is why the check runs when the run is over and unloads it.

## HyperFrames blocks

`veritmo blocks import-hyperframes <registry/blocks dir>` copies the blocks of a HyperFrames clone whole into the catalog (the files in `hyperframes/`, or `$HYPERFRAMES_DIR`; the record of each block in the database, `--db` like the other commands) and checks them; `blocks check [name ...]` checks them again, `blocks list [--json]` lists them and `blocks frame <name> <seconds> <out.png>` draws one frame. The installer's optional component `hfblocks` does the whole thing (`bash scripts/get-hyperframes-blocks.sh`). See [HYPERFRAMES.md](HYPERFRAMES.md).

## Music generators in Docker

`bash scripts/music-containers.sh build|weights|up|down|status` runs HeartMuLa and DiffRhythm2 as the Python containers of `docker/`, an alternative to the .NET services; see [INSTALL.md](INSTALL.md#music-generators-in-docker-python-optional).

## Using both GPUs

`--gpu 0,1` processes two scenes at the same time, one per GPU: the next scene in project order goes to whichever GPU frees up first, and every `sd` run of a scene sees only its GPU. The final video, the export manifest and the cache keep project order whatever finishes first, and random seeds are drawn in project order up front. Events of different scenes interleave in the stream (within a scene they stay in order). If a scene fails the others are stopped and the run ends with that failure. With one GPU or none nothing changes.

Memory, not VRAM, is the limit: `sd` copies the whole model into RAM too. Before launching `sd` a scene reserves (size of its model files × 1.15) from a budget of the memory available at start minus 4 GiB, and waits if it does not fit; a single run bigger than the budget runs alone, and if the memory cannot be read every `sd` run is serialized. On this 30 GB machine that means:

- **Wan animation** (≈9 GiB), SDXL and SD1.5 overlap two at a time. Measured with 4 animated scenes (SDXL render + Wan): 374 s on one GPU, 188 s on `--gpu 0,1`, with the final video in the same order.
- **Krea 2 / IntoRealism renders** (≈18 GiB) do not fit beside any other `sd` and take turns (a render also waits for a running animation), but the two animations still overlap. Measured with 4 animated scenes: 252 s on `--gpu 0,1` against about 410 s sequentially, with the lowest available RAM staying at 11 GB. The 12 GB RTX 4070 renders the Krea 2 set too (21 s instead of 16 s on the 5060 Ti).

Splitting one clip across both GPUs does not speed it up; the gain comes from running different scenes.

## What can my machine do

```bash
veritmo machine                      # the machine and a verdict for every feature
veritmo setup                        # the page that tells your tier and installs what you choose (--no-browser, --dir, --lang es|en, --manifest)
veritmo setup --status|--cancel      # the installs that run now (--dir for one folder), and stop them from the terminal (the page stays open; its own Cancel dialog ends the setup)
veritmo setup --unattended --server-only   # install the server and its engines without the dashboard (needs --unattended)
veritmo setup --unattended          # installs without the page (over SSH, in a container): the essential package, or --features essential|all|<ids>, --backend auto|cuda|vulkan|metal|cpu, --build, --accept-licence <id>, --share-models <folder> (the models live in a folder outside the install, shared with other installs); exit 0 done, 1 stopped (run it again to resume), 2 cannot be done as asked
veritmo service install|remove|status|token  # Linux, systemd: runs the server of an install at boot (--dir, --addr, --token or --generate-token, --media-dir, --user, --no-start, --no-linger); as root a unit of the machine, otherwise one of your user. Off loopback it needs a token `service token` says where the access key is and shows it in a terminal only; `service token --new` makes a new one, restarts the service and shows it once. `veritmo serve`, `veritmo setup` and the others write the key in an address only on a terminal (never to a service log or a file); `veritmo setup --show-key` forces it.
veritmo setup --dir <folder>          # on a folder that already holds an install it opens the management screen: open Veritmo, add features, remove one item, uninstall
veritmo setup --uninstall --dir <folder>  # opens the page on the removal of that install; nothing is removed until you confirm (what Windows' Uninstall button runs)
veritmo setup|serve --print-address-json --parent-pid <pid>  # for the desktop app that starts them as a child process: one line of JSON with the address once listening ({"url": "http://127.0.0.1:<port>/?t=<token>"}, the rest goes to stderr; with `serve --addr 127.0.0.1:0` the system picks the port), and end when the process <pid> disappears; `veritmo setup --for-app` (inside the desktop app) never starts a server of its own and makes no icons, and says how it ended with one more JSON line: `{"event":"installed","dir":...}` when Veritmo is to be opened, `{"event":"exit"}` when the person leaves
veritmo open --dir <folder>           # starts the server of that install if it is not running and opens it in the browser (what the icon runs; --no-browser prints the address)
veritmo machine --device cpu         # the same, as on a machine without a graphic card (without --device: the device the install in this folder was made for, or auto)
veritmo machine --device gpu:1 --lang es --json
```

It opens with the **tier** of the machine: Mierder 🥔 / Potato, Apañao / Decent, Majo / Solid or Bestia / Beast, with one sentence on what works and one on what does not (the joke is in the name and about the machine; the sentences are plain). The tier is the highest whose anchor rows of the capability table fit (`yes`, `tight` or `experimental`), so it follows the table. `experimental` rows count as fitting, but when the tier rests on one (the Vulkan builds, which no card has run yet) the headline says so on the same line, "(experimental: Vulkan untested on your card)", and a line under it asks you to send a machine report if you try it; `--json` has `tier.experimental` and `tier.invite` for that. A feature that does not fit a small card as it is but does with part of the model in RAM (the low-VRAM mode) gets `yes-slow` or `tight-slow`: it counts as fitting, and `tier.slow` lists those apart, because they run slower (only once their figures for the mode have been measured; `ram_mb_low` of the row must also fit in the machine's RAM with 4 GB to spare). Then it reads the system (RAM, CPU, graphic cards with their memory) on Linux, Windows and macOS, using only what the system and the card's driver already provide, and says for each feature whether it fits: `yes`, `tight`, `no`, `experimental` (Vulkan, until a card has run it), `cpu-slow`, `cpu-impractical` or `not-measured`, each with its reason. It installs and changes nothing. `--device` is `auto` (the first card, or the CPU when there is none), `cpu` or `gpu:<n>`, and by default the device the install in the current folder was made for (the `device` of its `install-record.json`), or `auto` when there is none; `--lang` is `es` or `en` (the environment's by default); `--json` prints the same answer as `GET /api/machine`. `--table-markdown` prints the table of [INSTALL.md](INSTALL.md#what-runs-with-how-much-video-memory), which is generated from `internal/capability/table.json`.

## Chop a song into pieces

```bash
veritmo song chop song.mp3 --map song_map.json --out pieces   # 001.mp4, 001.wav, 002.mp4... and pieces.json
veritmo song chop song.mp3 --map song_map.json --vocals vocals-16k.wav   # cut where the voice starts when lines were not sung as written
veritmo song chop song.mp3 --by line                                      # one piece per sung line (or --by section, or --by fixed --every 6)
veritmo song edit pieces --song song.mp3 --split 5:41.3             # change the cuts by hand: --move 5:41.3, --join 5, --delete-cut 6
veritmo song chop song.mp3 --audio pcm                       # NNN.mov with uncompressed audio, to edit the pieces without clicks
veritmo song chop song.mp3 --min 3 --max 5                     # shorter pieces; without --map it cuts on the beats and the loudness
```

Cuts the song into logical pieces and writes, for each, an **MP4 with a black picture and the piece's audio**, a **lossless WAV** of the same audio and a `pieces.json` with their times, sections, lines sung and words. Played one after another they are the whole song: the pieces share their boundary sample (the cuts are sample indices of the decoded audio, not seconds in a container), and the command checks that the WAVs put one after another are the song's audio byte for byte and that each MP4 has exactly the `frames` its piece says. Every cut is on a frame boundary of `--fps` (half a frame from where the cutting put it at most, and never after the start of the word it precedes), so a piece is a whole number of frames and `pieces.json` gives them; the last piece ends where the song does, so its video has the frames that cover its audio and its MP4's audio is padded with silence to them. The pieces last between `--min` and `--max` seconds (4 and 8 by default) and start where a line is sung, at a pause inside a line longer than a piece, on a bar where nothing is sung or at a clear change of loudness, on the nearest beat when that moves no word. `--map` is the `song_map` of a music-motion piece of the song whose words were heard; without it the report says the words were not heard and offers the route that hears them (`POST /api/music-motion/pieces/{id}/transcribe`). AAC adds a few milliseconds of encoder delay at the start of each MP4, so pasting the MP4s one after another in a player or an editor may click at the joins; the WAVs are exact. Veritmo's own joins do not click: `preview.mov` is all the pieces joined with the song's own audio under the pictures, never the pieces' AAC pasted together. To edit the pieces in DaVinci Resolve, Premiere or Kdenlive, chop with `--audio pcm` (`audio: pcm` in the API): the pieces are then `NNN.mov` with uncompressed 16-bit audio, bigger files that pasted one after another play the song to the sample with no click; with the AAC MP4s, put the WAVs (or the song) on the audio track instead. `pieces.json` says the `container` and the `audio_codec`.

The music model does not always sing the lyrics as written: it may skip a line or squeeze several into a breath, and the song map would still place every written word. The chop compares each line with what was heard (a line is `yes` when most of its words were found, `doubtful` when a few were, `missing` when none was, and `squeezed` when it is placed in less time than it can be sung in) and says so: `lines[].heard` in every piece, `cut.not_heard` with the lines and `cut.notes` with the two ways to fix it (edit the lyrics to what is really sung and hear the words again, or move the cuts by hand). The words of those lines are guesses, so no cut follows them: inside that stretch the cuts follow where the voice starts (with the separated voice: the server has it; in the CLI give it with `--vocals`), then the bars and the beats, and the pieces that touch the stretch are marked `doubtful`, with their karaoke off by default. `cut.voice_onsets` counts how many cuts fall within half a second of a start of the voice after a silence, to compare one way of cutting with another; `chance` is the share of cuts that would be that near by luck (a sung song has only a dozen such starts a minute, so it is 15 to 20 %), and `near / cuts` means something only against it.

**The silent end of a song.** The chop measures the silence at both ends (windows of 50 ms under −50 dBFS, for more than 1 s). By default (`--tail trim`) a silent tail is **left out** of the pieces and of the video, and the mix of the video cuts the song there with a 50 ms fade so that it does not click; `--tail outro` keeps it as the last piece, marked `outro` (several of up to `--max` seconds when it is longer), which the videoclip shows black by default. A silent start is only reported (`cut.silence` in `pieces.json` and in `cut.notes`) and kept, so that the words keep their times.

**The size of the pieces is yours.** `--by auto` (the default) cuts between `--min` and `--max`, any values you set; `--by line` makes one piece per sung line, `--by section` one per section of the song and `--by fixed --every N` one every N seconds on the nearest beat (the last three ignore the limits and drop a cut closer than half a second to the one before; `cut.way` says which was used). Then you can change the cuts by hand with `veritmo song edit <folder> --song <song>`: `--split N:SECONDS` cuts piece N in two at a time inside it, `--move N:SECONDS` moves the cut that starts piece N, `--join N` joins piece N with the next one and `--delete-cut N` deletes the cut that starts piece N. The new cut goes to the nearest word start or beat within half a second unless you add `--no-snap`, and then onto a frame boundary, never after the start of the word it precedes. Only the pieces whose limits changed are written again (the others keep their files, renamed if their number changed), and the preview and `pieces.json` are made again; the song is still rebuilt to the sample. The piece that starts at a cut of yours is `cut: hand`. A new chop with another way replaces your cuts, unless you add `--keep-edits`. The server does the same with `way`, `every_seconds` and `keep_edits` in the chop, and `POST .../songs/{track}/{variant}/chop/edit` for the changes by hand, and `POST .../songs/{track}/{variant}/chop/lines` to correct, delete or add the lines of a piece after hearing it (the correction is kept with the chop, `keep_edits` keeps it, and the karaoke and subtitles use it), and `DELETE .../songs/{track}/{variant}/chop` to start the song again from nothing (it deletes the folder of the chop: cuts, treatment, prompts and cast; the song and the projects already made are not touched). The server does the same at `POST /api/projects/{id}/songs/{track}/{variant}/chop`, with the words of the newest piece of that song whose words were heard. It needs `ffmpeg`, and `ffprobe` to check the durations.

**Prompts for every piece (server).** Once a song is chopped, the director can write what each piece should show, ready for an image or a video tool. `POST .../songs/{track}/{variant}/chop/treatment` (with your own `idea` if you have one) writes the treatment of the whole video: what it is about, its look, the arc from verses to choruses and the recurring characters. Read it, change it with `PUT .../chop/treatment` and approve it (`approved: true`); the pieces are written only from an approved treatment. `POST .../chop/prompts` then writes, for each piece, an image prompt, a video prompt (only the motion), the camera, whether the singer is on camera and a note of continuity with the piece before, in batches that each see the treatment and the last two pieces written. `PUT .../chop/prompts/{n}` changes the fields you send of piece N, and `POST .../chop/prompts/{n}/rewrite` (with an optional `instruction`) writes piece N again seeing the pieces around it; no other piece changes. Everything is in `pieces.json` (`treatment`, and `prompts` on each piece) and in `prompts.md` next to the pieces, with who wrote each one (`director`, `user` or `fallback`; a fallback says why in `note`). A change of the cuts keeps the prompts of the pieces whose limits did not change; `only_missing` writes the new ones.

**A cast whose members keep their face (server).** The characters of the treatment can have a reference picture each, so that every shot that shows them starts from the same face. `POST .../chop/cast/{name}/reference` draws it from the description (alone, neutral pose, plain background, in the look of the treatment; a new seed each time, so ask again for another; `prompt` says what to draw instead of the description and is kept as `reference_prompt`, `model` is an id of `image_models` in `GET /api/generation/options`, and the member says which one drew it in `reference_model`; a model that cannot draw now is a 422 with the reason); `PUT .../chop/cast/{name}/reference` takes your own picture (png, jpeg or webp) instead; `GET` shows it. When every member has one, look at them and approve them with `POST .../chop/cast/approve` (`cast_approved` in the treatment); any later change of the cast (a member, a description, a picture) takes the approval back. Then `chop/project` with `continuity: cast` makes the first picture of every shot that shows a member (the director's `cast` of the piece, or the member's name in its image prompt, or the singer when they are on camera) by redrawing that member's picture in the shot with an editing model (FLUX.1 Kontext or Qwen-Image-Edit, `defaults.retouch` of the project, the one of Models that fits the machine), instead of drawing it from words; the other shots are drawn as usual, and the clips of a piece go on from that first picture. It is refused, saying what is missing, without approved pictures or without an editing model. One reference per shot: with several members the first of the cast. With `continuity: continuous` the same, and inside a section each piece goes on from the last clip of the one before: its first scene has `depends_on` (its first picture is that clip's last frame, nothing is drawn or redrawn), the clips are made in order, and once a chain has 4 clips (`chain_clips` changes it) the next piece starts again from its own picture (the cast's, when it shows a member) so the colour and the face do not drift, and every clip that goes on from another has its first frame refreshed before it is animated (the editing model redraws it lightly with the cast's reference, `refresh` in the scene format, strength `defaults.retouch.refresh_strength`, 0.3 by default, then its colours go back to the chain's first picture; measured: a face 2.3 times closer to the reference for 12 % more time, one editing picture per chained clip): each clip starts from one decoded frame, and measured with LTX-2.3 the jacket of the reference lost its colours in 4-5 clips; a piece is never cut in the middle, so a chain can go over the limit by the clips of its last piece, and `warnings` says when a piece restarts for this reason; a clip of yours, a page of motion, a still or black cuts the chain, and `pieces[].continues` in the answer says what each piece goes on from. With `continuity: keyframes` the same cast, but no clip goes on from another: every clip of a section has its own first picture (the reference redrawn with another seed) and ends on the first picture of the next clip (`end_from`, across pieces too), so each cut is the same picture on both sides and nothing drifts; it needs an engine that takes a last frame (LTX-2.3), cannot be combined with `continuous`, and `pieces[].continues` / `ends_on` say how the pieces are linked.

**The video project of a chopped song (server).** `POST /api/projects/{id}/songs/{track}/{variant}/chop/project` makes a video project from the chop: the song is its soundtrack and every piece is one scene (or a few) of exactly the piece's frames, made from the prompts of the director, from a clip of yours (`kind: clip`), as a picture with a slow camera (`picture`) or as typography (`motion`). The frames each clip is asked for come from the grid and the frame rate of the animation engine of the project (Wan, LTX-2.3, MiniMax-H3, AnimateDiff, or `max_clip_seconds`); a clip is only trimmed, never looped, and a piece longer than one clip is made of several. The lyrics are burned over the finished video after the song is mixed (`subtitles` of the project, an ASS file), per piece `none`, `subtitle` or `karaoke`; the pieces are cut exactly at their boundaries unless a `crossfade` is asked for. `dry_run` answers the project without making it, and refuses what the real creation would refuse (the same checks: a clip that is not there, an animation engine that is not installed). The base `yaml` only has to name what it wants to change: what it leaves empty of its engine (`defaults.animate`: LTX 2.3 and MiniMax H3) is completed with the files installed on the machine, and an empty `output.file` with `out/<id>.mp4`; what it writes itself always wins, and each thing completed comes back in `warnings` (for example `defaults.animate.vae was not set: models/video/...`) so it can be written in the base to change it. The answer lists the `shots` (the clips of the generated pieces at their place in the song) and marks a shot `singer` when the singer is on camera while a line is sung; the mark changes nothing in how the shot is made, and the project keeps the list in `sources/shots.json`. Once the project is rendered, `POST /api/music-motion/pieces/{id}/video/from-project` puts its clips in the video track of a piece of the same song. The lyrics of a project that exists can be changed afterwards with `POST /api/projects/{id}/lyrics {lyrics, pieces?}`: it writes the subtitles file and its block again with the same rules and touches neither the scenes nor the cache (with `"from": "project"` the pieces are the project's own and the words the ones heard in the song, spread by time, so the song can have been chopped again), so the next run only draws the words again over the clips already made (`409` with an active run, `422` for a project that does not come from a chop).

## Example run

```bash
bash scripts/build-sd.sh
bash scripts/get-piper.sh
bash scripts/get-models.sh
bin/veritmo --gpu 1 --keep-tmp scenes.yaml
```

Re-running with `--keep-tmp` from the previous run and only `scene_outro`'s prompt changed:

```bash
bin/veritmo --gpu 1 --keep-tmp --only scene_outro scenes.yaml
```
