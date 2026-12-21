# Tasks: add-chatbox-voices

Commit messages in Spanish. Implement and archive in separate commits. **(owner)** marks the owner's tasks. A dashboards-lab session exists: told by `SendMessage` and a file in `docs/requests/`. Run the tests of the packages touched only, in both editions.

## 1. The service

- [x] 1.1 `ServiceSpec` for Chatbox, the library folder, the admin token in `keys.json`; the engines in the environment report; the processor as a fallback. Verify: tests with a fake `chatbox-service` (started only from the Environment screen, runs on the processor with no card, the token is never in the report or the log).
- [x] 1.2 `scripts/get-services.sh --only chatbox` publishes it (cuda/cpu) from `VERITMO_CHATBOX_SRC` or the folder next to the repository (the optional tier of `install.sh` is left out of this version). Verify: `bash -n`, `scripts/test/get_services_test.sh`, `scripts/check-docs.sh`.

## 2. The library

- [x] 2.1 `GET/PUT/DELETE /api/voices/chatbox`: ffmpeg conversion to WAV, length 3–30 s, consent, id pattern, seed, no clip ever returned. Verify: route tests against the fake service (every refusal of the spec and the happy path).
- [x] 2.2 `openapi.yaml` and `docs/http-api.md` for the routes. Verify: the OpenAPI test, `scripts/check-docs.sh`.

## 3. Speaking

- [x] 3.1 a `chatbox.Router` runner wrapper chosen by the voice name, the Chatbox client (retry on `429`, `atempo` for speed, the seed), `config` accepting `chatbox:<id>[@engine]`, `Preflight` of the run. Verify: unit tests of the client against a fake server, of the name parser, of the cache hash (the engine and the seed change it), and a pipeline test with a scene narrated by a Chatbox voice (second run uses the cache) and a project that mixes a Chatbox line and a Piper line in one scene (the assembly gets one sample rate).
- [x] 3.2 `POST /api/tts/preview` with Chatbox voices. Verify: route tests (the limit, a missing voice `404`, a stopped service is answered `503` and never started, models missing `503`).
- [x] 3.3 The story: `offered` with the library, `PUT` accepting the voices, measuring with the engine, `Assign` never choosing them, `CheckVoices`. Verify: tests in `internal/story` and `music` (mixed voices, a voice not in the library `422`, the cut changes and drops only the affected prompts); the package of a story with a Chatbox voice carries the name and not the clip.
- [x] 3.4 Docs EN/ES (`docs/STORY_TO_FILM.md`/`.es.md`, a new `docs/CHATBOX_VOICES.md`/`.es.md`, README capability table), CHANGELOG EN/ES. Verify: `scripts/check-docs.sh`.

Commit: `Voces: Chatbox (Chatterbox y Qwen3-TTS) como opción junto a Piper, con voces de referencia y consentimiento`

## 4. Close

- [x] 4.1 Request to `dashboards-lab` (`docs/requests/dashboards-lab-chatbox-voices.md`): the library screen (upload with the consent checkbox and its wording, list, delete, listen), the engine and voice on each member in the voices step, the state of the service; also by `SendMessage`.
- [x] 4.2 `go build`/`vet` in both editions, the tests of the touched packages, `openspec validate add-chatbox-voices`; publish the service (`get-services.sh`), fetch the models of both engines with the owner's go-ahead (3.3 GB + 4.4 GB), restart the real server (no active runs).
  Done 2026-12-18: build and vet in both editions and the full suites of both (see `add-usage-costs` 4.1 for the figures); `openspec validate` ok. The service was published with `VERITMO_CHATBOX_SRC=../chatbox bash scripts/get-services.sh --only chatbox` (CUDA, `bin/services/chatbox`, 2.1 GB); the models were fetched with the owner's go-ahead (`fetch_models.sh --set multilingual-v2`, 3.1 GB, and `fetch_qwen3.sh --variants fp16`, 4.1 GB, each file checked by size and SHA-256), and the real server was restarted with no active runs: `GET /api/voices/chatbox` lists both engines as installed and the service as `not_running`. **Not tried: starting the service** (it is the person's to start from the Environment screen, it takes the card) **and speaking with it**; that is 4.3.
- [ ] 4.3 **(owner)** Record or choose real reference clips (his own voice or one whose owner agreed), upload them from the front, listen to Chatterbox and Qwen3 against Piper with the lines of a story, and say whether the option stays.

Archive in its own commit after 4.3.
