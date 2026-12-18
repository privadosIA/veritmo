# Design

## Context

`tts.SynthesizeSpeaker` (`internal/speech/tts`) runs the Piper binary through a `Runner`; the pipeline calls it for a scene's narration (`pipeline.go`) and for each line of a conversation (`lines.go`), and the story measures
every line the same way (`music/storyvoices.go`, `sayLine`). `config` checks that `voice` is an existing file (`checkVoice`) and, for `.onnx`, its companion. The .NET services of the music generators are run by
`musicsvc.ServiceHost` from a `ServiceSpec` (dir, DLL, env prefix, device), found in `bin/services/<name>`, with an external alternative by address and token in the settings.

Chatbox (service `chatbox-service`, default `127.0.0.1:8091`, no authentication on speaking, an admin token for creating voices) generates one clip at a time (queue of 8, `429 busy` when full), loads an engine on first use
(one in memory by default) and answers errors as `{"error":{"code","message"}}`.

## Goals / Non-Goals

**Goals:** a voice from a reference clip can narrate a scene and a story, listened to before choosing, repeatable, cached, with the consent of whoever provides it.
**Non-Goals:** better voices by themselves (the quality is the reference's and the model's: the owner judges it); a catalogue of voices.

## Decisions

**D1. The voice name carries the engine.** `chatbox:<id>` and `chatbox:<id>@<engine>` (`id` as Chatbox's voice ids, lowercase letters, digits and `-` (no `_`), at most 64; engine `chatterbox` or `qwen3`). A scene's `voice` field stays one string, so scenes.yaml, the
story's `Voice{voice, speaker}`, the package and the cache all keep working; `speaker` must be 0. *Alternative:* a separate `engine` field next to `voice` in each place: five structs to extend and every client to change.

**D2. A runner wrapper chooses the synthesizer by the name.** `Synthesize*` is unchanged: `chatbox.Router` wraps the `runner.CommandRunner` the server hands to the pipeline, the story and the preview, and when a `piper` command names a `--model chatbox:...` it speaks through the Chatbox client instead (anything else goes to the inner runner, Piper). One seam, so the three callers need no change and no interface. A name that starts with `chatbox:` goes to the Chatbox client (`POST /speech` with `language` of the story or project, the fixed `seed`, and `speed` applied afterwards with ffmpeg `atempo` because Chatbox has no speed), anything else to Piper.
The WAV is 24 kHz mono: the clip is converted with ffmpeg to the sample rate and channels the Piper clips of the pipeline have (checked when implementing, with the assembly of a mixed project as the test), so the assembly never sees two rates. *Alternative:* a Piper-compatible wrapper binary: a second process per line and no queue handling.

**D3. Validation without a file.** `checkVoice` accepts `chatbox:<id>[@engine]` after checking the pattern; whether the voice exists and the engine is available is checked where the run starts (`Preflight`, as for the music containers) with the
reason in words (service stopped, voice not in the library, engine without models) and not in the config validation, which has no network. The preview and the story voices say it at once.

**D4. Seed and cache.** Each Chatbox voice has a seed stored with it (set at upload, random once, shown in the library); the clip request sends it, so the same text and voice give the same speech tokens (Chatbox documents that the decoder
noise is not seeded: the samples differ slightly, so the cache hash includes the engine, the seed and the text, and a cached clip is reused as for Piper).

**D5. The service and the library.** `ServiceSpec{Dir: "chatbox", DLL: "chatbox-service.dll", Prefix: "CHATBOX", Device: true}` adds `CHATBOX_MODELS` (`<assets>/chatbox-models`), `CHATBOX_VOICES` (`<assets>/chatbox-voices`),
`CHATBOX_ADMIN_TOKEN` (generated once by Veritmo, kept in `keys.json`, never logged or returned) and the listen address. It is started and stopped only from the Environment screen, as HeartMuLa and DiffRhythm2 are (the owner decides when it takes the card): **nothing else starts it**, neither a run (it would take the card from the pictures and the clips: refused at launch) nor a preview, an upload or the measuring of a story's lines (answered `503` `not_running`, "start it from the Environment screen"); one request at a time is Chatbox's own queue, and a
`429 busy` is retried a few times and then reported. Uploads go through the service's own `PUT /voices/{id}` (so the clip is validated by Chatbox) with the admin token; listing reads the folder and deleting removes it, neither needs the service. With no card with room (about 6 GB free) the service runs on the processor (`CHATBOX_DEVICE=cpu`). An external host is not supported in this version. The engines load on demand and leave memory when idle (Chatbox's `--loadedengines`);
Veritmo does not synthesize a story's lines while an image or video run holds the card it would use (CUDA: the card with the most free memory; CPU: about 2-3 s of computing per second of speech).

**D6. Consent and clips.** Upload needs `consent: true` (422 otherwise) and the answer repeats what was declared; the clip is converted by ffmpeg to WAV 24 kHz mono, trimmed to 30 s when longer is refused (the person chooses the part: 422 with the length), refused under 3 s.
The clip stays only in the voices folder of the service and is never listed, returned or exported in a package (a package with a Chatbox voice carries its name only; importing it shows the voice as missing).

**D7. Story.** `story.Candidates`/`Offer` take the Piper voices of the language; the library's voices of the story's language are added apart (`offered.chatbox`), each with its engine and language, no gender (Chatbox does not know it: the field stays empty,
and the person chooses). `Assign` never picks them. `CheckVoices` accepts a `chatbox:` voice that exists in the library and whose engine is available. The first line of a member is the sample to listen to, through `POST /api/tts/preview`.

**D8. Install.** `scripts/get-services.sh --only chatbox` publishes Chatbox (`-p:OrtProvider=cuda` on NVIDIA, `cpu` with `--cpu`) from the checkout in `VERITMO_CHATBOX_SRC` (default: the folder next to this repository); a plain build skips it, and `--publish-dir` refuses it. The models are fetched with Chatbox's own scripts
(`tools/fetch_models.sh`, `tools/fetch_qwen3.sh`); an optional tier of `install.sh` is left for later. Nothing is fetched without the person.

## Risks / Trade-offs

- [The result sounds bad again] → opt-in, preview before choosing, task 4.3 is the owner's ear on real recordings; if it still does not please, the change is archived as an option nobody has to use.
- [Memory: Qwen3 fp16 needs about 4.4 GB, Chatterbox 3.3 GB on a card shared with sd/LTX] → on demand, one engine at a time, CPU fallback, and the story waits for the card like any run.
- [Voice cloning of a person without their agreement] → consent declared at upload, voices never leave the machine, no voices shipped.
- [A Chatbox revision changes its API] → the client reads `/health` and `/engines` and refuses a version it does not know with the reason.
- [24 kHz clips among Piper's] → each Chatbox clip is converted at synthesis to what a Piper clip has; a test assembles a scene with both.

## Migration Plan

None (new service, new names). Existing projects and voices are untouched.

## Open Questions

- Whether the Chatbox source should live in `dotnet/` of this repository like the other ports (decided: no, until the owner asks).
- Speed: `atempo` changes the pitch little; if the owner dislikes it, the speed of a Chatbox voice is fixed at 1.
