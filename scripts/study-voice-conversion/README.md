# Voice conversion study (throwaway)

Containers to try Vevo2, RVC and YingMusic-SVC on the extracted vocals of a song, outside Veritmo; see
[docs/VOICE_CONVERSION_STUDY.md](../../docs/VOICE_CONVERSION_STUDY.md) for the question, the licences read, the method and the results. Python lives only here,
in containers, for the study: the engines the owner picks at the gate are ported to .NET afterwards. Nothing in this folder is built by the release or published
as an image, and **nothing private is kept in the repository**: no weights (they are downloaded when an engine is launched, into `VC_WEIGHTS`, default
`~/.cache/veritmo-voice-study`), no recording of a voice, no voice model, no output audio. Every script refuses a voice, a vocals file, an output or a weights
folder that is inside the repository.

This folder does not share code with `scripts/study-lipsync/`: it has its own `lib.sh`, `fetchlib.py` and `measure.sh`.

## Use

```bash
# 1. the vocals of a song (a WAV, the `vocals` part) and, per engine, the voice
bash scripts/study-voice-conversion/vevo2/run.sh     --vocals vocals.wav --voice recording.wav --out out/vevo2.wav --gpu 0
bash scripts/study-voice-conversion/rvc/run.sh       --vocals vocals.wav --voice model.pth [--index model.index] --out out/rvc.wav --gpu 0
bash scripts/study-voice-conversion/yingmusic/run.sh --vocals vocals.wav --voice recording.wav --out out/yingmusic.wav --gpu 0   # comparison only

# 2. train an RVC voice from recordings of the person (outside the product; the recordings and the results live outside the repository)
bash scripts/study-voice-conversion/rvc/train.sh --dataset ~/private/my-voice --name my-voice --out ~/private/rvc-out --epochs 200 --gpu 0

# 3. time and peak memory of any run (a second launch: the first one includes the build and the download)
bash scripts/study-voice-conversion/measure.sh --gpu 0 --json out/vevo2.measure.json --audio out/vevo2.wav -- \
     bash scripts/study-voice-conversion/vevo2/run.sh --vocals vocals.wav --voice recording.wav --out out/vevo2.wav --gpu 0
```

Every `run.sh` takes `--gpu N`, `--seed N` (where the engine has one), `--online`, `--dry-run` (prints the `docker run` and runs nothing) and, after `--`, the
extra arguments of the engine's own script. The first run of an engine builds its image and fetches its files (one network step, at pinned revisions);
after that it runs **with no network** (`--network none`), so anything the code still tries to download fails loudly instead of fetching an unpinned
file. `VC_MEMORY=48g` caps the RAM of the container, swap included. Needs Docker with the NVIDIA container toolkit (`VERITMO_DOCKER=podman` for another CLI).

## What is pinned (2026-12-20)

CUDA 12.8 and PyTorch 2.7.1 (cu128) in every image: the wheels that carry kernels for the RTX 5060 cards (sm_120). That, and dropping what only a web UI,
a GUI or a training run uses, are the only changes made to the requirements of the three projects.

| Engine | Code | Files it loads | Licences (study, part 1) |
|---|---|---|---|
| Vevo2, flow-matching path | Amphion `26f68831` (MIT) | `RMSnow/Vevo2` `2674843c` (about 11 GB), Whisper `medium` (openai-whisper) | weights **CC BY-NC-ND 4.0**: study use only, never converted; code MIT |
| RVC v2, inference and training | RVC `81eed5e8` (MIT) | `lj1995/VoiceConversionWebUI` `e6d0c1a1`: `hubert_base/`, `rmvpe.pt`, `pretrained_v2/f0G40k.pth`, `f0D40k.pth`, `mute.zip` | base files' licences largely **not found**: see the study |
| YingMusic-SVC (comparison only) | `4974a80c` (README says MIT; built on Seed-VC, GPL-3.0) | `GiantAILab/YingMusic-SVC` `da6b7393`, RMVPE, CAM++ `e4b6ede7`, Whisper-small `973afd24`, BigVGAN `95a9d1dc` | checkpoint **CC BY-NC 4.0**; never ported |

The reference scripts of Vevo2 and YingMusic-SVC have their input paths written in them. `vevo2/entry.sh` calls the functions of `infer_vevo2_fm.py` with
the arguments instead (and keeps its `snapshot_download` off the network); `yingmusic/entry.sh` runs `my_inference.py` with its own command line. RVC's
`infer/cli.py` is used as it is, and `rvc/train_driver.py` runs, one by one, the scripts and arguments that the reference web UI runs for its train button
(the web UI itself is not installed).

## State

Written and run on 2026-12-20: `shellcheck` is clean, the three images are built and each engine ran end to end on the RTX 4070 (stand-in voices; see part 4.0
of the study for the numbers). The builds found what the READMEs of the engines do not say, and it is all in the Dockerfiles and scripts: `pyworld`, `ruamel.yaml`
and `six` for Vevo2; a virtual environment for RVC (Ubuntu 24.04's `wheel` clashes with its requirements); RVC's training scripts run as modules
(`python -m train.preprocess`), not as scripts; a `main` reference in the Hugging Face cache of YingMusic-SVC, which asks for `main` with no network; and a
writable numba cache (`NUMBA_CACHE_DIR`). The trained RVC model is `<out>/weights/<name>_e<epoch>_s<steps>.pth` and its index is
`<out>/logs/<name>/added_*.index` (the one in `<out>/indices/` is a link that only resolves inside the container).
