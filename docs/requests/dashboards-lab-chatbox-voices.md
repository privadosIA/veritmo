# Request to dashboards-lab: voices cloned from a reference clip (Chatterbox and Qwen3-TTS)

From the server (change `add-chatbox-voices`). Piper stays the default; this adds an **optional** choice of voice for a scene and for the members of a story. The whole description is in
[CHATBOX_VOICES.md](../CHATBOX_VOICES.md) and in the `Assistant` tag of `openapi.yaml` (`/api/voices/chatbox`, `ChatboxLibrary`, `ChatboxVoice`). Nothing existing changes shape: a dashboard that ignores this keeps working.

## 1. A screen for the library of voices (`GET/PUT/DELETE /api/voices/chatbox`)

- `GET /api/voices/chatbox` → `{service, engines: [{name: "chatterbox"|"qwen3", installed}], voices: [{id, name, language, engine, has_transcript, valid, problems, consent_at}]}`. It reads a folder and starts nothing, so it can be polled.
  Show a voice with a problem (`valid: false`) with its text. The clip is never in the answer: there is nothing to play back of the *reference*; to listen, use the preview (section 3).
- `PUT /api/voices/chatbox/{id}` is `multipart/form-data`: `clip` (any audio the browser can record or upload; the server converts it), `name`, `language` (`es`, `en`...), `engine` (`chatterbox` or `qwen3`), optional `transcript` (the exact words of the clip: with it Qwen3-TTS
  keeps the accent and manner; without it only the timbre) and `consent`. `id` is lowercase letters, digits and `-`, at most 64. `201` new, `200` replaced.
  - **`consent=true` is required** (`422` otherwise). The checkbox must be unchecked by default and say, in the language of the screen, something like: *«This voice is mine, or the person it belongs to has agreed to its being copied and used in my films.»* Never pre-check it.
  - The clip must be **3 to 30 seconds**: `422` with its length otherwise. The server never cuts it; say it plainly and let the person choose the part (a recording of one person talking, no music, no echo).
  - **The server never starts the service by itself** (the owner wants to decide): an upload, a preview or a run with the service stopped answers `503` with `reason: "not_running"` and the words "start it from the Environment screen". Show that with a button *Start the voice service* (`POST /api/music/engines/chatbox/start`, `202`; poll `GET /api/music/engines` until `chatbox` is available: seconds of loading a model) and the stop one. `503` also carries the reason in words (the service is not built, or the engine has no models) and what to install.
- `DELETE /api/voices/chatbox/{id}` → `204`; it deletes the voice and its clip (ask first).
- The service is one more of the engines of `GET /api/music/engines` (`chatbox`): `POST /api/music/engines/chatbox/start|stop` and its availability come with the others. It also runs **on the processor** when no card has room (`container.gpu: -1`): slow
  (2 to 3 seconds of computing per second of speech), say so.
- Tell the person what the owner found on 2026-12-16: the quality is the reference's. A clone of a flat or synthetic clip sounds flat; use real recordings. A short sentence on the screen is enough.

## 2. The voices step of a story (`/story/voices`)

- `GET .../story/voices` has a new `offered.chatbox`: the voices of the library whose language is the story's, **one candidate for each engine whose models are installed**, with `voice` (`chatbox:<id>@<engine>`), `engine` and a `label`. Show them in their own group
  ("Cloned voices") next to the female / male / unspecified Piper ones; they have no gender.
- `PUT .../story/voices` accepts `chatbox:<id>@chatterbox|qwen3` as the `voice` of any member, mixed with Piper voices; `speaker` stays 0. `422` names a voice that is not in the library or whose engine has no models. As with Piper, a different voice changes the lengths: the
  shots are cut again and only the prompts of the beats whose cut changed are dropped (the answer says so as before).
- The automatic assignment (`POST .../story/voices`) never picks one. A member that has one shows its `label` (for example "Marta (Qwen3-TTS)") and can go back to a Piper one.
- To listen before choosing, the sample of each member (`sample`) goes to `POST /api/tts/preview {text, voice}` with the cloned voice. It needs the service running (see section 1) and answers `audio/wav` (`404` voice not in the library, `503` with the reason, `400` over 600 characters).
- A package imported on another machine lists a cloned voice it does not have in `story.missing_voices` (the package carries the name, never the clip); the step must offer a Piper voice or the library.

## 3. What a run does (so the screen can tell the person)

A run is **refused before it starts** (with the reason) when the project names a `chatbox:` voice that is not in the library, whose engine has no models, or while the service is stopped: a run never starts it. So in "Make the film" / a run's launch, if a member or a
scene uses a cloned voice and `GET /api/music/engines` says `chatbox` is not running, offer **Start the voice service** first.

## Samples

```json
GET /api/voices/chatbox
{"service": {"available": true, "container": {"state": "running", "gpu": -1, "port": 4670}},
 "engines": [{"name": "chatterbox", "installed": true}, {"name": "qwen3", "installed": true}],
 "voices": [{"id": "marta", "name": "Marta", "language": "es", "engine": "qwen3", "has_transcript": true, "valid": true, "consent_at": "2026-12-17T12:00:00Z"}]}
```
