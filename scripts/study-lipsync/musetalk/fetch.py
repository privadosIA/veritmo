"""Fetches the weights of MuseTalk 1.5 and of the components it loads (about 4 GB), each at a pinned revision or with its checksum recorded."""
import os
import sys
import urllib.request

sys.path.insert(0, "/opt")
import fetchlib as f  # noqa: E402

PINS = {
    # https://huggingface.co/TMElyralab/MuseTalk (MIT, "any purpose, even commercially"; its NOTICE lists the components)
    "musetalk": ("TMElyralab/MuseTalk", "b32b9e5e6dcb70f4c9206ca35d094a6e9eec5975"),
    "vae": ("stabilityai/sd-vae-ft-mse", "31f26fdeee1355a5c34592e401dd41e45d25a493"),  # MIT
    "whisper": ("openai/whisper-tiny", "169d4a4341b33bc18d8881c4b69c2e104e1cc0af"),  # Apache-2.0
    "dwpose": ("yzd-v/DWPose", "1a7144101628d69ee7a3768d1ee3a094070dc388"),  # Apache-2.0
    # the face-parsing model is a Google Drive file (its README gives no other source): it cannot be pinned to a revision, so the first download
    # records its SHA-256 in the marker, and a later fetch (new pins) shows if it changed
    "face_parse_drive_id": "154JgKpzCPW82qINcVieuPH3fZ2e0P812",
    # the ResNet-18 of torchvision: the first eight hex digits of its SHA-256 are in its file name
    "resnet18": ("https://download.pytorch.org/models/resnet18-5c106cde.pth", "5c106cde"),
    # the S3FD face detector that its face_detection package (a copy of face-alignment) downloads from adrianbulat.com at run time: the same file
    # is in the LatentSync-1.5 repository at a pinned revision (its SHA-256 starts with the digits of its name, checked below)
    "s3fd": ("ByteDance/LatentSync-1.5", "32a20d29aead0498e3e885e90dbbe8027da1b61b", "619a316812"),
}

if f.is_done("musetalk", PINS):
    f.log("musetalk: already fetched with these pins")
    sys.exit(0)

repo, rev = PINS["musetalk"]
f.hf(repo, rev, "models", allow=["musetalkV15/*", "LICENSE.txt", "NOTICE"])
repo, rev = PINS["vae"]
f.hf(repo, rev, "models/sd-vae", allow=["config.json", "diffusion_pytorch_model.bin"])
repo, rev = PINS["whisper"]
f.hf(repo, rev, "models/whisper", allow=["config.json", "pytorch_model.bin", "preprocessor_config.json"])
repo, rev = PINS["dwpose"]
f.hf(repo, rev, "models/dwpose", allow=["dw-ll_ucoco_384.pth"])

os.makedirs(os.path.join(f.W, "models", "face-parse-bisent"), exist_ok=True)
extra = {}
face = os.path.join(f.W, "models", "face-parse-bisent", "79999_iter.pth")
if not os.path.exists(face):
    import gdown
    f.log("face-parse-bisent/79999_iter.pth from Google Drive")
    gdown.download(id=PINS["face_parse_drive_id"], output=face, quiet=False)
extra["face_parse_sha256"] = f.sha256("models/face-parse-bisent/79999_iter.pth")

url, prefix = PINS["resnet18"]
res = os.path.join(f.W, "models", "face-parse-bisent", "resnet18-5c106cde.pth")
if not os.path.exists(res):
    f.log(url)
    urllib.request.urlretrieve(url, res)
extra["resnet18_sha256"] = f.sha256("models/face-parse-bisent/resnet18-5c106cde.pth")
if not extra["resnet18_sha256"].startswith(prefix):
    os.remove(res)
    f.log(f"resnet18 does not match its published checksum prefix {prefix}: removed")
    sys.exit(1)

repo, rev, prefix = PINS["s3fd"]
tmp = f.hf(repo, rev, "torch/hub/_s3fd", allow=["auxiliary/s3fd-619a316812.pth"])
hub = os.path.join(f.W, "torch", "hub", "checkpoints")
os.makedirs(hub, exist_ok=True)
os.replace(os.path.join(tmp, "auxiliary", "s3fd-619a316812.pth"), os.path.join(hub, "s3fd-619a316812.pth"))
extra["s3fd_sha256"] = f.sha256("torch/hub/checkpoints/s3fd-619a316812.pth")
if not extra["s3fd_sha256"].startswith(prefix):
    os.remove(os.path.join(hub, "s3fd-619a316812.pth"))
    f.log(f"s3fd does not match its checksum prefix {prefix}: removed")
    sys.exit(1)

f.need("torch/hub/checkpoints/s3fd-619a316812.pth", "models/musetalkV15/unet.pth", "models/musetalkV15/musetalk.json", "models/sd-vae/diffusion_pytorch_model.bin",
       "models/whisper/pytorch_model.bin", "models/dwpose/dw-ll_ucoco_384.pth", "models/face-parse-bisent/79999_iter.pth")
f.finish("musetalk", PINS, extra)
