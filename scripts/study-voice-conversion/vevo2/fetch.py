"""Fetches the Vevo2 weights (about 11 GB, CC BY-NC-ND 4.0: for this study only, on the person's own machine) and the Whisper medium checkpoint
that its content-style tokenizer reads. Pinned: the Hugging Face commit; Whisper's file is recorded by SHA-256 (the `openai-whisper` package checks it)."""
import os
import sys

sys.path.insert(0, "/opt")
import fetchlib as f  # noqa: E402

PINS = {
    # https://huggingface.co/RMSnow/Vevo2 (tag cc-by-nc-nd-4.0), latest commit on 2026-12-20
    "vevo2": ("RMSnow/Vevo2", "2674843cbaa50aa89ee7ccaf5bb15d6ccf46c6c8"),
    "whisper": "medium",  # openai-whisper (MIT); the package downloads it from OpenAI's host and verifies its SHA-256
}

if f.is_done("vevo2", PINS):
    f.log("vevo2: already fetched with these pins")
    sys.exit(0)

repo, rev = PINS["vevo2"]
f.hf(repo, rev, "Vevo2")
os.environ["XDG_CACHE_HOME"] = os.path.join(f.W, "cache")
import whisper  # noqa: E402

whisper.load_model(PINS["whisper"], device="cpu")
f.finish("vevo2", PINS)
