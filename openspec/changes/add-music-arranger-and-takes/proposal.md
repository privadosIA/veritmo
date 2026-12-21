# Proposal: add-music-arranger-and-takes

## Why

This is phase 2 of `docs/MUSIC_STUDIO_PLAN.md`, after the engines (`add-cpp-music-engines`): what a music studio needs that Veritmo can do with the engines it has. Today a song is made whole and
redone whole.

- **No arranger.** Nothing adds a part to an existing song (drums, bass, strings) or completes a sketch. ACE-Step 1.5 has these as the "lego" and
  "complete" tasks next to cover, repaint and extract. Veritmo only exposes the last three.
- **No way to keep the best take.** The variants of a track are kept side by side, with nothing to mark the best one and drop the rest.
- **Mixes have levels but no sound.** A mix has gain, fades and trims, but no equaliser, compressor, reverb or pan per clip, and it is exported only
  as one file.

## What changes

- **Add a part**: a track with `task: add`, a `source` (a song of the project, a mix, or a source file) and `part` (`drums`, `bass`, `guitar`,
  `keyboard`, `strings`, `brass`, `woodwinds`, `synth`, `percussion`, `vocals`, `backing_vocals`, `fx`). It makes only that part, at the source's
  length, tempo and key, as a new track ready to lay over the source in a mix. Variants give several takes of the part.
- **Complete**: `task: complete` with a `source` and the parts to add (`parts: [...]`) makes the whole arrangement around a sketch (for instance a voice
  and a guitar) and keeps the sketch.
- **Both depend on acestep.cpp**:
  - task 1.1 checks whether it accepts these task types (`lego` and `complete`) and which part names;
  - if it does not, the arranger leaves this change for a change of its own (`add-music-arranger`), with a note of what is missing and the upstream
    request, and this one goes on with takes, effects and stems. The move is written down when this change is archived.
- **Choose the best take**:
  - `best` on a track names its best variant, and lists, the library and mixes take it by default;
  - `POST .../songs/{track}/keep/{variant}` keeps that take and deletes the others, after a confirmation the client must send. The kept take keeps its
    number and file; mix clips that pointed at a deleted take are moved to it, and the answer lists the mixes touched.
- **Effects per clip in a mix**:
  - `eq` (low, mid and high gain in dB, with the mid frequency);
  - `compressor` (threshold, ratio, attack, release, makeup);
  - `reverb` (amount, size), a generated impulse response (decaying noise by size) applied with ffmpeg's `afir`, with no file shipped; if it does not
    sound right, it is called `echo` in the API and the dashboard instead;
  - `pan` (−1 to 1);
  - `highpass` and `lowpass`.

  They are rendered with ffmpeg filters in a fixed order and cached by content like the rest of the mix.
- **Stems export**: a mix can be exported as one WAV per clip, with its effects and its place in time, in a zip. That is enough to finish the song
  in another program.
- **Dashboard**: a request to `dashboards-lab`:
  - "Añadir una parte" on a song, with the part and the takes;
  - A/B comparison of takes at the same position, star the best, keep it;
  - an effects panel per clip of a mix;
  - "Exportar pistas".

## Out of scope

- New engines (phase 1 of the plan, `add-cpp-music-engines`), notes (phase 3), and the multitrack editor in the dashboard (phase 5).
- Effects on the master beyond what exists (gain, loudness target).
- Exporting a project file for another program (Reaper, DAWproject): stems first.

## Parity criterion

A mix without effects renders byte for byte as before, with the same cache keys. A track without `best` behaves as before.
