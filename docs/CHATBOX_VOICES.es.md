# Voces clonadas desde un clip de referencia (Chatbox: Chatterbox y Qwen3-TTS)

Piper es la voz por defecto de Veritmo: clara, rápida, en el procesador y fría. Como **opción a su lado**, una escena puede hablarla una voz clonada de una grabación corta de
una persona, con [Chatterbox](https://github.com/resemble-ai/chatterbox) (MIT) o [Qwen3-TTS](https://github.com/QwenLM/Qwen3-TTS) (Apache-2.0), que ejecuta
Chatbox (un programa .NET 10 sobre ONNX Runtime, Apache-2.0; al hablar no corre Python). Nada de esto cambia un proyecto que no
nombre una voz así.

> **La calidad es la del clip y la del modelo, y solo tu oído puede juzgarla.** El 2026-12-16 se probaron los dos motores en la película de una historia con clips hechos por
> Piper: Whisper los entendía (0,96 a 0,99) y sonaban a «poseídos hablando una lengua rara»: clonar una voz plana da una voz plana. Usa **grabaciones reales de una voz real** y
> escucha antes de elegir. No se incluye ninguna voz ni se baja ninguna.

## Qué hace falta

| | |
|---|---|
| El servicio | `VERITMO_CHATBOX_SRC=~/Proyectos/chatbox bash scripts/get-services.sh --only chatbox` lo construye en `bin/services/chatbox` (CUDA en una máquina NVIDIA, `--cpu` si no). Es opcional y un `get-services.sh` a secas nunca lo construye. |
| Los modelos | En `models/chatbox/` como los deja Chatbox: `chatterbox/<set>/` (unos 3,3 GB: `tools/fetch_models.sh <carpeta> --set multilingual-v2`) y `qwen3/<build>/` (4,4 GB para una GPU: `tools/fetch_qwen3.sh <carpeta> --variants fp16`). Cada motor funciona sin el otro. |
| Una voz | Un clip de **3 a 30 segundos de una sola persona hablando**, sin música ni eco, que puedas usar: la tuya o la de alguien que lo haya aceptado. |

## Una voz

```
curl -X PUT $VERITMO/api/voices/chatbox/marta -F clip=@marta.m4a -F name=Marta -F language=es -F engine=qwen3 \
     -F transcript="Hola, soy Marta y esta es mi voz." -F consent=true
```

- `clip` es cualquier audio que ffmpeg lea; se convierte a WAV. Menos de 3 s o más de 30 s es un `422` que dice cuánto dura (un clip largo no se corta: eliges tú la parte que es la voz).
- `consent=true` es obligatorio: declaras que la voz es tuya o que su dueño lo aceptó. Se guarda (`consent_at`).
- `engine` es `chatterbox` (por defecto) o `qwen3`. Con la `transcript` exacta del clip, Qwen3-TTS continúa el clip y conserva su acento y su manera; sin ella solo copia el timbre.
- El servicio tiene que estar en marcha (`503` `not_running` si no): se arranca desde la pantalla Entorno (`POST /api/music/engines/chatbox/start`), como HeartMuLa y DiffRhythm2; nada más lo arranca, así que decide la persona cuándo ocupa la tarjeta (la primera vez tarda lo que cargar un modelo). El clip se queda solo en la carpeta de la biblioteca (`chatbox-voices/` bajo los assets) y **nunca se devuelve ni se exporta**.
- `GET /api/voices/chatbox` lista la biblioteca, los motores con sus modelos puestos y el estado del servicio; `DELETE /api/voices/chatbox/{id}` borra una voz y su clip.
- Una voz tiene una **semilla** (se hace una vez y se conserva si se reemplaza la voz) para que una ejecución se repita; cambiar el clip cambia lo que la caché sabe de la voz, así que lo que dijo se vuelve a decir.

## Usarla

Una voz se nombra `chatbox:<id>` (el motor de la propia voz) o `chatbox:<id>@chatterbox` / `chatbox:<id>@qwen3` (ese motor) **donde una escena nombra una voz**: `defaults.voice`, el
`voice` de una escena, el `voice` de una línea.

```yaml
defaults: { voice: voices/es_ES-davefx-medium.onnx }
scenes:
  - id: talk
    prompt: two friends on the pier
    lines:
      - { who: Marta, voice: "chatbox:marta@qwen3", text: "¿Quién ha dejado esto aquí?" }
      - { who: Teo,   voice: voices/es_ES-davefx-medium.onnx, text: "No lo sé, ábrelo." }
```

- `POST /api/tts/preview {text, voice: "chatbox:marta@qwen3"}` la dice (el mismo límite de 600 caracteres); `404` si la voz no está en la biblioteca, `503` con el motivo si el servicio no puede hablar (no instalado, el motor sin modelos).
- Una **ejecución se rechaza antes de empezar** si su proyecto nombra una voz que no está en la biblioteca, cuyo motor no tiene modelos, o si el servicio está parado (una ejecución nunca lo arranca: quitaría la tarjeta a las imágenes y los clips). Arráncalo desde la pantalla Entorno (`POST /api/music/engines/chatbox/start`).
- El servicio corre en la tarjeta que tenga sitio (unos 6 GB libres) y **en el procesador** si ninguna lo tiene (unos 2 a 3 segundos de cálculo por segundo de voz).
- El clip se convierte a lo que es uno de Piper (22,05 kHz, mono) y la `speed` de la escena se aplica con `atempo` de ffmpeg, así que una escena puede mezclar los dos tipos de voz.
- En la película de una historia el paso de voces ofrece la biblioteca aparte (`offered.chatbox`: un candidato por cada motor con modelos instalados) y `PUT .../story/voices` acepta voces `chatbox:` para cualquier miembro, mezcladas con las de Piper; las frases se miden con la voz elegida. La asignación automática nunca elige una: necesita un clip que una persona haya elegido. Un paquete lleva el nombre de la voz, nunca el clip; importado en otra máquina sale en `story.missing_voices` hasta que la biblioteca de esa máquina la tenga.

## Lo que no está hecho

Un nivel del instalador (`install.sh`) para el servicio y sus modelos, y un Chatbox externo en otra máquina (`chatbox_host`), no forman parte de este cambio. `speech: "model"` (la voz de LTX 2.3) no cambia.
