"""Fetches what YingMusic-SVC loads (about 6 GB): its checkpoint (CC BY-NC 4.0, comparison only), its RMVPE and CAM++ files and the Whisper-small and BigVGAN
repositories that its config names, all at pinned revisions, into the layout the script expects (./checkpoints, with a Hugging Face cache in hf_cache)."""
import os
import sys

sys.path.insert(0, "/opt")
import fetchlib as f  # noqa: E402
from huggingface_hub import hf_hub_download, snapshot_download  # noqa: E402

PINS = {
    "ying": ("GiantAILab/YingMusic-SVC", "da6b73938afeb7ede4c8d93ef007af2abb04ef49"),  # tag cc-by-nc-4.0
    "rmvpe": ("lj1995/VoiceConversionWebUI", "e6d0c1a17da07c33557852f9dfa2bd44cc75737d"),
    "campplus": ("funasr/campplus", "e4b6ede7ce16997aff4ae69fbca1f0175e2afede"),
    "whisper": ("openai/whisper-small", "973afd24965f72e36ca33b3055d56a652f456b4d"),
    "bigvgan": ("nvidia/bigvgan_v2_44khz_128band_512x", "95a9d1dcb12906c03edd938d77b9333d6ded7dfb"),
}

if f.is_done("yingmusic", PINS):
    f.log("yingmusic: already fetched with these pins")
    sys.exit(0)

ck = os.path.join(f.W, "checkpoints")
cache = os.path.join(ck, "hf_cache")
repo, rev = PINS["ying"]
f.hf(repo, rev, "model", allow=["YingMusic-SVC-full.pt", "bs_roformer.ckpt"])
for key, filename in (("rmvpe", "rmvpe.pt"), ("campplus", "campplus_cn_common.bin")):
    repo, rev = PINS[key]
    f.log(f"{repo}@{rev[:10]} {filename}")
    hf_hub_download(repo_id=repo, filename=filename, revision=rev, cache_dir=ck)
    # the script asks for "main" with no network: the cache needs a `main` reference that points at the pinned commit
    refs = os.path.join(ck, "models--" + repo.replace("/", "--"), "refs")
    os.makedirs(refs, exist_ok=True)
    with open(os.path.join(refs, "main"), "w") as fh:
        fh.write(rev)
for key in ("whisper", "bigvgan"):
    repo, rev = PINS[key]
    f.log(f"{repo}@{rev[:10]} -> hf_cache")
    snapshot_download(repo_id=repo, revision=rev, cache_dir=cache)
    refs = os.path.join(cache, "models--" + repo.replace("/", "--"), "refs")
    os.makedirs(refs, exist_ok=True)
    with open(os.path.join(refs, "main"), "w") as fh:
        fh.write(rev)
f.finish("yingmusic", PINS)
