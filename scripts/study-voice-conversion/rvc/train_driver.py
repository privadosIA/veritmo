"""Trains one RVC v2 voice (single speaker, with pitch) from a folder of recordings, running the steps the reference WebUI runs for its "train" button,
one by one, with the same scripts and arguments (read in webui.py `run_preprocess_dataset`, `run_extract_f0_feature` and `run_train_model`, 2026-12-20):

  1. train/preprocess.py            cut the recordings into 3.7 s pieces at the sample rate
  2. train/dataset/extract_f0.py    RMVPE pitch of every piece
  3. train/dataset/extract_hubert_feature.py   HuBERT features of every piece
  4. the filelist and the config    (what the WebUI writes before it starts the training)
  5. train/train.py                 the training; `-sw 1` saves the small voice model into assets/weights at each save
  6. train/train_index.py           the retrieval index of the features

They run as modules (`python -m train.preprocess`): run as plain scripts, `train/train.py` shadows the `train` package (circular import,
found on the first run, 2026-12-20). Each step is timed and the times are printed at the end as one JSON line (the study's numbers). Nothing is shuffled by seed except the filelist.
"""
import argparse
import json
import os
import random
import subprocess
import sys
import time
import zipfile

ap = argparse.ArgumentParser()
ap.add_argument("--dataset", required=True, help="folder of the recordings (mounted read-only)")
ap.add_argument("--name", required=True)
ap.add_argument("--epochs", type=int, default=200)
ap.add_argument("--save-every", type=int, default=50)
ap.add_argument("--batch", type=int, default=6)
ap.add_argument("--sr", default="40k", choices=["32k", "40k", "48k"])
ap.add_argument("--seed", type=int, default=None)
a = ap.parse_args()

ROOT = "/opt/RVC"
SR = {"32k": 32000, "40k": 40000, "48k": 48000}[a.sr]
exp = os.path.join(ROOT, "logs", a.name)
os.makedirs(exp, exist_ok=True)
py = sys.executable
times = {}


def step(label, cmd, env=None):
    print(f"[rvc-train] {label}: {' '.join(cmd)}", flush=True)
    t = time.time()
    subprocess.run(cmd, cwd=ROOT, check=True, env=env)
    times[label] = round(time.time() - t, 1)


# the files the training reads for silence (the WebUI keeps them in logs/mute, from mute.zip)
mute = os.path.join(ROOT, "logs", "mute")
if not os.path.isdir(mute):
    with zipfile.ZipFile("/weights/assets/mute.zip") as z:
        z.extractall(os.path.join(ROOT, "logs"))
if not os.path.isdir(mute):
    sys.exit("[rvc-train] mute.zip did not give logs/mute: the layout changed, read webui.py")

step("preprocess", [py, "-m", "train.preprocess", a.dataset, str(SR), "4", exp, "False", "3.7"])
step("f0", [py, "-m", "train.dataset.extract_f0", "cuda", "1", "0", "0", exp, "True"])
step("features", [py, "-m", "train.dataset.extract_hubert_feature", "cuda", "1", "0", "0", exp, "v2", "True"])

gt = os.path.join(exp, "0_gt_wavs")
feat = os.path.join(exp, "3_feature768")
f0 = os.path.join(exp, "2a_f0")
f0nsf = os.path.join(exp, "2b-f0nsf")
names = {n.split(".")[0] for n in os.listdir(gt)} & {n.split(".")[0] for n in os.listdir(feat)} \
    & {n.split(".")[0] for n in os.listdir(f0)} & {n.split(".")[0] for n in os.listdir(f0nsf)}
if not names:
    sys.exit("[rvc-train] no usable pieces: the recordings were too short or silent")
lines = [f"{gt}/{n}.wav|{feat}/{n}.npy|{f0}/{n}.wav.npy|{f0nsf}/{n}.wav.npy|0" for n in sorted(names)]
mutel = (f"{ROOT}/logs/mute/0_gt_wavs/mute{a.sr}.wav|{ROOT}/logs/mute/3_feature768/mute.npy|"
         f"{ROOT}/logs/mute/2a_f0/mute.wav.npy|{ROOT}/logs/mute/2b-f0nsf/mute.wav.npy|0")
lines += [mutel, mutel]
random.Random(a.seed).shuffle(lines)
with open(os.path.join(exp, "filelist.txt"), "w", encoding="utf8") as fh:
    fh.write("\n".join(lines))
with open(os.path.join(ROOT, "configs", "v1" if a.sr == "40k" else "v2", f"{a.sr}.json"), encoding="utf8") as fh:
    cfg = json.load(fh)
cfg.pop("speaker_info", None)
with open(os.path.join(exp, "config.json"), "w", encoding="utf8") as fh:
    json.dump(cfg, fh, ensure_ascii=False, indent=4, sort_keys=True)
print(f"[rvc-train] {len(names)} pieces", flush=True)

step("train", [py, "-m", "train.train", "-e", a.name, "-sr", a.sr, "-f0", "1", "-bs", str(a.batch), "-g", "0", "-te", str(a.epochs),
               "-se", str(a.save_every), "-pg", f"assets/pretrained_v2/f0G{a.sr}.pth", "-pd", f"assets/pretrained_v2/f0D{a.sr}.pth",
               "-l", "1", "-c", "0", "-sw", "1", "-v", "v2"], env={**os.environ, "RVC_CUDA_GRAPH": "0"})
step("index", [py, "-m", "train.train_index", a.name, "v2", os.path.join(ROOT, "assets", "indices"), "4", "single"])
print(json.dumps({"name": a.name, "pieces": len(names), "epochs": a.epochs, "batch": a.batch, "sr": a.sr, "seconds": times}), flush=True)
