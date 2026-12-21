# Tasks: add-sing-with-own-voice

**When**: after `add-song-parts` (its `vocals` part, takes, current take and parts mix are used here). Commit messages in Spanish, one commit per group; the
artifacts, the code and the docs in English. **(owner)** marks the owner's tasks. Tests use the fake engine and the fake service, never a real model, a real
voice or the real system, and name nothing private (the repository is public): no recording of anyone's voice, no private host, path or name is committed.

**Parked (owner, 2026-12-20)**: the owner does not plan to use his own voice for now, so the change is left open as an option for the future. Done: 1.1 (licences),
1.2 (harness) and 1.3 (inputs), plus a technical test of the three engines with stand-in voices (study part 4.0: they build and run on the RTX 4070). Not done: 1.4 and 1.5 (the real
measures need a recording of the person's own voice, which does not exist), 1.6, group 2 and everything after the gate. To resume: someone who wants it records a clean voice
(about 20 s speaking, and about 10 minutes of a cappella singing for RVC) and consents to its use; then run 1.4 and 1.5 with `scripts/study-voice-conversion/`. Never use another
person's voice taken from the internet. The study weights (`~/.cache/veritmo-voice-study`) and images (`veritmo-study/voice-*`) can be removed and rebuilt by the harness.

**Gate**: groups 1 and 2 are the study. **Groups 3 to 9 do not start until task 2.6 (owner) is done**, and each of them is done only for the engines the owner
said *port*, *container only* or *reduced scope* for. A *stop* for both engines closes the change after group 2 with the study as its result.

## 1. The study harness (D1, D2)

- [x] 1.1 Licence tables for Vevo2 and RVC in `docs/VOICE_CONVERSION_STUDY.md` (and the files for `docs/MODEL_LICENCES.md` once the gate says go): every file each engine
  needs at inference, its source, revision, licence as the source states it, the date read, and what it means for Veritmo; the code each imports; YingMusic-SVC and
  Seed-VC (settle whether YingMusic-SVC's code is MIT or GPL-derived, as the watchlist and the owner differ). Verify: no row says "assumed"; a file whose licence is not
  found says "not found" and is listed in the open points; every URL was opened on the date written.
- [x] 1.2 `scripts/study-voice-conversion/`: one Dockerfile per engine (Vevo2, RVC inference, RVC training, YingMusic-SVC for comparison only), each with a pinned commit
  and weights revision, CUDA 12.8 so the 16 GB card runs, no weights in the image and no code of a GPL project copied into the repository (the harness fetches it at build
  time); `run.sh` per engine taking `--vocals`, `--voice`, `--out`; `measure.sh` sampling time, peak VRAM and RAM as the benchmark does; a README with the licences read.
  Verify: `shellcheck` clean, a dry run of each `run.sh` prints its command, and the repository has no model file, no recording and no output audio.
- [x] 1.3 The inputs, made with Veritmo: a Spanish-sung song split into parts so its `vocals` part is the input (and a second with a held note and fast syllables), the
  vocals part as the product would give it; the owner's recording and the RVC training material stay in a folder outside the repository given as an argument. Verify: the
  inputs are listed in the document by name and length only, in a deploy folder, not in the repository.
- [ ] 1.4 **Vevo2 measured** on the 12 GB card (and the 16 GB one for what does not fit): the flow-matching-only conversion script of the reference code on the extracted
  vocals with a 10 to 30 s reference, the autoregressive plus flow-matching script for comparison of scope, in the precisions it allows; time per minute of vocals, first-use
  load, peak VRAM and RAM, and whether Spanish pronunciation and pitch survive (measured by ear first, then by the F0 correlation and a spectral distance against the input).
  Verify: the figures and the commands are in the document, the outputs in the deploy folder.
- [ ] 1.5 **RVC measured**: inference on the same vocals with a voice trained on the owner, with the reference code and then through ONNX Runtime where the pieces export
  (the gate needs both numbers); training from the owner's singing (minutes needed, time on the 4070, peak VRAM, epochs that stop improving, what the dataset preparation
  needs) outside the product; and what a .NET training port would cost. Verify: the figures are in the document with the machine and the date.
- [ ] 1.6 **Port estimates** (D7): per engine, a table of modules with parameters, operations, what `musicgen-core` or TorchSharp already has, risks, the weight-loading plan
  (Vevo2 loads the original files), the parity plan and an effort estimate comparable to the HeartMuLa and DiffRhythm2 ports. Verify: each module of the reference
  inference code is in the table (checked against its import graph) and each risk has a mitigation or says it has none.

## 2. The comparison and the gate (D1)

- [ ] 2.1 The listening folder in a deploy folder: the same Spanish vocals converted by Vevo2, RVC and YingMusic-SVC (original code, outside the product), files named
  blindly with the key kept apart. Verify: the folder has the original and three converted files per input and a table to fill in; the key is not next to the files.
- [ ] 2.2 **(owner)** Listen and fill the table (timbre likeness, pronunciation, pitch, artefacts, 1 to 5) and say what the Spanish sounds like. Verify: the table in the
  document has the verdict of the owner.
- [ ] 2.3 Write the conclusions: per engine, what it can do with this hardware, the time and memory table (the base of the estimate in D9), the licence consequence in one
  paragraph each, and a recommendation among *port*, *container only*, *reduced scope* and *stop*. Verify: the document ends with a table engine by decision and the reason.
- [ ] 2.4 Commit the study (document, harness, no media) and, if the study changes the design (a reduced scope, ONNX for RVC, a different route shape), update `design.md`
  and the spec with `openspec-update-change`. Verify: `openspec validate add-sing-with-own-voice` is valid and the design says what the study decided.
- [ ] 2.5 Answer the two open questions of the design (a recording per project or a library of voices; what a package carries) from the study and the owner. Verify: the design
  has no open question left.
- [ ] 2.6 **(owner) Gate**: read the study and say, per engine, *port*, *container only*, *reduced scope* or *stop*. Verify: the decision is written in the study and here.

Commit: `Voz propia: estudio de Vevo2 y RVC`

## 3. The licence and the catalog (D2, D6)

- [ ] 3.1 `internal/platform/licence`: the terms of Vevo2 (`vevo2-cc-by-nc-nd`, `commercial: no`, version, link, one-line summary, the one notice constant) and of RVC as the
  study reads them; catalog entries for the files of each engine with their licence, the Vevo2 ones gated (`accept_licence`) and left out of "all" and of every preselection.
  Verify: tests like the H3 ones (`licence_gate_test`): download refused without acceptance with the terms in the answer, accepted records the version and the client's label,
  the setup and the unattended setup leave it out, and nothing chooses it for the person.
- [ ] 3.2 The weights are never packaged or converted: a check in the component and release builds fails if a Vevo2 weight file name or hash is inside an archive, an image or a
  release; the service reads the downloaded files and writes no converted copy. Verify: tests of the check on a fake archive with and without such a file, and a test that the
  service's loader refuses a path it did not download to.
- [ ] 3.3 `docs/MODEL_LICENCES.md`: the Vevo2 and RVC sections from the study's tables (each file, each source and date; "not found" blocks the file) and the paragraph that a voice
  model made from the person's own voice is theirs. Verify: `scripts/check-docs.sh` and a test that every catalog entry of the engines appears in the document.

Commit: `Voz propia: licencias y catálogo de Vevo2 y RVC`

## 4. The engines as services (D3, D7)

*One group of tasks per engine that the gate approved; the content below is for each (`vevo2`, `rvc`).*

- [ ] 4.1 The port repository (`vevo2`, `rvc`) as the study's module table says, on `musicgen-core`, loading the original weight files (RVC: or ONNX Runtime, as the gate
  decided), with parity tests against reference tensors recorded once from the Python code at fixed inputs (the tensors, not the weights, are in the tests; no real voice).
  Verify: each module's parity test passes with the tolerance the study chose, `dotnet build` has 0 warnings, and the end-to-end audio check against the reference (F0
  correlation and spectral distance on the same input) meets the threshold written in the study.
