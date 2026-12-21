"""Fetches the RVC base files the code loads (about 1 GB): the HuBERT content encoder, the RMVPE pitch extractor and, for training, the v2 pretrained
generator and discriminator at 40k and the `mute` set. All from one Hugging Face repository at a pinned commit. Their licences are in the study
(1.2): the code's MIT does not cover them, and several are listed there as not found."""
import os
import sys

sys.path.insert(0, "/opt")
import fetchlib as f  # noqa: E402

PINS = {
    # https://huggingface.co/lj1995/VoiceConversionWebUI (tag mit, no LICENSE file), latest commit on 2026-12-20
    "base": ("lj1995/VoiceConversionWebUI", "e6d0c1a17da07c33557852f9dfa2bd44cc75737d"),
}

if f.is_done("rvc", PINS):
    f.log("rvc: already fetched with these pins")
    sys.exit(0)

repo, rev = PINS["base"]
f.hf(repo, rev, "assets", allow=["hubert_base/*", "rmvpe.pt", "pretrained_v2/f0G40k.pth", "pretrained_v2/f0D40k.pth", "mute.zip"])
# the cli looks for the pitch model in assets/rmvpe/
os.makedirs(os.path.join(f.W, "assets", "rmvpe"), exist_ok=True)
src = os.path.join(f.W, "assets", "rmvpe.pt")
dst = os.path.join(f.W, "assets", "rmvpe", "rmvpe.pt")
if os.path.exists(src) and not os.path.exists(dst):
    os.replace(src, dst)
sums = {name: f.sha256(os.path.join(f.W, "assets", name)) for name in ("rmvpe/rmvpe.pt", "pretrained_v2/f0G40k.pth")}
f.finish("rvc", PINS, {"sha256": sums})
