# Proposal: fix-real-trial-findings

## Why

The owner's trials on the server (2026-12-12, notes in the tasks of `embed-generation-recipe` 2b.3 and `add-own-song` 3.2) found three faults.

1. **An LTX 2.3 image-to-video workflow asks for no input picture.** Opening a PNG made from the real workflow `ai-on-the-lot-2026-ltx-2-3-i2v`
   (46 nodes) lists the models and what will differ, but `comfyimport.Translate` returns no `Inputs`. The graph prepares the picture with
   `ResizeImageMaskNode` and `ResizeImagesByLongerEdge`, which are not in `imagePassThrough`. The node that uses the picture,
   `LTXVImgToVideoInplace`, is not in the table (only `LTXVImgToVideo` is), so it is reported as "not translated" and the picture is never looked for.
   It is also unchecked whether the clip's prompt reaches the answer of `POST /api/import/file`.
2. **An own song says "The model changed your lyrics".** The dashboard shows it when `lyrics_requested` differs from `lyrics_sung`. An own song has
   the first and not the second, since no model sang it.
3. **"Detect it" chose English for a Spanish voice.** `whisper-cli -l auto` detects from the first 30 seconds. Those are often an intro, music, or a
   voice under the music, and the chosen language then holds for the whole file. With Spanish picked the text was better.

## What changes

- **ComfyUI**:
  - `ResizeImageMaskNode` and `ResizeImagesByLongerEdge` join the picture-preparing nodes;
  - `LTXVImgToVideoInplace` is translated as LTX image-to-video with its picture as the first frame, like `LTXVImgToVideo`;
  - a golden test is built from that workflow's API graph (anonymised);
  - the import answer carries the clip's prompt, checked by a test.
- **Language detection**: without `language`, the server detects it first on up to three 30-second windows where there is sound (chosen from the
  loudness envelope, skipping silence), votes, and transcribes the whole file in the winner. The answer adds `language_confidence`, and
  `language_candidates` when the windows disagree. The same applies to the word timing (`transcribe` of a piece, own songs, own videos).
- **Own songs in the dashboard**: request to `dashboards-lab`:
  - no "the model changed your lyrics" for `origin: "own"`, in the music page and the gallery;
  - the own-song and own-video dialogs show the detected language with its confidence and let the person change it before the lyrics are used;
  - a low confidence is said in words.

## Out of scope

- A bigger Whisper model by default. The words that were still wrong with Spanish picked are a model quality matter; the model is already chosen in
  Settings.
- Other ComfyUI nodes not seen in a real workflow.

## Parity criterion

- The other goldens of `comfyimport` are unchanged.
- A transcription with `language` given is unchanged: no detection step runs.