- [ ] 4.2 The service (`/health`, `/convert`) in the port: one request at a time with a `429 busy` queue as Chatbox's, the card picked by the free-memory rule, half precision
  where the study measured no harm, models loaded on first use and released when idle. Verify: service tests with a tiny fake model for the HTTP behaviour (busy, missing files
  `503` with the names, a bad voice `422`), and a real run on the 12 GB card recorded in the study's table.
- [ ] 4.3 Bring it into `dotnet/` as the other ports: the copy without `.git`, the revision in `dotnet/REVISIONS.txt`, the credit in `dotnet/THIRD_PARTY.md` with the licence texts
  in `dotnet/licenses/`, an entry in `scripts/get-services.sh` and the CUDA runtime bundling, `docs/COMPONENTS.md` and `docs/REPOSITORIES.md`. Verify: `diff -r` shows only the
  excludes, `bash scripts/get-services.sh --only <engine>` leaves the service that starts with an empty `PATH`, and the component simulacro does not include any weight.
- [ ] 4.4 The container option (D3): an image with the reference code at the pinned revision and no weights, the same contract as the port, selected by a setting per engine,
  started and stopped from the Environment screen as HeartMuLa's. Verify: a test with a fake container host that the server picks the engine the setting names, says so when it is
  missing and never falls back; and the image builds without any weight in it (`docker history` lists none).

