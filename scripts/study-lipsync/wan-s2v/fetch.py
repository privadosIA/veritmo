"""Fetches the weights of Wan 2.2 S2V 14B at a pinned revision (about 48 GB: the DiT in four parts, the UMT5 encoder, the VAE and wav2vec2)."""
import sys

sys.path.insert(0, "/opt")
import fetchlib as f  # noqa: E402

# https://huggingface.co/Wan-AI/Wan2.2-S2V-14B (Apache-2.0)
PINS = {"s2v": ("Wan-AI/Wan2.2-S2V-14B", "dab4e9c55bbe4c8c4d03db1c2c98c7f0ac9c454b")}

if f.is_done("wan-s2v", PINS):
    f.log("wan-s2v: already fetched with these pins")
    sys.exit(0)

repo, rev = PINS["s2v"]
# not the example media, nor the flax copy and the evaluation logs of the wav2vec2 folder
f.hf(repo, rev, "Wan2.2-S2V-14B", ignore=["assets/*", "*.msgpack", "wav2vec2-large-xlsr-53-english/log_*", "wav2vec2-large-xlsr-53-english/*.sh",
                                          "wav2vec2-large-xlsr-53-english/eval.py"])
f.need("Wan2.2-S2V-14B/diffusion_pytorch_model-00004-of-00004.safetensors",
       "Wan2.2-S2V-14B/models_t5_umt5-xxl-enc-bf16.pth",
       "Wan2.2-S2V-14B/Wan2.1_VAE.pth",
       "Wan2.2-S2V-14B/google/umt5-xxl/spiece.model",
       "Wan2.2-S2V-14B/wav2vec2-large-xlsr-53-english/model.safetensors")
f.finish("wan-s2v", PINS)
