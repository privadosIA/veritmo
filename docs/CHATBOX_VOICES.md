# Voices cloned from a reference clip (Chatbox: Chatterbox and Qwen3-TTS)

Piper is the default voice of Veritmo: clear, fast, on the processor, and cold. As an **option beside it**, a scene can be spoken by a voice cloned from a short
recording of a person, with [Chatterbox](https://github.com/resemble-ai/chatterbox) (MIT) or [Qwen3-TTS](https://github.com/QwenLM/Qwen3-TTS) (Apache-2.0), run by
Chatbox (a .NET 10 program on ONNX Runtime, Apache-2.0; no Python runs when it speaks). Nothing here changes a project
that does not name such a voice.

> **The quality is the clip's and the model's, and only your ear can judge it.** On 2026-12-16 both engines were tried on the story film with clips made by Piper:
> Whisper understood them (0.96 to 0.99) and they sounded like "possessed people speaking a strange language": a clone of a flat voice is flat. Use **real recordings
> of a real voice** and listen before you choose. No voice is shipped and none is fetched.

## What you need

| | |
|---|---|
| The service | `VERITMO_CHATBOX_SRC=~/Proyectos/chatbox bash scripts/get-services.sh --only chatbox` builds it into `bin/services/chatbox` (CUDA on an NVIDIA machine, `--cpu` otherwise). It is optional and never built by a plain `get-services.sh`. |
| The models | In `models/chatbox/` as Chatbox lays them out: `chatterbox/<set>/` (about 3.3 GB: `tools/fetch_models.sh <folder> --set multilingual-v2`) and `qwen3/<build>/` (4.4 GB for a GPU: `tools/fetch_qwen3.sh <folder> --variants fp16`). Each engine works without the other. |
| A voice | A clip of **3 to 30 seconds of one person speaking**, no music and no echo, that you may use: yours, or one whose owner agreed. |

## A voice

```
curl -X PUT $VERITMO/api/voices/chatbox/marta -F clip=@marta.m4a -F name=Marta -F language=es -F engine=qwen3 \
     -F transcript="Hola, soy Marta y esta es mi voz." -F consent=true
```

- `clip` is any audio ffmpeg reads; it is converted to a WAV. Under 3 s or over 30 s is a `422` that says how long it is (a longer clip is not cut: you choose the part that is the voice).
- `consent=true` is required: you declare that the voice is yours or that its owner agreed. It is kept (`consent_at`).
- `engine` is `chatterbox` (default) or `qwen3`. With the exact `transcript` of the clip, Qwen3-TTS continues the clip and keeps its accent and manner; without it, it copies only the timbre.
- The service must be running (`503` `not_running` if not): start it from the Environment screen (`POST /api/music/engines/chatbox/start`), as HeartMuLa and DiffRhythm2; nothing else starts it, so the person decides when it takes the card (the first time takes the seconds of loading a model). The clip stays only in the library folder (`chatbox-voices/` under the assets) and is **never returned or exported**.
- `GET /api/voices/chatbox` lists the library, the engines whose models are in place and the state of the service; `DELETE /api/voices/chatbox/{id}` deletes a voice and its clip.
- A voice has a **seed** (made once, kept when the voice is replaced) so a run is repeatable; replacing the clip changes what the cache knows of the voice, so what it said is said again.

## Using it

A voice is named `chatbox:<id>` (the engine of the voice) or `chatbox:<id>@chatterbox` / `chatbox:<id>@qwen3` (that engine) **wherever a scene names a voice**: `defaults.voice`,
a scene's `voice`, a line's `voice`.

```yaml
defaults: { voice: voices/es_ES-davefx-medium.onnx }
scenes:
  - id: talk
    prompt: two friends on the pier
    lines:
      - { who: Marta, voice: "chatbox:marta@qwen3", text: "¿Quién ha dejado esto aquí?" }
      - { who: Teo,   voice: voices/es_ES-davefx-medium.onnx, text: "No lo sé, ábrelo." }
```

- `POST /api/tts/preview {text, voice: "chatbox:marta@qwen3"}` speaks it (the same limit of 600 characters); `404` when the voice is not in the library, `503` with the reason when the service cannot speak (not installed, the engine has no models).
- A **run is refused before it starts** when its project names a voice that is not in the library, whose engine has no models, or when the service is stopped (a run never starts it: it would take the card from the pictures and the clips). Start it from the Environment screen (`POST /api/music/engines/chatbox/start`).
- The service runs on the card with room for it (about 6 GB free) and **on the processor** when none has (about 2 to 3 seconds of computing for each second of speech).
- The clip is converted to what a Piper clip is (22.05 kHz, mono) and the scene's `speed` is applied with ffmpeg's `atempo`, so a scene can mix both kinds of voice.
- In the story film the voices step offers the library apart (`offered.chatbox`: one candidate for each engine whose models are installed) and `PUT .../story/voices` takes `chatbox:` voices for any member, mixed with Piper ones; the lines are measured with the voice chosen. The automatic assignment never picks one: it needs a clip a person chose. A package carries the name of the voice, never the clip; imported on another machine it is listed in `story.missing_voices` until that machine's library has it.

## Not done

An installer tier (`install.sh`) for the service and its models, and an external Chatbox on another machine (`chatbox_host`), are not part of this change. `speech: "model"` (the voice of LTX 2.3) is unchanged.
