"""Fetches the weights of LatentSync 1.5 at pinned revisions (about 5.5 GB), the VAE it loads by name, and the face detectors of torch.hub."""
import os
import sys

sys.path.insert(0, "/opt")
import fetchlib as f  # noqa: E402

PINS = {
    # https://huggingface.co/ByteDance/LatentSync-1.5 (card: CreativeML OpenRAIL++-M: it has use restrictions, read it before anything is published)
    "latentsync": ("ByteDance/LatentSync-1.5", "32a20d29aead0498e3e885e90dbbe8027da1b61b"),
    # https://huggingface.co/stabilityai/sd-vae-ft-mse (MIT): scripts/inference.py loads it by this name
    "vae": ("stabilityai/sd-vae-ft-mse", "31f26fdeee1355a5c34592e401dd41e45d25a493"),
}

if f.is_done("latentsync", PINS):
    f.log("latentsync: already fetched with these pins")
    sys.exit(0)

repo, rev = PINS["latentsync"]
# not the training SyncNet, nor the I3D/ViT/KonIQ models of the metrics of the paper
f.hf(repo, rev, "checkpoints", allow=["latentsync_unet.pt", "config.json", "whisper/tiny.pt", "auxiliary/2DFAN4-cd938726ad.zip",
                                      "auxiliary/s3fd-619a316812.pth", "auxiliary/vgg16-397923af.pth", "auxiliary/syncnet_v2.model",
                                      "auxiliary/sfd_face.pth"])
repo, rev = PINS["vae"]
f.hf_cache(repo, rev, allow=["config.json", "diffusion_pytorch_model.safetensors"])

# what face-alignment and torchvision look for in $TORCH_HOME/hub/checkpoints (their setup_env.sh links them the same way)
hub = os.path.join(f.W, "torch", "hub", "checkpoints")
os.makedirs(hub, exist_ok=True)
for name in ("2DFAN4-cd938726ad.zip", "s3fd-619a316812.pth", "vgg16-397923af.pth"):
    link = os.path.join(hub, name)
    if os.path.lexists(link):
        os.remove(link)
    os.symlink(os.path.join("..", "..", "..", "checkpoints", "auxiliary", name), link)

f.need("checkpoints/latentsync_unet.pt", "checkpoints/whisper/tiny.pt", "checkpoints/auxiliary/syncnet_v2.model",
       "torch/hub/checkpoints/s3fd-619a316812.pth", "torch/hub/checkpoints/2DFAN4-cd938726ad.zip")
f.finish("latentsync", PINS)
