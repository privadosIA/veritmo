"""Fetches the weights of LongCat-Video-Avatar 1.5 at pinned revisions (about 33 GB: the INT8 DiT, the distillation LoRA, Whisper and the UMT5 encoder; the bf16 DiT is not fetched)."""
import sys

sys.path.insert(0, "/opt")
import fetchlib as f  # noqa: E402

PINS = {
    # https://huggingface.co/meituan-longcat/LongCat-Video-Avatar-1.5 (MIT)
    "avatar": ("meituan-longcat/LongCat-Video-Avatar-1.5", "92016c71d5d318d0f5d84e4db30015a571484ab6"),
    # https://huggingface.co/meituan-longcat/LongCat-Video (MIT): only the tokenizer, the UMT5 text encoder, the VAE and the scheduler; the code
    # looks for them in a folder called LongCat-Video next to the checkpoint folder
    "base": ("meituan-longcat/LongCat-Video", "03b55529b1d1d4045f5fbe14d65c8c6e8116b278"),
}

if f.is_done("longcat", PINS):
    f.log("longcat: already fetched with these pins")
    sys.exit(0)

repo, rev = PINS["avatar"]
f.hf(repo, rev, "LongCat-Video-Avatar-1.5",
     allow=["config.json", "model_index.json", "scheduler/*", "lora/*", "base_model_int8/*", "vocal_separator/*",
            "whisper-large-v3/*.json", "whisper-large-v3/model.safetensors", "whisper-large-v3/merges.txt", "whisper-large-v3/vocab.txt"])
repo, rev = PINS["base"]
f.hf(repo, rev, "LongCat-Video", allow=["tokenizer/*", "text_encoder/*", "vae/*", "scheduler/*"])

f.need("LongCat-Video-Avatar-1.5/base_model_int8/quantized_model.safetensors.index.json",
       "LongCat-Video-Avatar-1.5/base_model_int8/quantized_model-00004-of-00004.safetensors",
       "LongCat-Video-Avatar-1.5/lora/dmd_lora.safetensors",
       "LongCat-Video-Avatar-1.5/whisper-large-v3/model.safetensors",
       "LongCat-Video-Avatar-1.5/vocal_separator/Kim_Vocal_2.onnx",
       "LongCat-Video/text_encoder/model-00005-of-00005.safetensors",
       "LongCat-Video/vae/diffusion_pytorch_model.safetensors",
       "LongCat-Video/tokenizer/spiece.model")
f.finish("longcat", PINS)
