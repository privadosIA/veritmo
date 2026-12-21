# Proposal: add-sing-with-own-voice

## Why

A song made by Veritmo is sung by a voice the engine invents. People ask for the same song sung with *their own* voice. With song parts
(`add-song-parts`) there is now a clean place for it: the `vocals` part of a song is an audio file of its own, so "sing it with my voice" is one more
action on that part, with the result kept as a new take next to the old one. The audio reference of ACE-Step only steers the timbre of a *new* song; it
does not turn an existing vocal into the person's voice.

Two engines are chosen (owner, 2026-12-20), because they answer different needs:

- **Vevo2** (Amphion): zero-shot singing voice conversion that keeps the style of the source performance, needing only a 10 to 30 s recording. Its code is
  MIT, so it can be ported; its weights are CC BY-NC-ND 4.0, which fixes how Veritmo may handle them (never shipped, never converted) and means **non-commercial
  use only**: making a song to sell with them is at least a grey area unless Amphion grants a licence.
- **RVC** (Retrieval-based Voice Conversion, code MIT): the clean path for songs the owner may sell. It needs a voice model trained on the person's own
  voice (so the model is theirs), and its base files (content encoder, pitch extractor, pretrained generators) have licences that must be read.

Nobody knows yet whether either sings Spanish well, how much memory they need on a 12 GB card, what training RVC takes, or how big each port is, so this
change **starts with a study** (design D1) and only then builds. The study ends in a gate: the owner reads it and says go (for one engine or both), change
the scope or stop.

## What Changes

**Part 1: the study (before any product code).** One document, `docs/VOICE_CONVERSION_STUDY.md`, and a throwaway harness under `scripts/study-voice-conversion/` that runs the
reference Python code in a container (as `scripts/study-lipsync/` did):

- the licence of every file each engine needs at inference (Vevo2: tokenizers, acoustic model, vocoder; RVC: the HuBERT or ContentVec content encoder, the
  RMVPE pitch extractor and the pretrained generators) and of the code each imports, read from the sources at a pinned revision;
- which Vevo2 task fits: style-preserved singing voice conversion of the extracted vocals with a 10 to 30 s recording of the person;
- **RVC training**: what it takes (minutes of singing, time and VRAM on the 4070). The first training may run outside the product with the reference
  Python code on the owner's machine, measuring only; the study writes down what a .NET training port would cost;
- **RVC inference**: .NET (TorchSharp) or ONNX, measured on the extracted vocals part;
- one measurement of each engine on a real Spanish song on the 4070 (time, VRAM, peak RAM) and a **listening comparison for the owner**, same song and same
  input vocals: Vevo2 (reference of 10 to 30 s) against RVC (a model trained on the owner) against YingMusic-SVC (run from its original code, outside the
  product, only as a comparison). Times, VRAM and the owner's verdict are recorded;
- the size of each .NET port (modules, operations, risks), the way the HeartMuLa port was sized;
- a decision per engine: go with the port, go with a reduced scope, or stop.

**Part 2: the product (only after the gate).**

- **Engines**: each a C# (.NET 10 + TorchSharp, or ONNX for RVC if the study says so) port of the inference as a service of the server, built on the shared
  `musicgen-core` blocks. The Vevo2 port **loads the original weight files as they are**. Each has its own repository like the other ports, copied into
  `dotnet/` with its revision and its credit in `THIRD_PARTY.md`. If the study says only one is worth porting, only that one is.
- **Each engine carries its licence in the catalog.** Vevo2 is downloaded through the same gate as MiniMax H3 (`accept_licence`, refused without it) and
  shows "non-commercial use only" before the download and in the action, with the person's responsibility; its weights are never in the repository, a
  component archive or an image, and Veritmo never converts them to another format (the licence forbids derivatives). RVC needs no notice beyond its own
  licences (and those of its base files, as the study reads them).