Commit: `Voz propia: servicios de Vevo2 y RVC` (one per engine)

## 5. The server (D4, D5, D9)

- [ ] 5.1 The client (`internal/music/voiceconv`) and the engines' registration in `containers.go` (start, stop, status, weights folder, availability and its reason), the
  `voices` folder (names only, never returned, left out of packages) and the setting port or container per engine. Verify: unit tests against an `httptest` server (answer, `409`, `422`
  with the message, `503` with the missing files), tests of the folder listing and of the package export carrying the name only, and the Environment card listing what is missing by name.
- [ ] 5.2 The config: the `voice` task of a track with `Engine`, `Reference` or `Voice`, `Seed`, the source take, the confirmation fields and `voice_converted` on the take, with
  validation (only a `vocals` part, a recording of the sources or a voice of the folder, an engine that exists) and the cache key (source hash, voice hash, engine and version, seed).
  Verify: config tests for each refusal with the field named; a definition without them marshals to the same text as before.
- [ ] 5.3 The pipeline step: reads the current `vocals` take, converts through the client, writes the take with its manifest entry, keeps the old take, reuses a cached one, and
  fails the run with the engine's reason (a warning is not enough here: the person asked for it). Verify: pipeline tests with the fake service (a take is made, the old take stays, the
  same request reuses it, a stopped service fails with the reason, the confirmation is recorded with its time and client).
- [ ] 5.4 The route `POST .../parts/vocals/voice` and the extra fields of `GET .../parts` (the engines with their terms, what voice each takes, availability and why, the Vevo2 notice,
  the estimated time) with the order of checks of D4 and the answers of the spec. Verify: handler tests for every scenario of `own-voice-singing` (not the vocals part, no part, no engine,
  an engine not installed, the wrong voice kind, a recording of 6 s and of 45 s, a path as the name, `voice_confirmed` as `"true"`, `1`, `false` and missing, a repeated request, the notice
  present for Vevo2 and absent for RVC) and a registration test that `.../parts/vocals/voice` does not clash with `.../parts/{part}/change` or the delete route.
- [ ] 5.5 The time estimate (D9) from the study's measures per engine and card, in the `202`, and the plain message on a small card or on CPU. Verify: tests with a table of cards
  and lengths, and that nothing is refused for being slow.

Commit: `Voz propia: acción sobre las voces de una canción`

## 6. The contract and the documentation

- [ ] 6.1 `internal/server/openapi.yaml`: the route, its fields, the engines list of `GET .../parts`, the take's marks and every answer, with the Vevo2 notice text. Verify: the contract
  test passes and a test finds the notice in the contract, in `docs/MUSIC_MODE.md` and `.es.md`, and in the request for the dashboards.
- [ ] 6.2 `docs/MUSIC_MODE.md` and `.es.md` (what it does, the two engines and their licences, consent, how to bring an RVC model, what is regenerated, the limits), `docs/http-api.md`, the
  `CHANGELOG` in both languages, the README links, and `docs/requests/music-dashboard-own-voice.md` (the engine chooser with the licence beside each, the consent checkbox that is never
  pre-ticked, the recording upload with its length check, the converted take's mark). Verify: `scripts/check-docs.sh` and that the request names every field and says nothing is
  expected from the dashboard for the server to work.
- [ ] 6.3 Update the watchlist note (`docs/MODEL_WATCHLIST.md`) to point to the study and the change. Verify: the link resolves.

Commit: `Voz propia: contrato y documentación`

## 7. Checks and the real trial

- [ ] 7.1 Build and vet in both editions; run the tests of what was touched (config, pipeline, server/music, server/models, platform/licence, setup, architecture) with `-tags private`
  and the public edition's own, as agreed (not the whole suite twice); `scripts/sync-public.sh --dry-run`; `openspec validate add-sing-with-own-voice`. Verify: all green, written in the commit.
- [ ] 7.2 Real run with an isolated server (its own `HOME`, a migrated data directory) and the real service on the 12 GB card: a Spanish song split, the `vocals` part converted with each
  engine installed, the take chosen and the parts mix rendered, the old take still there, a repeated request reusing it; results and the time of each step in a deploy folder, nothing
  of a voice in the repository. Verify: the times are written in the study's table and the takes play.
- [ ] 7.3 **(owner)** Listen to the takes of your own songs with your own voice on the real server, and say what to improve. Verify: the verdict is written in the study; then archive the change.

Commit: `Voz propia: comprobaciones y prueba real`
