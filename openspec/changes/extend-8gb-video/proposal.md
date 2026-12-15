# Proposal: extend-8gb-video

## Why

`add-8gb-profile` (archived 2026-12-09) gave small cards the ACE-Step 8 GB / 6 GB sets, the low-VRAM mode of `sd` (`--offload-to-cpu --clip-on-cpu
--vae-tiling`, `--vae-on-cpu` for video) and the verdicts `yes-slow` / `tight-slow`. But only **SD 1.5** has a measured low-VRAM figure, so the planner's
per-row choice was left out on purpose ("no other row has a measured low figure") and **video on an 8 GB card is still what it was**: Wan 2.2 5B Q4
and AnimateDiff. The owner's RTX 5060 8 GB / 32 GB machine is "un poco mierder" for video, which is the heart of the music video
(`improve-videoclip-shots`).

Public evidence says more fits: a 2026 guide reports Wan 1.3B native on 8 GB and Wan 2.2 5B at 480p with light quantisation, and Wan 2.2 14B with GGUF
and offload at about 8 GB peak (slow: about 18–22 min per 5 s at 480p). Another local engine (FreeVideo, Apache-2.0, Python) runs a video model in
8 GB with weight streaming, prefetching and chunked computation, and offers a half-resolution preview before the full render. Those are reports,
not measurements on this project's engines.

## What changes

- **Measure the video rows in low-VRAM mode on the 8 GB card**: Wan 2.2 5B (Q4 and Q8, 480p and 704p), Wan 2.2 A14B (Q4, 480p), Wan 2.1 T2V 1.3B,
  LTX 2.3 (Q4), Wan VACE 1.3B, and the picture rows SDXL and FLUX.1 Kontext (Q4) — peak VRAM, RAM and time per 5 s clip or picture, with the
  benchmark of the setup, recorded as `vram_mb_low` / `ram_mb_low` with the machine named. MiniMax H3 only if its licence was accepted
  (`h3-licence-territory`).
- **Ideogram 4.6 Retouch on 8 GB** (moved here from `add-ideogram-and-multi-lora`): measure its low-memory mode on the 8 GB card and connect it to the Retouch; until then Ideogram is offered from 12 GB.
- **The planner's per-row choice** left out of `add-8gb-profile` 2.1: for each row, normal mode when it fits, low mode when only that fits (and the
  RAM covers it), the run recording the mode, and its time estimate from the measured low figure.
- **Half-resolution preview** of a video scene or a videoclip piece: the same seed and prompt at half the width and height (about a quarter of the
  time), to judge a piece before paying for the full render; "Render full" reuses the seed.
- **Weight streaming beyond `--offload-to-cpu`**: read how stable-diffusion.cpp at the pinned revision loads and offloads (whole model vs per block),
  and compare with per-block streaming and prefetch; only a note and, if `sd` lacks it, a request upstream — no fork of the engine here.

## What does not change

- Cards of 12 GB and more keep their models and normal mode.
- No new engine; no Python.

## Impact

- `internal/capability/table.json` (low figures), the planner's mode choice and estimate, the run statistics, a preview route for scenes and pieces,
  `docs/INSTALL.md` table and README tiers regenerated, `docs/DEVELOPMENT.md` (the measurements).
