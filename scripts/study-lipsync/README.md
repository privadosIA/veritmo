# Lip-sync study (throwaway)

Containers to try lip-sync models outside Veritmo; see [docs/LIPSYNC_STUDY.md](../../docs/LIPSYNC_STUDY.md) for the question, the candidates, the
method and the results. Python lives only here, in containers, for the study: the chosen model is ported to .NET afterwards. Nothing in this
folder is built by the release or published as an image, and **no weights are kept in the repository**: they are downloaded when a model is
launched, into `LIPSYNC_WEIGHTS` (default `~/.cache/veritmo-lipsync`; the scripts refuse a folder inside the repository). Set `LIPSYNC_MEMORY` (for example `LIPSYNC_MEMORY=48g`) to cap the RAM of the container, swap included: a model that asks for more than the host has dies alone instead of hanging the machine (LongCat did that once, with no cap, and the computer had to be switched off).

## State

Written on a Mac, then built and run on the Linux server on 2026-12-09 (RTX 5060 Ti 16 GB and RTX 4070 12 GB, 62 GB of RAM). The images build;
LatentSync and MuseTalk ran, **LongCat and Wan S2V do not run on this machine** (see the table and the results in
[docs/LIPSYNC_STUDY.md](../../docs/LIPSYNC_STUDY.md)). Two builds were the likely trouble spots, and a failure there is a result to write down, not something
to patch around blindly:

- **LongCat**: flash-attn 2.7.4.post1 is compiled from source (sm_80 and sm_120): 30-90 minutes and several GB of RAM (`--build-arg MAX_JOBS=2` if it runs out).
  The model has no fallback to plain attention, so there is no way around it.
- **MuseTalk**: mmcv 2.0.1 is compiled with its CUDA ops against torch 2.7.1, newer than anything that version was written for.

## Use

```bash
# 1. one verse (5 s), its vocal stem from demucs, one portrait, and for the two re-sync models a clip of the singer (Wan 2.2 5B)
bash scripts/study-lipsync/longcat/run.sh    --image portrait.png --audio vocals.wav --out out/longcat.mp4   --gpu 0
bash scripts/study-lipsync/wan-s2v/run.sh    --image portrait.png --audio vocals.wav --out out/wan-s2v.mp4   --gpu 0 --seed 1
bash scripts/study-lipsync/latentsync/run.sh --video clip.mp4     --audio vocals.wav --out out/latentsync.mp4 --gpu 0
bash scripts/study-lipsync/musetalk/run.sh   --video clip.mp4     --audio vocals.wav --out out/musetalk.mp4   --gpu 0

# 2. time and peak memory of a run (the card to watch is the one the model runs on)
bash scripts/study-lipsync/measure.sh --gpu 0 --json out/longcat.measure.json --video out/longcat.mp4 -- \
     bash scripts/study-lipsync/longcat/run.sh --image portrait.png --audio vocals.wav --out out/longcat.mp4 --gpu 0

# 3. the lip-sync score of any output (LSE-C higher is better, LSE-D lower is better)
bash scripts/study-lipsync/syncnet.sh --video out/longcat.mp4 --json out/longcat.sync.json
```

Every `run.sh` takes `--gpu N` (the card number), `--seed N` (where the model has one), `--prompt "..."` (LongCat and Wan), `--online` and, after `--`,
the extra arguments of the model's own script. The first run of a model builds its image and fetches its weights; after that the model runs **with
no network** (`--network none`), so anything the code still tries to download fails loudly instead of fetching an unpinned file. Needs Docker with the
NVIDIA container toolkit (`VERITMO_DOCKER=podman` for another CLI). Run `measure.sh` on a second launch: the first one includes the build and the download.

## What is pinned

Each Dockerfile names the commit of the code (build argument) and each `fetch.py` the revision of every weight repository. CUDA is 12.8 and PyTorch
2.7.1 (cu128) in every image: the wheels that carry kernels for the RTX 5060 cards (sm_120); the requirements of the four repositories are older and
have none. That is the one change made to them (plus dropping packages that only the training or the web UI use).

| Model | Code | Weights | Size | Card it is meant for |
|---|---|---|---|---|
| LongCat-Video-Avatar 1.5, INT8, 8 steps | meituan-longcat/LongCat-Video `58eb336e` | LongCat-Video-Avatar-1.5 `92016c71`, LongCat-Video `03b55529` | ~42 GB | does **not** load in 62 GB of RAM (needs more than 58 GB of process memory while loading; measured, killed by a 56 GB cap) |
| Wan 2.2 S2V 14B | Wan-Video/Wan2.2 `1ea34ff4` | Wan-AI/Wan2.2-S2V-14B `dab4e9c5` | ~45 GB | does **not** fit 16 GB: the official `generate.py` loads the ~28 GB bf16 model straight onto the card (CUDA out of memory in 40 s; `--convert_model_dtype` changes nothing) |
| LatentSync 1.5 | bytedance/LatentSync `8fa65be7` (2025-03-19: the 1.5 code; the head is 1.6) | ByteDance/LatentSync-1.5 `32a20d29`, sd-vae-ft-mse `31f26fde` | ~6 GB | 8 GB |
| MuseTalk 1.5 | TMElyralab/MuseTalk `c7513c27` | TMElyralab/MuseTalk `b32b9e5e`, sd-vae-ft-mse, whisper-tiny `169d4a43`, DWPose `1a714410`, face-parse (Drive) | ~4 GB | 8 GB |
| SyncNet (the score) | joonson/syncnet_python `907c0b57` | the two files of LatentSync-1.5 `32a20d29`, identical (SHA-256) to the Oxford downloads | 145 MB | any |

## Licences read (at those revisions, 2026-12-09)

The question that matters is whether the chosen model can be ported and shipped in Veritmo, so what is *not* settled is written down too.

| Model | Code | Weights | To settle before it enters the product |
|---|---|---|---|
| LongCat-Video-Avatar 1.5 | MIT (`LICENSE`) | MIT (model card) | The Whisper-large-v3 copy it ships (Apache-2.0 on its card) is fine; **`Kim_Vocal_2.onnx` (the vocal separator, an MDX-Net model of UVR) has no licence stated in the model repository**: read it, or use demucs, which Veritmo already has. The UMT5 encoder and the VAE come from `LongCat-Video` (MIT). |
| Wan 2.2 S2V | Apache-2.0 (`LICENSE.txt`) | Apache-2.0 (model card) | The wav2vec2 audio encoder inside the repo (`wav2vec2-large-xlsr-53-english`) is Apache-2.0 on its own card; the UMT5 encoder is Apache-2.0. Nothing open. |
| LatentSync 1.5 | Apache-2.0 | **CreativeML OpenRAIL++-M (model card)**, not Apache | It has use restrictions that travel with the weights and any derivative: read the card before the port is decided. The study document said "check the model card": this is what it says. `sd-vae-ft-mse` is MIT; Whisper tiny is Apache-2.0. |
| MuseTalk 1.5 | MIT | MIT (`LICENSE.txt`, "any purpose, even commercially") | Its `NOTICE` lists the components: DWPose is Apache-2.0; **the face-parsing model is a Google Drive file with no pinned revision** (its SHA-256 is recorded on the first fetch) and its source licence was not read; ResNet-18 is torchvision's (BSD). |
| SyncNet | MIT | the Oxford file, no licence stated | Only used to score, never shipped. |

None of this is legal advice: it is what each repository and model card say. A model that survives the study gets its licences read again
from the files themselves, including every component it downloads, before a line of its port is written.
