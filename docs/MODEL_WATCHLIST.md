# Models to watch

Models and add-ons seen by the owner that could improve Veritmo, written down so they are not lost. Nothing listed here is in the catalog yet. Each entry
says what it would give, what it needs before it can enter, and where it would go. An entry enters the catalog through a change of its own, after
the videoclip main path (`improve-videoclip-shots`: chop, prompts, picture, animation, assembly) works end to end.

Rules for every entry: it must run through the engines Veritmo already ships (stable-diffusion.cpp, llama.cpp, the .NET ports), never Python; its
licence is read and written in `docs/MODEL_LICENCES.md`; a licence with conditions (territory, non-commercial, gated weights) gets an explicit
acceptance, like Stable Fast 3D and MiniMax H3, and is never preselected nor shipped in an image.

Ideogram 4.6 dev (a Retouch engine with several references, measured on 16 GB and 12 GB cards) and the MiniMax H3 Anime2Realism LoRA
(a catalog entry that needs the MiniMax H3 acceptance, with several LoRAs per animation) went into the catalog through `add-ideogram-and-multi-lora`;
their licences are in `docs/MODEL_LICENCES.md`. What is left to watch:

## A person mask with a clean licence (replaces `u2net_human_seg`)

- **What**: the person-segmentation model of the video-edit tools (`vision-video-edit`, `u2net_human_seg.onnx`, used by the person mask) is a **component to
  replace**: its weights are Apache-2.0/MIT but it was trained on the Supervisely Person Dataset, which is licensed for non-commercial use only. The owner's
  rule for auxiliary components (the one that replaced DWPose's and BiSeNet's training sets in the lip-sync work) is that a research-only or
  non-commercial training set is replaced, not used. Depth Anything V2 **Small** (Apache-2.0) stays.
- **Would need**: a person or salient-object segmentation model whose weights and training data are both commercial-friendly, small enough to run
  on the CPU in the .NET service (`dotnet/videovision`) through ONNX; measure it against `u2net_human_seg` on the same clips (edge quality, hair, hands,
  time per frame); then swap the file of the catalog entry and drop this note.
- **Until then**: the entry says its commercial use is not confirmed, and the person-mask tools keep working for personal use.

## Several context frames for H3 (continuity between clips)

- **What**: the idea of `geiru_context_suite` / `ComfyUI-H3-Motion-Context` (ComfyUI nodes, **GPL: ideas only, never their code**): each H3 clip
  continues from several of the previous clip's last frames as context, not just one, with the sequence anchored to a starting picture and some
  noise on the inherited frames.
- **Where it stands**: the anchor half is in Veritmo already, done our own way (`continuous` refreshes each chained clip's first frame from the
  cast's reference with Kontext; `improve-videoclip-shots` 3.4, option E, the winner over the plain chain and the keyframes). The several-frames half
  was not tried: stable-diffusion.cpp gives H3 a first and a last frame only, not a sequence of context frames (Wan VACE could, with its control
  video).
- **Would need**: sd.cpp passing a run of context frames to H3 (watch its releases), then a test on the same "El faro" section against option E
  (cuts, jumps inside clips, face drift).
