# Design: fix-real-trial-findings

## D1. ComfyUI: the LTX in-place image-to-video

- `tables.go`:
  - add `ResizeImageMaskNode` and `ResizeImagesByLongerEdge` to `imagePassThrough`, and keep their size settings as notes of what differs, as for
    `ImageScale`;
  - add `LTXVImgToVideoInplace` to the video table: `{video: true, family: "ltx", first: "<its image input name>"}`, with the input name as the node
    declares it.
- **Golden test**: build `testdata/ltx_i2v_inplace.json` from the real workflow's API graph with the prompt text and file names replaced, and its
  golden output. The result must have one `Inputs` entry (the start picture), the LTX family, the prompt, and the models.
- **The prompt**: check that `POST /api/import/file` returns the translated scene's prompt (recipe import answer). If it does not, add it. Test with
  the new fixture.

## D2. Language: detect on windows with sound, then transcribe

In `internal/music/transcribe`, when `language` is empty:
1. **Windows.** Take the loudness envelope the server already computes, or measure the RMS of the 16 kHz wav in 0.5 s steps. Pick up to three
   30-second windows centred on the loudest stretches, at least 30 s apart, never in silence. A song shorter than 30 s gets one window, the whole
   file.
2. **Detection.** For each window, run `whisper-cli --detect-language` (`-dl`) on that slice (`ffmpeg -ss -t` into the temp folder), reading the
   language and its probability.
3. **Vote.** Choose the language with the highest summed probability. `language_confidence` is the winner's mean probability. If the windows
   disagree, `language_candidates` lists each language with its share.
4. **Transcription.** Run the full transcription with `-l <winner>`. `language_detected: true` as before.

With `language` given, nothing changes. The word timing (`words.go`) uses the same detection. The extra cost is three short runs of the detector,
a few seconds on the CPU, and the answer says so in `model` timing if it reports times.

## D3. Dashboard (request)

The request goes in `docs/requests/dashboards-lab-trial-findings.md`:
- `lyricsDiffer` is not shown for entries with `origin: "own"` (music page and gallery);
- the own-song and own-video dialogs, after "Transcribir" or "detect it", show "Idioma detectado: español (confianza alta)". With
  `language_confidence` < 0.6 or candidates present, they say "no está claro" and offer the candidates. The chosen language is the one sent as
  `vocal_language`.

Both languages, with real samples of the new answer fields.
