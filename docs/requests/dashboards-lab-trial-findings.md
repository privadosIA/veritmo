# Request for dashboards-lab: what the owner's trials found in own songs and own videos

From veritmo, 2026-12-12 (change `fix-real-trial-findings`). Two of the faults were in the dashboard, one in the server (done). Contract: `openapi.yaml`
(`POST /api/projects/{id}/transcribe`), `docs/http-api.md`, `docs/MUSIC_MODE.md` ("The language").

## 1. "The model changed your lyrics" on a song nobody sang

For an own song (`origin: "own"`) the library and the song lists carry `lyrics_requested` and no `lyrics_sung`: no model sang it. The comparison
`lyricsDiffer` then says the model changed the lyrics. **Do not show it when `origin` is `"own"`**, in the music page and in the gallery.

## 2. The detected language, with how sure it is

`POST /api/projects/{id}/transcribe` (the "Transcribir" / "detect it" of the own-song and own-video dialogs) used to ask Whisper to detect the language
from the first 30 seconds of the file; a song with a long intro came out in English. The server now detects it on up to three 30-second windows where
there is sound and votes. The answer has two new fields (absent when `language` was sent):

- `language_confidence`: 0 to 1, the mean probability of the winning language over the windows that chose it.
- `language_candidates`: only when the windows disagreed; every language detected with its `share` of the probability, most likely first.

Real answer (a Spanish voice behind a 45-second instrumental intro; Whisper's own detection on the same file said English at 0.39):

```json
{"language": "es", "language_detected": true, "language_confidence": 0.999,
 "text": "Gracias.\nCamino por la calle bajo la lluvia y no hay nadie que me espere en esta ciudad.\n…", "segments": [ … ], "dropped": 0, "model": "ggml-large-v3-turbo-q5_0.bin"}
```

The shape when the windows disagree (from the contract and its tests; not yet seen in a real answer):

```json
{"language": "es", "language_detected": true, "language_confidence": 0.75,
 "language_candidates": [{"language": "es", "share": 0.682}, {"language": "en", "share": 0.318}], …}
```

What the dialogs should do, after "Transcribir" or "detect it":

- Say it in words: "Idioma detectado: español (confianza alta)".
- With `language_confidence` under 0.6, or `language_candidates` present, say "no está claro" and offer the candidates (and the free choice) before the
  lyrics are used.
- The language the person ends up with is the one sent as `vocal_language` (own song, own video) or as `language` (a new transcription).

The word timing of a piece, of an own song and of an own video detects the language the same way when none is given; when it is not sure, the piece's
`words_note` says so ("the language was detected as "es" with a confidence of 0.70 … give the song's vocal language"). Show that note where the other
`words_note`s are shown.

## Nothing else changes in the contract the dashboards use.
