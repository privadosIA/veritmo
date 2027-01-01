# Editing a video you already have

The server can do seven things with a video that already exists, each with **one request** (no project, no YAML): make it bigger, give it more frames per second, change its aspect ratio, cut the people out, get its depth, make it longer, or move the movement of some people onto another picture. They are the *Edit video* tools of the dashboard; this page is the same thing for a script or a client of your own. The routes are in [http-api.md](http-api.md) and `internal/server/openapi.yaml`.

| Tool | What it does | Settings | Sound | Needs |
|---|---|---|---|---|
| `scale` | the picture 2 or 4 times as large (up to 8192 px a side) | `factor` 2\|4, `engine` `fast` (lanczos) \|`quality` (Real-ESRGAN) | kept | ffmpeg; `quality`: [the upscalers](INSTALL.md#video-upscalers-real-esrgan-and-rife) |
| `interpolate` | the frames in between: 24, 30 or 60 per second, same length | `fps` | dropped | ffmpeg; RIFE when installed (else `minterpolate`) |
| `reframe` | another aspect ratio (16:9, 9:16, 1:1, 4:5) by `crop` (follows the person) or `pad` (bars) | `aspect_ratio`, `mode`, `color` | kept | ffmpeg; the vision service to follow the person (else centred, with a note) |
| `remove-background` | keeps the people, the rest becomes a colour or transparency (WebM) | `background`, `alpha` | kept | the vision service |
| `depth` | a video of the depth of every frame, near white and far black, on one scale for the whole clip | none | dropped | the vision service |
| `extend` | a new clip that starts at the last frame, joined to the video | `prompt` (required), `seconds` 2 to 10, `engine` `minimax-h3`\|`ltx` | none | MiniMax H3 (with its first-frame bundle) or LTX 2.3 |
| `motion-control` | the people of a picture do the movement of the people of a video, of a motion of the library or of a written movement you kept | `prompt`, `seconds`, `framing`, `strength`, `guidance`, `start`; needs the picture | none | a card with 12 GB (6 GB with the small model), its model files, a model that checks the age; the vision service only for a video |

`GET /api/video-edits/options` lists them with `available` and, when they cannot run, **why** (a missing file, a stopped service, a card too small); what is not installed and how to get it is in each tool's `notes`.

## A request

```bash
# what can this machine do?
curl -H "Authorization: Bearer $TOKEN" http://127.0.0.1:4666/api/video-edits/options

# make a clip twice as large (multipart: the JSON in `request`, the video in `video`)
curl -H "Authorization: Bearer $TOKEN" \
  -F 'request={"tool":"scale","settings":{"factor":2,"engine":"quality"},"client":"my-script"}' \
  -F video=@clip.mp4 http://127.0.0.1:4666/api/video-edits
# -> 202 {"id":"api-vid-...","state":"running",...}

curl -H "Authorization: Bearer $TOKEN" http://127.0.0.1:4666/api/video-edits/api-vid-...    # state, progress, result
curl -H "Authorization: Bearer $TOKEN" -o big.mp4 http://127.0.0.1:4666$RESULT_VIDEO         # `result.video` of a finished one
curl -X DELETE -H "Authorization: Bearer $TOKEN" http://127.0.0.1:4666/api/video-edits/api-vid-...
```

A request the tool does not accept is refused with `422` and the reason (a setting outside its limits, a file that is not a video, a missing or surplus picture, no one in the video for `motion-control`), and `503` when the tool cannot run now; nothing is created in either case. An edit is a hidden project like the generations: it does not appear among yours, takes its turn on the queue (one heavy process at a time, with the usual notice), can be cancelled by removing it, and `client` names the dashboard for the statistics. The result is an MP4 (H.264, `yuv420p`), or a WebM with transparency for `remove-background` with `alpha`; `result` also says its size, rate, length, whether it has sound, the engine that made it and `notes` (a fallback used, nobody found, how many times it has been extended).

## The vision service

`remove-background`, `depth`, `reframe` (to follow someone) and `motion-control` (to take a movement from a video and to find the person of a picture) use two small networks (a person mask and a depth estimator) that run **on the CPU** in a service of their own, so they take no memory from the cards and need no CUDA and no Python. `veritmo setup` downloads it with the feature *Age check of what you upload: people detector* (the same service looks for people in what you upload); from a checkout it is built with `bash scripts/get-services.sh --only videovision` (about 250 MB). Then install its two model files from the catalog entry *Vision for editing video* (275 MB, in the Models screen) and start it from the **Environment** screen, or with `POST /api/music/engines/videovision/start`. Until it runs, the tools that need it are listed unavailable with the reason. Measured: 10 seconds of video at 832x480 take 17 s for the person mask, 18 s for the depth and 39 s for the control of `motion-control`.

## `extend`

MiniMax H3 is offered here only when it is installed **and** its licence was accepted on this server (the licence does not cover use in the European Union, the United Kingdom, South Korea or the United States; people there can ask MiniMax for one [here](https://platform.minimax.io/h3-license): [details](MODEL_LICENCES.md#minimax-h3-and-its-anime2realism-lora)); until then LTX 2.3 makes the clip.

A new clip is made by an engine that takes a first frame, with the **last frame of the video as that frame** and your prompt, and the two are joined without showing that frame twice, at the size and rate of the video and without sound. One clip is what the engine makes by itself, about 2 to 2.3 seconds on this machine: if you ask for more, the video grows by that and the result says so. The result says how many times the video has been extended from its original (the count travels in the file) and warns that the quality drops with each time. Measured on an RTX 4070: MiniMax H3 about 290 s, LTX 2.3 about 145 s.

## `motion-control`

It makes the people of a **reference picture** move, with the picture's background. **Use it only with pictures of people who gave their permission.** A Spanish version of this section is at the end of the page.

### Where the movement comes from

Send one of the three:

| | |
|---|---|
| `gesture` in the `request` | a written movement you kept (see [movements written by you](MUSIC_MODE_MOTION.md#movements-written-by-you)): no video and no vision service. It is drawn as the depth of a plain figure |
| `motion` in the `request` | a motion of the library (below) |
| the `video` part | the movement of the people of a video; needs the vision service, or it is `503` |

`start` (seconds) is where in the movement the clip begins.

### The card decides the model and the length

| video memory of the card | model | one run makes | joined, up to | about |
|---|---|---|---|---|
| 16 GB or more | VACE-Fun 14B | 5 s | 18 s | 3.5 min for 2 s, 14 min for 5 s, 29 min for 10 s (RTX 5060 Ti) |
| 12 GB | VACE-Fun 14B | 2 s | 6 s | 6.5 min for each piece of 2 s (RTX 4070) |
| 6 to 11 GB | Wan 2.1 VACE 1.3B | 2 s | 2 s | 5 min, and it **comes out worse**: burnt colours and a face that changes |

The 14B needs `bin/sd-ideogram` (`SD_VARIANT=ideogram bash scripts/build-sd.sh`; `scripts/install.sh` does it) and the six files of the catalog entry *Wan 2.2 VACE-Fun 14B* (26.7 GiB, of which the VAE and the text encoder are shared with the Wan models). You download them from Hugging Face; Veritmo ships none of them. A card that takes the 14B uses only the 14B: if its files are not there the tool is unavailable and says which are missing.

`seconds` (2 to 18; `cards[].lengths` says which ones each card makes) asks for a length; left out, it is the longest **one run** makes that the movement fills: a longer clip is asked for. A written movement lasts at most 10 s, so longer than that needs a video or a motion of the library. **The limit of memory is set from what the card has free at that moment**: if the clip does not fit, the request is refused with `422`, saying how much is free and how much it needs, before anything is made. Close what is using the card (a browser, a game, a model loaded in Ollama) or ask for 2 s.

**Longer than one run** is made in pieces that share 9 pictures: each piece starts from the last pictures of the one before, its colour is matched to them and the two are cross-faded. A movement that shows its **side or its back** where two pieces would meet is not joined: the next piece would draw a face on a back, so the clip is made of one run and says so. At most 4 pieces, because each one is drawn from the one before: from the fifth the colour burns and the face is no longer quite the same (measured with 13).

The answer carries `expected_seconds`, and `GET /api/video-edits/options` has, for each card, its model, its lengths and the time each should take (`cards`), corrected with what your machine took in the runs it has done (`measured_runs`).

### Framing

The movement is given the size and the cut of the person of your picture. `framing` is `auto` (the default), `full` (the whole body), `knees` (from the knees up) or `half` (from the hips up). `auto` reads it with the model that checks the age and finds the person with the vision service; without that service the person is taken to be in the middle, so say `framing` if the picture is not a whole body.

### The figure of a written movement

- **It starts facing the camera**, unless the sentence asks otherwise ("with their back to us", "in profile", "de espaldas"). A walk forwards therefore comes towards the camera; if it would start below half its size, the clip is made shorter.
- **It stays inside the picture**: when the head, the hands or the feet would leave it, the figure is moved and, if that is not enough, made smaller (down to 60 %). The run warns only when even so something is left out.
- **It is as broad as the person of the picture** (`body`): `auto` measures the shoulders and takes `slim`, `medium` or `broad`; when they cannot be measured (arms spread, seen from the side, no vision service) it takes `medium` and says so: choose it by hand. **A movement that turns its back is not always followed**: the person may stay facing the front (a depth picture of a back is nearly that of a front), and the run warns of it.
- **Fast movements are slowed** where the head would cross the picture faster than 0.7 m/s, which smears the face; the movement lasts a little longer.

A video or a motion of the library brings its own body and speed. A video in which the people walk out of the picture or far away is cut before they do. The run says so.

### The age is checked

The picture, and frames of the part of the video that is used, are shown to a local model that passed the age test ([the same as for descriptions](MODEL_LICENCES.md)). **What cannot be checked is not animated**: no judge installed (the tool says so and is unavailable), no person seen, an age that cannot be judged. If somebody is, or looks, under 18, nothing is made and the files sent are deleted. The other editing tools do not check the age.

### What goes wrong

- A movement **taken from a video** copies clothes and things of the video, and follows it less cleanly than a written movement.
- **Hands that come together** can be given something to hold (a white object, a tablet). Saying in the prompt that the hands are empty does not remove it.
- A **very fast turn** can lose the face: the person at the end is not quite the one at the start.
- It is made for subjects with a human outline; hands and small details are not guaranteed.

What matters most is the **prompt**: describe the people and the place as the picture shows them, with natural lighting. On the same request, "a woman with red curly hair and a cream sweater dances in a **bright** kitchen" came out burnt white with invented legs; without "bright", in natural light, it kept the hair, the sweater, the jeans and the pose. `strength` (0.2 to 1, default 0.6) is how much the motion rules. `guidance` (1 to 10, default 6) only concerns the small model: how closely the prompt is followed.

From a video, the request is refused with `422` if nobody is in the frames used, **before** anything heavy starts.

```bash
# a written movement you kept, on a picture
curl -H "Authorization: Bearer $TOKEN" \
  -F 'request={"tool":"motion-control","gesture":"a1b2c3d4e5f6","settings":{"seconds":5,"prompt":"a woman in a red sweater waves in a living room, natural light"}}' \
  -F image=@person.jpg http://127.0.0.1:4666/api/video-edits
```

### The library of motions

A motion is a short video of people moving (a dance, a walk, a gesture) prepared once and applied by name to any picture (its record is a row of the server's database; its control frames and its preview are files in `~/.config/veritmo/motions/<id>/`), so the vision service has nothing left to do: a request that names one is accepted at once (0.2 s instead of 8). The library starts empty; you add what you own or may use. A motion added from an address keeps that address (`source`, shown in the list and the read) so you can tell where it came from; the video itself is never kept.

| | |
|---|---|
| `POST /api/motions` | the video (`multipart/form-data`, a `request` part `{title?, tags?}` and the `video`; or JSON `{source}` with a YouTube address) -> `202`, state `processing`, then `ready` or `failed` with the reason |
| `GET /api/motions`, `GET /api/motions/{id}` | the list, newest first (empty at the start), and one: `{id, title, tags, duration, people, state, preview, error?}`. The list can be paged and searched: `limit`, `offset`, `sort` (`created_at`, `title`), `q` (title and tags) and `state` |
| `PATCH /api/motions/{id}` | `{title?, tags?}`: changes the title and the tags that are sent (`400` for any other field); it can be done while the motion is being prepared |
| `GET /api/motions/{id}/preview` | a small video with the source's picture |
| `DELETE /api/motions/{id}` | stops the preparation if it runs and removes the files |

A video must last from 2.1 to 30 seconds and have somebody in it (`422` otherwise; `503` if the vision service is not running). Only the control (a PNG a frame, in the video's shape) and the preview are kept, never the video. `people` is an estimate: people who touch count as one. To use one, send `motion` instead of the `video` part, with `start` (seconds) and `seconds` to choose which part of it; the control is fitted to the picture's shape and to the size of its person.

## Where the files are

Results and sources of an edit live in its hidden project (`api-vid-…`), removed with it. Models: `models/video/` (the vision models, and the files of VACE for `motion-control`, which the catalog installs as one entry per model). Programs: `bin/` (`sd`, `sd-ideogram`, `bin/realesrgan`, `bin/rife`, `bin/services/videovision`). The library of motions is in the settings folder (`~/.config/veritmo/motions/`).

## Trying it on real clips

The tests that need a program, a model or a card (the networks, the vision service, `sd`) are skipped where those are not installed. `VIDEOEDIT_SAMPLES_DIR=/some/folder go test ./internal/video/videoedit -run TestSamples` writes what each tool makes on a real clip into that folder, for you to look at; `VIDEOEDIT_TEST_PERSON_CLIP` points the tests at a clip of a person of your own.

## `motion-control`, en español

Hace que las personas de una **foto** se muevan, con el fondo de la foto. **Úsalo solo con fotos de personas que te hayan dado permiso.**

**De dónde sale el movimiento** (uno de los tres): `gesture`, un gesto escrito que guardaste (sin vídeo ni servicio de visión); `motion`, un movimiento de la biblioteca; o la parte `video`, el movimiento de las personas de un vídeo (necesita el servicio de visión). `start` dice en qué segundo del movimiento empieza el clip.

**La tarjeta decide el modelo y la duración**: con 16 GB o más, VACE-Fun 14B, 5 s de una vez y hasta 18 s unidos (unos 3,5 min para 2 s, 14 min para 5 s y 29 min para 10 s en una RTX 5060 Ti); con 12 GB, el 14B, 2 s de una vez y hasta 6 s unidos (unos 6,5 min cada trozo en una RTX 4070); de 6 a 11 GB, el 1.3B, 2 s, que **sale peor** (colores quemados y una cara que cambia). El 14B necesita `bin/sd-ideogram` (`SD_VARIANT=ideogram bash scripts/build-sd.sh`) y los seis ficheros de la entrada *Wan 2.2 VACE-Fun 14B* del catálogo (26,7 GiB; el VAE y el codificador de texto son los de los modelos Wan). Cada uno los descarga de Hugging Face; Veritmo no distribuye ninguno.

`seconds` (2 a 18; `cards[].lengths` dice cuáles hace cada tarjeta) pide una duración; sin él, la más larga que sale de una vez. Un gesto escrito dura como mucho 10 s: para más hace falta un vídeo o un movimiento de la biblioteca. **El tope de memoria se pone con lo que la tarjeta tiene libre en ese momento**: si no cabe, se rechaza antes de hacer nada, diciendo cuánto hay libre y cuánto hace falta. Cierra lo que esté usando la tarjeta o pide 2 s. **Lo que no sale de una vez** se hace en trozos que comparten 9 fotogramas, con el color igualado y un fundido; si el movimiento está de lado o de espaldas donde caería una unión, no se une (dibujaría una cara sobre la espalda): sale de una sola tirada y lo avisa; como mucho 4 trozos, porque cada uno parte del anterior: desde el quinto el color se quema y la cara deja de ser del todo la misma (medido con 13).

**Encuadre**: el movimiento toma el tamaño y el corte de la persona de tu foto. `framing` es `auto`, `full` (cuerpo entero), `knees` (de rodillas arriba) o `half` (medio cuerpo). Sin el servicio de visión se supone que la persona está en el centro: dilo a mano si la foto no es de cuerpo entero. 

**La figura de un gesto escrito**: empieza **mirando a la cámara** salvo que la frase pida lo contrario («de espaldas», «de perfil»), así que quien camina hacia delante viene hacia la cámara (y si empezara por debajo de la mitad de su tamaño, el clip se acorta). Se **queda dentro del cuadro**: si la cabeza, las manos o los pies fueran a salirse, se mueve y, si no basta, se encoge (hasta el 60 %); solo avisa si aun así no cabe. Tiene **la anchura de la persona de la foto** (`body`: `auto`, `slim`, `medium`, `broad`); si no se puede medir, usa la media y lo dice: elígela a mano. **Un movimiento que da la espalda no siempre se sigue**: la persona puede quedarse de frente (en profundidad una espalda y un frente son casi iguales), y la ejecución lo avisa. Los **movimientos bruscos se frenan** donde la cabeza cruzaría la imagen a más de 0,7 m/s, que emborrona la cara.

**Control de edad**: la foto, y fotogramas de la parte del vídeo que se usa, pasan por un modelo local que superó la prueba de edad. **Lo que no se puede comprobar no se anima** (sin juez, sin persona a la vista, edad que no se puede juzgar). Si alguien es, o parece, menor de 18, no se hace nada y se borran los ficheros enviados. Las demás herramientas de edición no comprueban la edad.

**Lo que falla**: un movimiento **sacado de un vídeo** copia ropa y objetos del vídeo; un **giro muy rápido** puede perder la cara; cuando **las manos se juntan** puede aparecer algo entre ellas (un objeto blanco, una tableta), y decir en el texto que están vacías no lo quita; las manos y los detalles pequeños no están garantizados. Describe en el `prompt` a la persona y el lugar como los muestra la foto, con luz natural.

