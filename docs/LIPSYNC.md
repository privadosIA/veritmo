# Lip sync (experimental)

> **Lip sync is experimental and the result is poor (the mouth is redrawn at low resolution and can look soft or pasted on). Leave it off unless you want to try it.**

It re-syncs the mouth of a clip to a voice with MuseTalk 1.5 (the C# port in `dotnet/musetalk`, no Python at run time). In a music video it can be asked for on the shots where the singer is on camera while a line is sung. It is **off by default**, in every project, scene and request.

Why it is here at all: it is the only lip-sync model that fits the cards of this project (LongCat and Wan S2V do not run on them, see [LIPSYNC_STUDY.md](LIPSYNC_STUDY.md)), and the owner wanted to be able to try it. What it does: it finds the face, redraws a 256x256 crop of the mouth region with the voice, and pastes it back. Expect a soft patch on stylised video, little movement on fast lyrics and no change at all where no face is found.

## Install

1. The service (2.1 GB with NVIDIA's CUDA runtime, of which 1.7 GB is downloaded the first time and cached; it is never built by a plain `get-services.sh`):

   ```bash
   bash scripts/get-services.sh --only musetalk
   ```

   A copy of Veritmo without the `dotnet/` folder builds it from a checkout of the `musetalk` repository: `VERITMO_SERVICES_SRC=<folder that holds the checkout, named musetalk> bash scripts/get-services.sh --only musetalk`.

2. The models. They are **made, not downloaded**: nobody hosts them, and the training data of the UNet (HDTF) carries a licence risk that the person who makes them takes (`dotnet/musetalk/THIRD_PARTY.md`). This needs Python 3.11, once, and about 4 GB of downloads (the PyTorch weights, at pinned revisions) and 5.3 GB of disk for the result:

   ```bash
   bash scripts/export-lipsync-models.sh        # writes models/musetalk (fp32 and fp16) and models.json
   ```

   Every model is checked against its source on export, and `models.json` keeps the size and SHA-256 of each file; the service refuses to start on a file that does not match.

3. Start it from the **Environment** screen (it does not start by itself, and neither does a run). It needs about 11 GB of free memory on one card (measured peak 10.1 GB on an RTX 4070; the 8 GB cards were not measured and are not supported).

## Use

- `POST /api/projects/{id}/songs/{track}/{variant}/chop/project` with `"lipsync": true` marks the scenes of the shots where the singer is on camera while a line is sung **and the director wrote a `close` or `medium` shot size**: a `wide` or `detail` shot is not marked (the face is too small or cut), and the `warnings` name its piece. A piece with no shot size is marked, with a warning, because its scale is not known. The answer's `warnings` carries the sentence above and `lipsync_scenes` says how many scenes were marked.
- In a `scenes.yaml`, `lipsync: true` on a scene asks for it for that scene, with no restriction on the shot: you decide.
- Turn it off by removing the flag: the video goes back to the clip from before the re-sync, without redrawing it.

The service itself leaves a clip as it is, also for a scene marked by hand, when the face is under about 100 px tall in most of the frames or when it is not found for longer than the hold (`--face-hold`, 12 frames by default, about half a second): a clip is never half redrawn, and the run says which of the two it was.

If the service is stopped, the models are missing, demucs is not there or a clip has no face, the shot keeps the clip it had and the run says why: lip sync never makes a run fail.

## What it costs

On an RTX 4070 a 5 s verse takes about 12.5 s (the Python original 64 s); a 2 s clip 5.6 s in fp16 and 7.0 s in fp32; on the CPU about 1.6 s per frame, which is why it is not offered without a card. The service runs one clip at a time.