- **Python container option**: for whoever does not want a port, the reference code of each engine in a container, offered exactly as HeartMuLa's Python
  container is, with the same HTTP contract, so the server does not care which one answers.
- **The action**: `POST /api/projects/{id}/songs/{track}/parts/vocals/voice` with `engine` (`vevo2` or `rvc`, **chosen by the person among the ones they have
  installed**, never defaulted to a non-commercial one), the voice (a 10 to 30 s recording for Vevo2; a trained voice model for RVC) and their confirmation
  that the voice is theirs or used with their consent. It makes a **new take** of the `vocals` part under the take rules of song parts (the old take stays,
  A/B by choosing the current take, keep one). A recording lives in the project's sources; a trained RVC voice is a model file of the person, kept on this
  machine in a voices folder, never returned by any route.
- **RVC training** is, in the first version, outside the product (the person trains with the reference tooling and brings the model file); whether and how
  Veritmo trains (a container, a .NET port) is decided from the study and is a later step if at all.
- **Consent, never defaulted**: `voice_confirmed` is read as it came (only the JSON `true` confirms), recorded with the time and the client, like
  `rights_confirmed` of an own song. The server never confirms it for anyone.
- **Honest limits** in the docs and the contract: the output is regenerated by the model, it is not the recording; Vevo2 is non-commercial; quality depends on
  the language and on the vocal the engine made.
- **Not ported**: YingMusic-SVC (it is built on Seed-VC, GPL-3.0; from GPL code only ideas are taken). It may be run from its original code outside the
  product as a listening comparison in the study, nothing more.

## Capabilities

### New Capabilities

- `own-voice-singing`: the vocals part of a song converted to the person's own voice, as a new take, with consent, with the engine the person chose
  (Vevo2 from a short recording, RVC from a voice model trained on them), each running as a port or as a container.

### Modified Capabilities

- `model-licences`: the Vevo2 weights (CC BY-NC-ND 4.0) are downloaded only after the person's acceptance, are never bundled or converted, and the licence of
  every file of each engine (Vevo2 and RVC) is read and written down.

## Impact

- `docs/VOICE_CONVERSION_STUDY.md`, `scripts/study-voice-conversion/` (throwaway; Python only inside the study container).
- A new sibling repository for each ported engine (`vevo2`, and `rvc` if the study says so), copied to `dotnet/`; `dotnet/REVISIONS.txt`, `dotnet/THIRD_PARTY.md`, `dotnet/licenses/`, `scripts/get-services.sh`,
  `docs/COMPONENTS.md` and `docs/REPOSITORIES.md`.
- `internal/platform/licence` (new terms and id), the model catalog entry and the download gate, `docs/MODEL_LICENCES.md`, the setup and the Environment
  screen (start and stop of the service, like the other services).
- `internal/server/music` (the route, next to `songparts.go`), `internal/project/config` (the take records how it was made), the pipeline step that
  calls the service, `internal/server/openapi.yaml`, `docs/MUSIC_MODE.md` (and `.es.md`), `docs/http-api.md`, `CHANGELOG`, and a request for the dashboards.
- Needs `add-song-parts` (the `vocals` part, takes, the current take, the parts mix). It adds no model that the rest of Veritmo needs: a machine without
  either engine behaves as before and the action is simply not offered.

## Out of scope

- Converting speech (the narration voices stay as they are: Piper and Chatbox) and any live or real-time conversion.
- Training inside the product in the first version (see above), and a shared library of voices across people.
- Singing from lyrics and a score with the person's voice (a synthesis task, a different change if ever).
- Any use of YingMusic-SVC or Seed-VC code in the product, and any conversion or re-hosting of the Vevo2 weights.
- Deciding for the person whether a song may be sold: Veritmo shows each engine's licence and the person answers for their use.

## Parity criterion

A project that never uses the action loads, runs and renders as before; a machine without an engine's weights, service or licence acceptance gives the same
answers as today for every other route, and the environment report only says the feature is not available.
