# Tasks: fix-real-trial-findings

**When**: now, before the publication (they are faults found in the trials). Commit messages in Spanish. **(owner)** marks the owner's tasks.

## 1. ComfyUI

- [x] 1.1 `ResizeImageMaskNode`, `ResizeImagesByLongerEdge` in `imagePassThrough`; `LTXVImgToVideoInplace` in the video table (D1). Verify: the new
  golden `ltx_i2v_inplace` (one input, LTX, prompt, models); the other goldens unchanged.
- [x] 1.2 The prompt in the answer of `POST /api/import/file` (D1). Verify: a route test with the new fixture.

(Done 2026-12-12. The golden is built after the real workflow, not from it: its API graph is not in the repository, so the fixture `ltx_i2v_inplace.json` is the nodes it names with invented prompt and file names; the owner's PNG is tried in 3.2. The prompt already reached the answer: the route test only had to prove it.)

Commit: `ComfyUI: el flujo de LTX 2.3 de imagen a vídeo que prepara su imagen pide la imagen de entrada y trae su prompt`

## 2. Language

- [x] 2.1 Detection on windows with sound, vote and transcription in the winner (D2), in `Run` and in the word timing; `language_confidence` and
  `language_candidates` in the answers; openapi and docs. Verify: tests with a fake `whisper-cli` (windows chosen away from silence, vote, short song,
  language given = no detection); one real check on the server with a song with an instrumental intro.

(Done 2026-12-12. Also in `runner.FakeRunner`: `ScriptedResult.Stderr` goes into a `WithStderr` buffer, as the real runner does, since whisper-cli says the detected language on stderr. Checked with the real whisper-cli on a Spanish voice behind a 45 s intro: its own detection said English at 0.39, the windows said Spanish at 0.999 and the text came out right; the owner's song is tried in 3.2.)

Commit: `El idioma de una canción se detecta donde está la voz, en varias ventanas, y la respuesta dice con qué confianza`

## 3. Dashboard and close

- [x] 3.1 Request to `dashboards-lab` (`docs/requests/dashboards-lab-trial-findings.md`, D3) with real samples.
- [ ] 3.2 **(owner)** Open the LTX workflow PNG again (it asks for the picture), and transcribe your Spanish song with "detect it".
- [ ] 3.3 `go build ./...`, `go vet ./...`, the full `go test ./...` in both editions with exit codes checked; `openspec validate
  fix-real-trial-findings`. Archive in its own commit after 3.2.
