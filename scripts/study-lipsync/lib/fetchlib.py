"""Shared by the fetch.py of every image of the lip-sync study.

The weights are NOT in the images and NOT in the repository: `run.sh` starts the image with `fetch` the first time (or when a pin below changes)
and the weights land in the folder mounted at /weights (LIPSYNC_WEIGHTS on the host). Every download names a revision (a commit of the
Hugging Face repository); nothing is fetched from "main". After the fetch the models run with no network.
"""
import hashlib
import json
import os
import sys

os.environ.setdefault("HF_HUB_DISABLE_TELEMETRY", "1")
from huggingface_hub import snapshot_download  # noqa: E402

W = os.environ.get("WEIGHTS", "/weights")


def log(msg):
    print(f"[fetch] {msg}", flush=True)


def marker_path(name):
    return os.path.join(W, f".fetched-{name}.json")


def is_done(name, pins):
    """True when the weights of `name` were fetched with exactly these pins."""
    try:
        with open(marker_path(name)) as f:
            return json.load(f).get("pins") == pins
    except (OSError, ValueError):
        return False


def finish(name, pins, extra=None):
    with open(marker_path(name), "w") as f:
        json.dump({"pins": pins, "extra": extra or {}}, f, indent=2, sort_keys=True)
    log(f"done: {name}")


def hf(repo, revision, local_dir, allow=None, ignore=None):
    """Download `repo` at `revision` into W/local_dir (only the files that match `allow`, never those of `ignore`)."""
    target = os.path.join(W, local_dir)
    log(f"{repo}@{revision[:10]} -> {target}")
    snapshot_download(repo_id=repo, revision=revision, local_dir=target, allow_patterns=allow, ignore_patterns=ignore)
    return target


def hf_cache(repo, revision, allow=None):
    """Download into the Hugging Face cache under W/hf, as code that calls from_pretrained("owner/name") expects it, and make `main` point at
    the pinned revision so that the offline lookup finds it."""
    cache = os.path.join(W, "hf")
    log(f"{repo}@{revision[:10]} -> cache {cache}")
    snapshot_download(repo_id=repo, revision=revision, cache_dir=cache, allow_patterns=allow)
    refs = os.path.join(cache, "models--" + repo.replace("/", "--"), "refs")
    os.makedirs(refs, exist_ok=True)
    with open(os.path.join(refs, "main"), "w") as f:
        f.write(revision)


def need(*paths):
    """Every path must exist (a file of size > 0, or a folder): a fetch that left holes is a failed fetch."""
    missing = [p for p in paths if not os.path.exists(os.path.join(W, p)) or (os.path.isfile(os.path.join(W, p)) and os.path.getsize(os.path.join(W, p)) == 0)]
    if missing:
        log("missing after the download: " + ", ".join(missing))
        sys.exit(1)


def sha256(path):
    h = hashlib.sha256()
    with open(os.path.join(W, path), "rb") as f:
        for block in iter(lambda: f.read(1 << 20), b""):
            h.update(block)
    return h.hexdigest()
