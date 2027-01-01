# Modo música (`output.mode: music`)

[← Volver al README](../README.md) · [English version](MUSIC_MODE.md)

Referencia de usuario del modo de salida «música». Un `scenes.yaml` con
`output.mode: music` produce **canciones completas** (voz e instrumental, o
solo instrumental) a partir de un estilo y, si quieres, de tu propia letra. Es una
función independiente: no se mezcla con vídeo ni con imágenes. Funciona en
local, sin nube y sin cuotas, con [acestep.cpp](https://github.com/ServeurpersoCom/acestep.cpp)
(ACE-Step 1.5 en C++/GGML, licencia MIT).

Cada pista pasa por dos fases, cada una en su propio proceso para que el modelo
abandone la GPU al terminar: `compose` (`ace-lm`: el modelo de lenguaje escribe
la letra y los códigos de audio a partir del estilo) y `synth` (`ace-synth`:
DiT + VAE, audio estéreo a 48 kHz), seguidas de una fase `export` ligera.

Opcionalmente, las canciones pueden hacerse con **HeartMuLa**, otro generador de mayor calidad pero más lento que funciona como un servicio local (o en otra máquina): consulta [Generador HeartMuLa (opcional)](#generador-heartmula-opcional). Hay un tercer generador opcional, **DiffRhythm2**, que hace canciones completas en medio minuto pero solo con letras en inglés: consulta [Generador DiffRhythm2 (opcional)](#generador-diffrhythm2-opcional).

## Instalación

```bash
bash scripts/build-acestep.sh          # compiles acestep.cpp with CUDA and installs bin/ace-lm and bin/ace-synth
```

En CachyOS/Arch (GCC 16) nvcc necesita un compilador anfitrión más antiguo: el
script prueba `g++-13`, `g++-14` y `g++-15`, o puedes fijarlo con
`NVCC_CCBIN=g++-13`.

El script compila siempre una versión **fijada** del motor (la variable
`ACESTEP_REF` de `scripts/build-acestep.sh`, actualmente `d881ad2`), la misma con la que
se midió todo, en lugar de lo último que haya publicado el autor. Para subirla, cambia
ese commit, vuelve a ejecutar el script y ejecuta `go test ./internal/music/music`. Las arquitecturas CUDA se leen de `nvidia-smi`
(`CUDA_ARCHS="89;120"` para forzarlas). El script no descarga modelos.

Los modelos van en `models/music/` (cuatro ficheros GGUF: modelo de lenguaje,
codificador de texto, modelo de síntesis y VAE). Instálalos desde la pestaña
**Música** de la pantalla Modelos o con la API:

```bash
curl -X POST http://127.0.0.1:4666/api/downloads -H 'Content-Type: application/json' -d '{"id":"music-acestep-xl-turbo"}'
```

| Entrada del catálogo | Qué cambia | Tamaño |
|---|---|---|
| `music-acestep-xl-turbo` | El predeterminado: LM 1,7B + DiT XL turbo (mejor calidad de sonido con los mismos 8 pasos) | ~8,4 GB |
| `music-acestep-1-7b-turbo` | DiT turbo (2B), más ligero. Hay que pedirlo con `synth_model: acestep-v15-turbo-Q8_0.gguf` | ~5,6 GB |
| `music-acestep-0-6b-turbo` | LM 0,6B: más ligero y más rápido al componer | ~4,4 GB |
| `music-acestep-4b-turbo` | LM 4B (Q6_K): mejores letras y metadatos cuando solo das un estilo | ~7,1 GB |
| `music-acestep-sft` | DiT SFT: calidad máxima, con `inference_steps: 50` y `shift: 1.0` | ~5,6 GB |
| `music-acestep-8gb` | Para tarjetas de 8 GB: DiT turbo Q4_K_M + LM 4B Q5_K_M (nunca Q4_K_M: rompe los códigos de audio). **Aún sin medir**; indica `synth_model: acestep-v15-turbo-Q4_K_M.gguf` | ~5,6 GB |
| `music-acestep-6gb` | Para tarjetas de unos 6 GB: DiT turbo Q4_K_M + LM 0,6B. **Aún sin medir**; indica `synth_model: acestep-v15-turbo-Q4_K_M.gguf` | ~3,3 GB |

Los paquetes comparten piezas (el codificador de texto y el VAE siempre, y el
modelo de lenguaje y el de síntesis cuando coinciden), de modo que instalar uno
después de otro solo descarga lo que falta. Los paquetes de LM 0,6B y 4B traen
el DiT turbo: con ellos, o con el SFT, indica `synth_model` en `defaults.music`,
porque el modelo predeterminado es el XL. Medido en una pista de 2 minutos con la misma
letra y semilla: turbo sintetiza en 6 s, el XL en 7-9 s y el SFT en 10-11 s;
el pico de VRAM es el mismo (8,4 GB en la 5060 Ti) y el XL cabe en la 4070
de 12 GB. El modelo de lenguaje 4B compone en 11 s con un pico de 6,0 GB. Si
usas el SFT, escribe `inference_steps: 50` y `shift: 1.0` en `defaults.music`.

En el estudio, el panel del motor tiene un selector de **Calidad** que escribe el
modelo de síntesis y sus pasos de una vez: **Rápida** (turbo), **Normal** (el XL turbo predeterminado: no
escribe nada) y **Máxima** (SFT con `inference_steps: 50` y `shift: 1`, y el que se
exige para `extract`). Un nivel cuyo modelo no está instalado se marca; si ajustas
a mano el modelo, los pasos o el shift, el selector pasa a **Personalizada**.

Las variantes `base` (covers y repaint, fuera de esta versión),
`shift1`/`shift3`/`continuous` (ajustes finos) y las `BF16` (el doble de
tamaño sin mejora audible) no se ofrecen, aunque existen en el
repositorio. Los GGUF son una conversión de terceros (Serveurperso) con licencia MIT.

## Activación

```yaml
# scenes.yaml
project: canciones
output:
  mode: music
```

```bash
bin/veritmo --mode music scenes.yaml     # or one-off from the CLI
```

Un proyecto de música usa `tracks:` en lugar de `scenes:`; ambos son
mutuamente excluyentes según el modo (declarar escenas en música, o pistas en vídeo o
imágenes, es un error de validación). `output.file` no es obligatorio.

## Dependencias (comprobación previa)

| Modo | Binarios necesarios en el PATH |
|---|---|
| `music` | `ace-synth`, y `ace-lm` solo si alguna pista que se vaya a procesar usa el modelo de lenguaje |

`piper`, `sd`, `ffmpeg` y `ffprobe` no se exigen nunca. Antes de lanzar cualquier
proceso se comprueba también que los modelos existen en `models/music/`, y el
mensaje de error indica qué fichero falta y dónde instalarlo.

## Pistas (`tracks`)

```yaml
tracks:
  - id: balada                 # unique; letters, digits, '.', '_' and '-'
    prompt: Spanish pop ballad with piano and warm male vocals   # the style (required)
    lyrics: |                  # optional; [Verse] / [Chorus] tags
      [Verse]
      Camino por la calle bajo la lluvia
      [Chorus]
      Vuelvo a casa, vuelvo a ti
    vocal_language: es
    duration_seconds: 120
    bpm: 90
    keyscale: C minor
    timesignature: "4"
    seed: 7
    variants: 3
  - id: base
    prompt: Relaxed lo-fi hip hop with mellow piano and soft drums
    instrumental: true
```

| Campo | Notas |
|---|---|
| `prompt` | Descripción del estilo (caption). Obligatorio. |
| `lyrics` | Letra con etiquetas de sección. Se canta tal como está escrita. |
| `instrumental` | `true` = sin voz (el motor lo expresa con `[Instrumental]`); si hay `lyrics`, se ignoran con un aviso. |
| `duration_seconds`, `bpm`, `keyscale`, `timesignature` | Opcionales; lo que dejes sin indicar lo decide el modelo de lenguaje. |
| `vocal_language` | Idioma de la voz (`es`, `en`, `fr`, `de`, `it`, `pt`, `ja`, `ko`, `zh`, `ru`). Si no lo indicas (ni en la pista ni en `defaults.music`), se **deduce de la letra** y, si no hay letra o no está claro, es `en`: nunca se deja al modelo, que antes elegía idiomas al azar. Un valor explícito siempre gana. Las pistas instrumentales y las pistas de tarea (cover, repaint, extract) se dejan como están. El idioma forma parte de la caché: las pistas que no lo declaraban se regeneran una vez al actualizar. |
| `vocals` | La voz pedida: `female`, `male`, `duet`, `child`, `choir` o `deep`. Sin ella (ni en la pista ni en `defaults.music`) elige el modelo. El motor no tiene parámetro de voz: se añade una frase en inglés al final del estilo (p. ej. `female vocals`), de modo que es una indicación que el modelo sigue con mayor o menor fidelidad. Solo se ofrecen las voces que salieron bien en las pruebas de escucha (`chipmunk`, `yoda`/anciano y `robot` no funcionaron). Se ignora en pistas instrumentales y en `extract`. Forma parte de la caché. También puedes escribirla tú mismo en el `prompt`. |
| `seed`, `variants` | Igual que para las imágenes (consulta «Semillas»). |
| `tags` | Solo con los generadores HeartMuLa y DiffRhythm2: palabras en inglés separadas por comas (o una lista) que describen el estilo: `piano,happy,wedding`. Se normalizan (minúsculas, sin espacios, sin duplicados). Obligatorio con ese generador. |
| `use_lm` | `true`/`false`; por defecto `false` si la pista tiene letra propia y `true` si no. |
| `title` | El título que se escribe en las etiquetas del mp3 (por defecto el `id` con espacios). La versión de un conjunto sale como «título (v2)». |
| `cover` | `off` = sin carátula, o una imagen de `sources/` (`.png`, `.jpg`, `.jpeg`, `.webp`) que se usa tal cual; sin él, la del proyecto. |

### ¿Quién escribe la letra?

- **Con tu propia letra** (`lyrics` presente) no se ejecuta `ace-lm`: el estilo y la
  letra llegan a la síntesis tal cual. Es más rápido, usa menos VRAM y la letra
  se canta como la escribiste. Es la vía recomendada, sobre todo en español.
- **Solo con un estilo**, el modelo de lenguaje compone la letra, rellena bpm,
  tonalidad y compás, y enriquece el estilo. En las pruebas, con el modelo 1,7B
  y un estilo en español mezcló líneas en inglés en una prueba; en otra, los tres
  modelos (0,6B, 1,7B y 4B) compusieron en español, de modo que no es sistemático. El
  de 4B fue el más coherente. Aun así, para español lo más fiable es escribir tú la letra.
- Con `use_lm: true` y tu propia letra, el modelo de lenguaje conserva la letra
  tal cual pero sí rellena los metadatos que falten.

## `defaults.music`

```yaml
defaults:
  music:
    models_dir: models/music          # default
    lm_model: acestep-5Hz-lm-1.7B-Q8_0.gguf       # default; only if some track uses the language model
    synth_model: acestep-v15-xl-turbo-Q8_0.gguf   # default
    output_format: mp3                # mp3 (default) or wav
    mp3_bitrate: 128
    inference_steps: 8
    guidance_scale: 1.0
    shift: 3.0
    solver: euler
    lm_temperature: 0.85
    lm_cfg_scale: 2.0
    lm_top_p: 0.9
    lm_top_k: 0
    lm_negative_prompt: ""
    vocal_language: en                # default for tracks that do not declare it
    vocals: female                    # default voice for tracks that do not choose their own
    style_prefix: producción analógica cálida   # prepended to the style of every track
    adapter: chinese-new-year         # one adapter (LoRA) for all tracks that do not set their own
    adapter_scale: 1.0                # its strength (0 = no effect; less than 1 = softer)
    artist: Mi nombre                 # goes into the tags of each mp3 (by default, the project name)
    cover: auto                       # one cover per song, made with the project's image model (by default, none)
    generator: heartmula              # ace-step (default), heartmula (higher quality) or diffrhythm2 (fast, English lyrics only)
```

`style_prefix` se coloca delante del `prompt` de **todas** las pistas, separado por
una coma («producción analógica cálida, balada pop con piano»), para compartir un
sonido sin repetirlo; no se añade a la letra. El manifiesto guarda el estilo ya
compuesto, y cambiar el prefijo regenera las pistas. En el estudio se edita en el
panel «Motor y ejecución».

Todo es opcional: un valor ausente no se envía al motor, que usa el suyo. Los nombres de
modelo aceptan el sufijo `.gguf` o no; siempre se envía con él
(el motor lo exige). `defaults.subject_prompt` y `defaults.negative_prompt` son para
imágenes: en música se ignoran con un aviso. `wav` produce PCM de 16 bits.

## Adaptadores (LoRA)

Un adaptador cambia el **sonido** de todas las canciones (un género, un timbre
de voz, un estilo festivo) sin cambiar el modelo: el motor lo fusiona con el
modelo de síntesis al arrancar (menos de un segundo) y después funciona a toda velocidad. Se instalan
desde **Modelos → Música** (hoy el catálogo tiene el oficial «Chinese New Year» de
ACE-Step, 88 MB) o por URL/Hugging Face, y se guardan en `models/music/adapters/`.
Un adaptador es **un fichero `.safetensors` o una carpeta** con
`adapter_model.safetensors` y `adapter_config.json` (el formato PEFT de los
oficiales); en las listas aparece una sola vez, con el nombre del fichero o de la
carpeta, y se borra de una vez.

Se eligen en el estudio (en «Motor y ejecución» para todo el proyecto, y en cada
pista para cambiarlo solo ahí) o en `scenes.yaml`:

```yaml
defaults:
  music: {adapter: chinese-new-year, adapter_scale: 0.8}
tracks:
  - id: festiva
    prompt: Festive pop with erhu and drums
    adapter_scale: 1.0          # this track, stronger
  - id: normal
    prompt: Piano ballad
    adapter_scale: 0            # this track, no adapter effect
```

La pista prevalece sobre el proyecto, y lo que no indique lo hereda (una pista que nombra
su adaptador pero no la intensidad usa la del proyecto). El adaptador solo afecta a la
síntesis: componer la letra no lo usa, y cambiarlo regenera el audio sin volver a componer.
Un adaptador que no está instalado se rechaza antes de lanzar nada,
nombrándolo. Ojo: no todos los adaptadores de la comunidad funcionan: el motor exige
que las claves de sus tensores coincidan con el modelo, y uno que no coincide se rechaza al
sintetizar con «no tensors merged (model mismatch)»; además hay que respetar el modelo base
(los de 2B no sirven para el XL, que es el modelo predeterminado: con el adaptador del catálogo, indica `synth_model: acestep-v15-turbo-Q8_0.gguf`). Por eso el catálogo solo ofrece
adaptadores verificados.

## Plantillas de estilo

Bajo la caja de estilo de cada pista (y bajo el «Estilo compartido por todas las pistas» del proyecto) hay
una lista plegada de **plantillas** por familia (Rock y pop, Electrónica, Acústica y folk, Urbana,
Jazz y blues, Cine y orquesta, Del mundo). Cada una es un texto corto en inglés, el idioma que el modelo
entiende mejor, ligado a un género («Soundtrack» añade *cinematic film score with sweeping strings, a slowly
building emotional arc and a spacious mix*; pasa el ratón por encima para verlo).

- Elegir una plantilla **añade su texto** al final del estilo, tras una coma; volver a elegirla
  lo quita. Puedes combinar varias y editar el texto a mano.
- Una plantilla aparece como elegida mientras su texto esté literalmente en el estilo:
  si lo editas, se libera sola. No hay ningún campo nuevo en el fichero: el estilo
  sigue siendo un único texto.

## Asistente: escribe la canción con IA

En el estudio, cada pista tiene **Escribir con IA**: describes la canción en
cualquier idioma («una balada triste sobre volver a casa una noche de lluvia, con
piano») y el asistente propone un **estilo en inglés** y una **letra con etiquetas**
(`[Verse]`, `[Chorus]`…) en el idioma de tu descripción. Ves la propuesta y
decides: **Usar** escribe el estilo en el prompt de la pista y la letra en su letra
(en una pista instrumental solo se propone el estilo y la letra no se toca);
**Descartar** lo deja como estaba. Nunca se aplica nada por sí solo.

Es el mismo asistente local que el de imágenes (Ollama, `qwen3:8b` por defecto,
**solo CPU**: no se usan las GPU), así que tarda unas decenas de segundos, se puede
cancelar y espera si hay una ejecución en curso para no competir por la memoria.
Desde el terminal: `veritmo assist music "<descripción>"` (con
`--instrumental` escribe solo el estilo) y mediante la API `POST /api/assist` con
`"task": "music"` (consulta `docs/http-api.md`).

**Con HeartMuLa o DiffRhythm2** la propuesta incluye además las **etiquetas** (las
únicas palabras de estilo que leen esos generadores) y la letra lleva las etiquetas de estructura
que leen, en minúsculas (`[intro]`, `[verse]`, `[chorus]`, `[bridge]`,
`[outro]`, `[inst]`, `[solo]`, `[hook]`, `[break]`, `[end]`; una que no conozcan se
elimina). Al pulsar **Usar**, las etiquetas se escriben en el campo de la pista, de modo que
se puede crear sin otro paso (el botón que las propone a partir del estilo se mantiene, y si la
propuesta no trae etiquetas el campo lo indica). DiffRhythm2 recibe la letra en inglés
(solo lee inglés) y HeartMuLa en el idioma de tu descripción.

## Extraer de un vídeo o un audio

Cada pista nueva (sin tarea) tiene el botón **Sacarla de un vídeo o audio**: eliges una
canción (un `.mp3` o `.wav`: uno que subas, una de las fuentes del proyecto o la de un
vídeo de YouTube) o un **vídeo** (`.mp4`, `.mov`, `.mkv` o `.webm`, que se guarda como
vídeo en `sources/`), y se leen **su letra, su idioma, su tempo y su tonalidad** y se
proponen un **estilo** y las **etiquetas**. Es una **propuesta que revisas**: no se
escribe nada en la pista hasta que pulsas **Aplicar**, y todo se puede editar antes.

- **La letra** la lee Whisper (whisper.cpp, `whisper-cli`) en tu máquina y **en la CPU**:
  el audio no sale de ella. Hay que instalarlo una vez (`bash scripts/get-whisper.sh`,
  consulta `docs/INSTALL.md`); sin él, el botón está desactivado y dice qué falta. Medido: unos
  10 s para 30 s de canción y unos 45 s para 3 minutos. Es una **transcripción**: una
  voz cantada se lee peor que una hablada. En una canción de 3 minutos con letra conocida
  (`cleric-ref`) el error de palabras fue del **23 %**. El asistente la ordena en secciones
  según las líneas repetidas (un bloque que vuelve es el estribillo) **sin cambiar una
  palabra**: el servidor comprueba que no hay palabras nuevas y, si el modelo las cambia,
  deja la transcripción tal como se oyó bajo una sola etiqueta y lo dice. Las secciones son
  una sugerencia: el modelo a veces se equivoca (por ejemplo, llama `[intro]` a la primera estrofa).
- **Cómo reconocer la canción** (en la misma ventana, y junto al botón de la oreja en la página Crear):
  **Whisper** (la letra y su idioma, que siempre se leen), **LAION-CLAP** (además *oye
  el sonido*: puntúa la canción frente a las etiquetas de género, ánimo e instrumento del
  vocabulario de música y entrega las mejores —3 géneros, 2 ánimos y 4 instrumentos— al asistente
  como pista; la propuesta muestra lo que oyó) y **MuQ-MuLan** (entrenado solo con música, entiende el estilo en inglés; puntúa el primer minuto frente a las mismas etiquetas con el ejecutable `diffrhythm2 classify`, en CPU, unos 6 s por canción; necesita `bash scripts/get-services.sh --only diffrhythm2` y los pesos de audio convertidos con `diffrhythm2 convert --audio`; si no, está desactivado y dice qué falta; sus pesos son CC-BY-NC, solo uso no comercial). CLAP es
  un **experimento**: en el estudio de reconocimiento separó mal los géneros, así que es una
  pista y no un veredicto. Necesita que su servicio esté arrancado en **Entorno**; si está
  parado, la opción se desactiva con un enlace. Una canción cada vez: 1 s en la GPU.
- **El idioma** se detecta donde está la voz: en hasta tres ventanas de 30 segundos de la canción que tengan
  sonido (una introducción instrumental larga no lo decide), por votación, y todo el fichero se lee después en el
  ganador; la respuesta dice con cuánta seguridad (`language_confidence`, y `language_candidates` cuando las
  ventanas no coinciden). Puedes fijarlo antes (`language`) o cambiarlo en la propuesta.
- **Separar primero la voz** (ACE-Step y solo audio, no vídeos) añade y crea una pista
  `extract` de la voz, como «Separar en instrumentos», y lee la letra de ella. Es una
  generación en GPU con el modelo SFT (unos 8 s por minuto de canción). **Casi nunca
  hace falta**: en la prueba `cleric-ref` (3 minutos, con instrumentos) el error fue del 23 %
  leyendo la canción tal cual y del 22 % desde la voz separada. Está desactivado por defecto.
- **El tempo y la tonalidad** los calcula el propio servidor (sin modelos ni GPU) a partir de
  toda la canción. Son **estimaciones**: el tempo se da junto con su mitad y su doble por si
  el acierto está una octava desplazado, y la tonalidad puede salir como su relativa. Medido con 32 canciones
  generadas aquí con un tempo y una tonalidad pedidos: el tempo fue correcto (o salió a la mitad o al
  doble) en 28 y exacto en 23; la tonalidad, exacta en 23 y relativa en 3 («pedido» es lo que
  se le dijo al generador, que no siempre cumple). Sin un pulso o una tonalidad claros
  salen vacíos. Con ACE-Step se escriben en `bpm` y `keyscale` si dejas la casilla marcada;
  HeartMuLa y DiffRhythm2 no los usan, así que solo se muestran. El compás no se mide.
- **Describir la imagen** (solo vídeos): un modelo de visión (el mismo de «Describir una
  referencia», con todas sus salvaguardas, incluida la de que una persona que parece menor
  borra el fichero) describe unos cuantos fotogramas. Se muestra y se puede copiar, pero **no se
  escribe en la pista**.
- **Lo que sabes de la canción** (género, instrumentos, ánimo) se envía al asistente
  junto con la letra y las mediciones. El estilo se deduce de ello: el servidor quita del estilo y
  de las etiquetas cualquier instrumento que ni tú ni la imagen hayáis mencionado.
- Sin el asistente, la propuesta se reduce a la transcripción, el idioma, el tempo y la
  tonalidad (el estilo y las etiquetas necesitan el asistente). Una fuente sin palabras se
  avisa y se ofrece la opción de **marcar la pista como instrumental** (solo si la marcas).

Usa solo material sobre el que tengas los derechos. Mediante la API: `POST /api/projects/{id}/transcribe`
y `POST /api/projects/{id}/measure` (consulta `docs/http-api.md`).

## Motor: programas o servidor

Por defecto cada fase arranca su propio programa (`ace-lm`, `ace-synth`) y los modelos se
cargan y se liberan cada vez. Con `engine: server` la ejecución arranca **un solo
`ace-server`** (solo en `127.0.0.1`, puerto libre, uno por GPU en uso), le envía
los mismos trabajos y lo detiene cuando termina, falla o se cancela:

```yaml
defaults:
  music:
    engine: server        # cli (default) | server
    keep_loaded: true     # server only (default true): models stay resident between jobs
```

Las peticiones, la caché, las semillas, las variantes, los adaptadores, los
covers (el audio de origen viaja con el trabajo), el manifiesto y los eventos son
los mismos: cambiar de motor no invalida la caché. Con `server` solo hace falta `ace-server`
(que `scripts/build-acestep.sh` instala junto a los otros dos
programas), no `ace-lm` ni `ace-synth`.

Lo que se gana, medido en una RTX 5060 Ti con el DiT turbo y una canción de 30 s:

| Motor | Composición (LM) | Síntesis |
|---|---|---|
| Programas | ~2,7 s | ~3,2 s |
| Servidor sin `keep_loaded` | ~2,8 s | ~3,2 s |
| Servidor con `keep_loaded` | ~2,5 s | ~1,2 s |

Es decir, unos 2 s por canción, a cambio de **tener el modelo de lenguaje y el
modelo de síntesis en la GPU a la vez durante toda la ejecución**: con el LM 1,7B los picos
medidos suman unos 12,8 GB, más de lo que tiene una tarjeta de 12 GB. Sin
`keep_loaded` el servidor intercambia modelos como los programas y no gana nada.
Compensa con muchas pistas o variantes; con una sola canción, no. Con
el servidor residente no se reserva RAM por fase.

**Covers, repaint y extract con el servidor residente** necesitan además unos 3 GB
para codificar el audio de origen (medido con un origen de 20 s en una tarjeta
de 16 GB: sin sitio, el trabajo falla con `out of memory`). Si ocurre, el error lo dice
y sugiere `keep_loaded: false` (o `engine: cli`); toda la ejecución funcionó con
`keep_loaded: false`. Si el servidor falla, el mensaje incluye sus últimas líneas.

## Generador HeartMuLa (opcional)

[HeartMuLa](https://github.com/HeartMuLa/heartlib) (licencia Apache 2.0) es un segundo generador de canciones: a cambio de ser unas diez veces más lento que ACE-Step, las canciones suenan mucho mejor (voces, instrumentos y estructura). Es un **servicio .NET** (`bin/services/heartmula`) con el que veritmo habla por HTTP, igual que habla con Ollama: si lo tienes en esta máquina lo usa, si no puedes apuntarlo al de otra máquina, y si no hay ninguno **la opción ni siquiera aparece** en el proyecto de música.

```yaml
defaults:
  music:
    generator: heartmula        # default: ace-step
tracks:
  - id: boda
    prompt: Warm acoustic wedding song with piano and a soft female voice   # still the style, for the title and the cover art
    tags: piano,acoustic,wedding,romantic,female                            # what HeartMuLa reads
    duration_seconds: 60
    seed: 7
    lyrics: |-
      [Verse]
      ...
```

**Qué hace de otra manera.** HeartMuLa no lee el estilo largo, solo la letra y unas pocas **etiquetas** cortas (`tags`, obligatorias en cada pista; el estudio las propone a partir del estilo con el asistente y se pueden editar). Cuando las propone el asistente, las elige de un **vocabulario** de 109 etiquetas en siete categorías (género, ánimo, instrumento, tempo, voz, época y producción, escritas como en el diccionario del modelo: `hip-hop`, `lo-fi`, `synth`…) y el servidor descarta las que no están en él; a mano puedes escribir las que quieras, porque HeartMuLa las lee como texto libre. Consulta [docs/ASSISTANT.md](ASSISTANT.md#songs-style-tags-and-lyrics-for-each-generator). No ejecuta la fase `compose`: todo el trabajo es una síntesis por variante, con su semilla. La canción vuelve como WAV y pasa por los mismos pasos que cualquier otra (mp3, limitador y volumen, etiquetas del fichero y carátula, mezclador, vídeo musical). Dura lo que dura la letra: `duration_seconds` es solo el tope (más un margen; 240 s si no lo indicas).

**Lo que no puede hacer** (el estudio lo oculta; un `scenes.yaml` escrito a mano falla o avisa): las tareas (`cover`, `repaint`, `extract`, extender, repintar una sección y separar en instrumentos), la referencia (`reference`) y las pistas sin letra o instrumentales son **errores**; `bpm`, `keyscale` y `timesignature` se ignoran con un aviso.

**Qué se necesita.** Dos cosas (el instalador, `bash scripts/install.sh`, compila el servicio a partir de la primera):

1. El servicio, compilado con `bash scripts/get-services.sh` (se requiere el SDK de .NET).
2. Los pesos (unos 21 GB): se instalan desde el panel (**Modelos**, pestaña **Música**, entrada de catálogo «HeartMuLa») en `models/music/heartmula/`.

Y una GPU con unos 10,5 GB libres: el orquestador elige la que tenga más memoria libre (o la que indiques con `--gpu`) y, si ninguna llega, la ejecución falla diciendo cuánta tiene cada una. **El servicio lo arrancas tú** desde la pantalla **Entorno**, panel «Servicios de música» (`vt-heartmula`, escucha solo en `127.0.0.1`), con el botón **Iniciar** y la tarjeta que prefieras, y se mantiene activo entre canciones hasta que lo detienes con **Parar**: ni una ejecución ni apagar el servidor lo detienen. Si lanzas una ejecución desde la aplicación con el servicio parado, se rechaza de inmediato (422 `engine_not_running`) y el estudio avisa, con el enlace a Entorno, y desactiva el botón de crear. Con la línea de comandos sin servidor (`veritmo escenas.yaml`) el comportamiento es el de siempre: arranca el servicio al principio de la ejecución y lo detiene al final, tanto si falla como si se cancela, salvo que ya estuviera activo. Por dentro, libera la GPU tras cada canción.

**En otra máquina.** Si el ordenador no tiene GPU suficiente, ejecuta el servicio en otro (compílalo allí con `scripts/get-services.sh`; arráncalo con `HEARTMULA_HOST=0.0.0.0` y una clave en `HEARTMULA_TOKEN`: si no se le dice, solo escucha en su propia máquina, y sin clave no arranca en otra dirección) e introduce su dirección y la clave en **Configuración › Generador de música HeartMuLa**, con «Probar» para comprobarlo. Una dirección que no sea esta máquina es «externa»: la letra y las etiquetas de tus canciones **se envían allí**, y para guardarla tienes que marcar que aceptas enviarlas a esa dirección (se te pregunta una vez por dirección). Con una dirección guardada se usa siempre esa y no se arranca el servicio local; si esa dirección no responde, la opción desaparece del proyecto (el motivo se muestra en Configuración).

**En el estudio.** El panel «Motor y ejecución» muestra el selector de **Generador** (ACE-Step o HeartMuLa) solo cuando hay uno disponible; si falta algo local (el servicio o los pesos) aparece un aviso con dónde instalarlo, y si el problema es que la dirección externa no responde no se muestra nada. Al elegir HeartMuLa, los controles del modelo de lenguaje, la calidad, el motor y los pasos desaparecen, y cada pista cambia la referencia, la tonalidad, el compás y el bpm por el campo **Etiquetas** (con un botón que las propone a partir del estilo). Una pista que ya tenía una referencia sigue mostrando ese selector, con un aviso, para que puedas quitarla.

**Caché y semillas.** La clave de una canción incluye el generador, la letra, las etiquetas, la semilla, la duración máxima y el muestreo; cambiar cualquiera la rehace, y los proyectos de ACE-Step conservan la suya. Como el modelo no tiene semilla propia, el servicio fija la que se le envía: la misma semilla y la misma letra empiezan igual.

**Rendimiento medido** (canción de unos 2 minutos): en la RTX 5060 Ti de 16 GB, 109 s de canción en 123 s; en la RTX 4070 de 12 GB, 116 s en 100 s con un pico de 10 GB. ACE-Step hace 110 s en unos 22 s. Una canción de 60 s tardó 74 s en la 4070 y 78 s en la 5060 Ti.

## Generador DiffRhythm2 (opcional)

[DiffRhythm2](https://github.com/ASLP-lab/DiffRhythm2) (ASLP-lab, licencia Apache 2.0, 1.000 millones de parámetros; **ojo: descarga los pesos de MuQ-MuLan y MuQ, que son CC-BY-NC 4.0, no comerciales**) es un tercer generador de canciones, con el mismo patrón que HeartMuLa: es un **servicio .NET** (`bin/services/diffrhythm2`) con el que veritmo habla por HTTP y se elige con `defaults.music.generator`. Hace una canción completa con la letra alineada a partir de la letra con etiquetas de estructura y unas pocas palabras de estilo, y es mucho más rápido que HeartMuLa.

```yaml
defaults:
  music:
    generator: diffrhythm2      # default: ace-step
    # dr2_cfg_strength: 2.0     # optional: the model's guidance (0,5 to 10; default 2,0)
    # dr2_steps: 16             # optional: the sampling steps (4 to 64; default 16)
tracks:
  - id: noche
    prompt: Warm pop song with piano     # still the style, for the title and the cover art
    tags: pop,piano,bass,drums,warm      # what DiffRhythm2 reads (it is passed as «pop, piano, bass, drums, warm»)
    vocal_language: en
    lyrics: |-
      [verse]
      Walking down the empty street tonight
      [chorus]
      Take me home, take me home
```

**Qué hace.** Una canción de unos 2 minutos y medio tarda unos 30 segundos y el pico de memoria es de unos 7,8 GB de GPU (cabe en una tarjeta de 12 GB). `duration_seconds` es solo el **tope** (más 15 s de margen, nunca más de 210 s): el modelo termina cuando acaba la letra. Las etiquetas de estructura que conoce son `[start]`, `[intro]`, `[verse]`, `[chorus]`, `[bridge]`, `[outro]`, `[inst]`, `[solo]`, `[hook]`, `[break]` y `[end]`; el servicio las pasa a minúsculas, descarta las demás y añade `[start]` si falta. La canción es estéreo a 48 kHz, pero el estéreo es falso: el canal derecho es el izquierdo, más bajo y con 10 ms de retraso. El modelo no tiene semilla propia: el servicio fija la que se le envía, y la misma semilla da la misma canción.

**Lo que no puede hacer** (el estudio avisa y oculta esos controles; un `scenes.yaml` escrito a mano falla o avisa):

- **Solo letras en inglés.** El conversor de letra a fonemas cubre solo inglés y chino: una letra en español sale mal pronunciada. Una pista con otro `vocal_language` (o con la letra detectada como otro idioma) es un **error**. Con este generador el estudio solo ofrece «Inglés» como idioma de la voz.
- **Sin instrumentales**: una pista sin letra o con `instrumental` es un error.
- **No transforma canciones ni usa referencias**: las tareas (`cover`, `repaint`, `extract`, extender, repintar una sección y separar en instrumentos) y `reference` son errores. (El modelo acepta un audio de referencia de 10 s como estilo; esta versión no lo usa.)
- `bpm`, `keyscale`, `timesignature` y `vocals` se ignoran con un aviso; el modelo de lenguaje de ACE-Step no se ejecuta.

**Qué se necesita.** Lo mismo que HeartMuLa, con otro servicio y otros pesos:

1. El servicio, compilado con `bash scripts/get-services.sh` (se requiere el SDK de .NET).
2. Los pesos (unos 9,5 GB: el modelo, su decodificador, dos modelos MuQ y un codificador de texto) en `models/music/diffrhythm2/`, desde el panel (**Modelos**, pestaña **Música**).
3. Una GPU con unos 8 GB libres.

**En otra máquina.** Igual que con HeartMuLa: ejecuta el servicio en otro ordenador (compílalo allí con `scripts/get-services.sh`; arráncalo con `DIFFRHYTHM2_HOST=0.0.0.0` y una clave en `DIFFRHYTHM2_TOKEN`) e introduce su dirección y la clave en **Configuración › Generador de música DiffRhythm2**, con «Probar». Una dirección que no sea esta máquina es «externa»: la letra y el estilo de tus canciones **se envían allí**, y para guardarla tienes que aceptarlo. Con una dirección guardada no se arranca el servicio local.

**En el estudio.** El selector de **Generador** ofrece DiffRhythm2 cuando está disponible (si falta algo local, un aviso dice dónde instalarlo). Al elegirlo aparece un aviso con lo anterior, y desaparecen el idioma que no sea inglés, el interruptor de instrumental, la voz, las tareas, la referencia, el bpm, la tonalidad, el compás, «Extender», «Repintar esta parte» y «Separar en instrumentos» (una línea en los resultados explica que eso lo hace ACE-Step); queda lo que sí puede usar: la onda de cada canción, las variantes, los favoritos, las mezclas con su normalización, el vídeo musical y la biblioteca. Las pistas que ya tenías y que este generador no puede hacer (en español, instrumentales, con tareas) **no se tocan**: el estudio las lista para que decidas.

**Caché.** La clave de una canción incluye el generador, la letra, las etiquetas, la semilla, la duración máxima, la guía y los pasos; los proyectos de ACE-Step y HeartMuLa conservan la suya.

## Generadores de audio.cpp: ACE Music, YuE2 y Stable Audio 3 (opcional)

Tres generadores más corren sobre [audio.cpp](https://github.com/0xShug0/audio.cpp) (Apache 2.0), un proceso `audiocpp_cli` por canción, en la tarjeta de la ejecución, sin servicio ni contenedor. Se eligen con `defaults.music.generator` y cada uno tiene sus pesos en una carpeta de `models/music` (así los programas de ACE-Step no los ven):

| `generator` | Qué hace | Pesos (pantalla Modelos, pestaña Música) | Medido (RTX 4070 / RTX 5060 Ti) |
|---|---|---|---|
| `ace-music` | Canciones con letra, en muchos idiomas, o instrumentales, de hasta 10 minutos: **ACE Music V1 Flash** | `models/music/ace-music/` (6,8 GB Q8, el recomendado; 4,9 GB Q4 pierde parte de la letra) | canción de 60 s en 25 / 30 s, 8 GB de VRAM |
| `yue2` | Canciones con letra en secciones (`[Verse]`, `[Chorus]`) y la **partitura ABC** que el modelo escribe antes del audio: **YuE2-3B** | `models/music/yue2/` (4,5 GB: modelo, VAE y cuatro ficheros de configuración) | una canción en 12 / 19 s, 4,6 GB de VRAM |
| `stable-audio` | Instrumentales, bucles, texturas y efectos de sonido de hasta 120 s (380 s con el modelo medium): **Stable Audio 3** | `models/music/stable-audio/` (1,7 GB música small, 1,7 GB efectos small, 3,6 GB medium) | 60 s en 2 s, de 1,1 a 1,5 GB de VRAM |

```yaml
defaults:
  music:
    generator: yue2        # ace-music, yue2 o stable-audio
    # cot: full            # solo yue2: full (por defecto, escribe antes la partitura), melody u off
    # kind: music          # solo stable-audio: music (por defecto) o sfx (efectos de sonido)
tracks:
  - id: cancion
    prompt: indie pop
    tags: english,indie pop,acoustic guitar,warm vocal   # lo que yue2 lee como estilo
    lyrics: "[Verse]\nSoft morning light is touching the window."
    seed: 42
```

- **Qué lee cada uno.** `ace-music` lee `prompt` (la descripción), `lyrics` (vacía o `instrumental: true` para un instrumental), `vocal_language` y `duration_seconds` (un tope: una canción puede acabar antes). `yue2` lee `lyrics` (obligatoria: no hace instrumentales) y `tags` o `prompt` como estilo; la duración es la que el modelo decide escribir. `stable-audio` lee `prompt` y `duration_seconds` (30 s si falta); el modelo lo elige `kind`, y una pieza de más de 120 s va al modelo medium si está instalado.
- **Qué no hacen.** Ninguno hace covers, continuaciones ni una canción a partir de una referencia (`task` y `reference` son errores que nombran el campo), y `bpm`, `keyscale` y `timesignature` se ignoran con un aviso. Solo `stable-audio` repinta: `task: repaint`, un `source`, `repaint_start` y `repaint_end` rellenan ese tramo del origen, y el resultado dura lo que el origen.
- **La partitura de `yue2`.** Con `cot: full` o `melody` la partitura ABC de la canción se exporta a su lado (`out/<proyecto>/<pista>.abc`) y la nombra la entrada del manifiesto (`score`).
- **Qué anota el manifiesto.** `synth_model` es el fichero que hizo la canción, con su carpeta (`yue2/yue2-3b-q8_0.gguf`); `GET /api/library?generator=` filtra por `ace-music`, `yue2` o `stable-audio`.
- **Instalación.** `bash scripts/build-audiocpp.sh` (o `veritmo setup`, funciones de música) compila `bin/audiocpp_cli`; el informe del entorno lo lista y, en `music_engines`, los ficheros instalados de cada generador.
- **Licencias, léelas antes de aceptar.** Cada modelo pide una aceptación explícita (`accept_licence`) y ninguno viene preseleccionado. **ACE Music V1 Flash**: gratis también para uso comercial por debajo de 500.000 USD de ingresos anuales; ofrecerlo a otras personas como servicio de generación de música exige una licencia escrita de ACE Music sea cual sea el ingreso (el informe del entorno avisa si está instalado y el servidor responde a otros hosts); un producto que lo use muestra «ACE Music» enlazado a acemusic.ai. **YuE2**: CC BY-NC 4.0, **solo uso no comercial**. **Stable Audio 3**: Stability AI Community License (gratis por debajo de 1 M USD tras registrarse). Ver [MODEL_LICENCES.md](MODEL_LICENCES.md).

## Semillas y variantes

- Con una `seed` explícita, la variante *i* (empezando en 0) usa `seed + i`.
- Sin `seed`, el orquestador sortea una semilla aleatoria de 32 bits por variante y
  **la registra en `manifest.json`**. La misma semilla alimenta el modelo de
  lenguaje y la síntesis.
- Las variantes de una pista se generan una detrás de otra.
- **Compara y quédate con una.** Cuando una pista tiene varias variantes ya creadas, el
  estudio muestra un reproductor **Comparar variantes** con un botón por variante: al
  pasar de una a otra continúa desde el mismo segundo (y sigue sonando si estaba sonando). Cada
  variante tiene **Quedarme con esta**: pide confirmación, deja la pista con la semilla de
  esa variante y una sola variante (`seed: <la suya>`, sin `variants`), pasa a la
  primera variante las pistas de la mezcla que sonaban con esa, **quita las que usaban otra**, guarda y
  vuelve a crear la pista. Es inmediato porque no se genera nada: una ejecución reutiliza de la
  caché cualquier canción hecha con exactamente las mismas entradas, aunque se
  guardara con otro nombre, de modo que sale la misma canción que elegiste (el motor no
  siempre da la misma dos veces). Al terminar, la ejecución **borra los ficheros de las demás
  variantes** (`<id>_v1.mp3`, `<id>_v2.mp3`…): en general, una ejecución borra los ficheros que el
  manifiesto anterior atribuía a una pista que ha vuelto a procesar y que ya no produce
  (nunca los de otras pistas ni los de una pista que no se procesa con `--only`).

## Favoritos

Cada canción creada tiene una estrella para marcarla como favorita. La marca se guarda en
el proyecto (`favorites` en `scenes.yaml`, una lista de `{ track, seed }`), de modo que
hay que guardar como con cualquier cambio. Se identifica por la pista y la **semilla** con la que
se hizo, no por el número de variante: sigue marcada si la pista cambia cuántas
variantes hace (por ejemplo, cuando te quedas con una). Si renombras una pista, sus
favoritos la siguen; si la quitas, se van con ella. Un favorito de una pista que ya no
existe solo avisa al validar. Ninguna ejecución lee los favoritos.

Una pista con algún favorito lleva una estrella junto a su nombre; cuando hay favoritos
aparece **Solo con favoritas**, que deja en la lista solo esas pistas; y el menú «Añadir
pista» del mezclador pone primero las canciones favoritas, con una estrella.

## La mejor toma de una pista

Una pista con `variants: 3` hace tres tomas una al lado de otra (`ballad_v1`, `ballad_v2`, `ballad_v3`). Para decir cuál es la mejor:

```yaml
tracks:
  - { id: ballad, prompt: ..., variants: 3, best: 2 }   # desde 1, como la variante de un clip de mezcla
```

- **`PUT /api/projects/{id}/songs/{track}/best`** con `{"variant": 1}` escribe `best` en la definición de la pista (la ruta cuenta desde 0, como las demás rutas de una canción; el YAML desde 1). No borra nada.
- Una pista sin `best` tiene la primera toma como mejor. Desde ahí **un clip de mezcla sin `variant`** (`- track: ballad`), una fuente de tarea `song:ballad` sin ella y los listados (`GET /api/library` la marca con `best: true`) usan esa toma. Un clip que nombra una `variant` usa esa.
- **`POST /api/projects/{id}/songs/{track}/{variant}/keep`** con `{"confirm": true}` se queda con esa toma y **borra las demás** (su audio, su carátula si ninguna otra canción la usa y su entrada del manifiesto). La toma que se queda **conserva su número y su fichero** (no se renumera nada) y la definición recibe `best` y `keep: true`, así que una ejecución hace solo esa toma y las borradas no vuelven. Los clips de mezcla que apuntaban a una toma borrada pasan a la que se queda; la respuesta lista las mezclas tocadas (`mixes: [{id, clips}]`) y se renderizan de nuevo en su siguiente ejecución. Sin `confirm: true` es un `400`; `404` para una toma que nunca se hizo; `409` mientras el proyecto tiene una ejecución activa o en cola.

## Etiquetas y carátula

Todo **mp3** sale **etiquetado** (ID3v2.3, escrito por el programa, sin tocar el audio): título (`title` de
la pista, o su `id`), artista (`defaults.music.artist`, o el nombre del proyecto), álbum (el nombre del
proyecto), número de pista, el estilo final como comentario y la **letra cantada** (con acentos y símbolos).
Un `wav` no se etiqueta.

Con `defaults.music.cover: auto` cada canción tiene además una **carátula**: una imagen cuadrada
(`defaults.resolution`, 768x768 si no indicas nada) hecha con el modelo de imagen del proyecto
(`defaults.model` o `defaults.model_set`, con sus `steps` y `sampler`) a partir del estilo de la pista
(más el `style_prefix`). La semilla sale de la de la pista (o de su id), de modo que la misma pista da siempre
la misma carátula y la caché la reutiliza (fase `cover`, unos 20 s por canción con IntoRealism en una 5060 Ti;
una por pista aunque tenga varias versiones). La carátula va **dentro del mp3** y se copia en
`out/<project>/<id>.png` junto a la canción. Una pista puede traer la suya (`cover: mi.png`, una imagen de
`sources/`, usada tal cual) o desactivarla (`cover: off`). Si la imagen no se puede hacer (falta de memoria,
por ejemplo) la canción se crea igualmente, sin carátula, y un aviso (`warn`) lo dice.

## Biblioteca de canciones

La pantalla **Biblioteca** (`/library`) reúne las canciones de **todos los proyectos de música** (las del `manifest.json` de cada uno que siguen en disco, las más recientes primero). Se pueden **buscar** (título, proyecto, pista, estilo, tonalidad y letra; sin distinguir mayúsculas ni acentos, y todas las palabras a la vez), filtrar por proyecto y por estrellas mínimas y ordenar por fecha, estrellas o título. Cada canción tiene un reproductor, **de 1 a 5 estrellas** (pulsar la misma otra vez las quita), un corazón si es favorita en su proyecto y un menú para añadirla a **listas de reproducción**. Una lista conserva su orden (se sube y se baja canción a canción) e ignora las canciones que ya no existen. **Reproducir todo** recorre lo que muestra la lista (con sus filtros) canción tras canción, con anterior, siguiente y parar.

Las canciones, sus estrellas y las listas son filas de la base de datos del servidor (consulta [DATA_STORE.md](DATA_STORE.md#the-song-library-in-the-database)): una canción se escribe cuando termina una ejecución de su proyecto, de modo que la biblioteca no abre ninguna carpeta. Las estrellas y listas que se guardaban en `projects/.library.json` se importan cuando arranca el servidor. Una canción se identifica como los favoritos: `proyecto/pista/semilla`. API: `GET /api/library` (canciones, estrellas y listas), `PUT /api/library/meta` (sustituye estrellas y listas; hasta 200 listas de 2000 canciones), `GET /api/library/songs` (por páginas, con búsqueda y filtros), `PUT /api/library/songs/{key}/rating`, las listas una a una bajo `/api/library/playlists` y `POST /api/library/rescan` para audio añadido o quitado a mano.

## Varias canciones a la vez (2 o más tarjetas)

Con 2 o más tarjetas gráficas, una ejecución de música que no fija una GPU usa **todas las que caben una canción** (9 GB o más) y hace una canción en cada una a la vez; el servidor lo decide al lanzar. Una ejecución de una sola canción (o restringida a una con `only`) usa la tarjeta con más memoria, como siempre; si fijas la GPU a mano, se respeta lo que indiques. Medido con 4 canciones instrumentales de 60 s (RTX 4070 12 GB + RTX 5060 Ti 16 GB): **43 s con una tarjeta, 20 s con las dos**. La unidad es la canción, no la versión: una sola canción con 4 versiones sigue haciendo sus versiones una tras otra. **Soy un vago** lo tiene en cuenta en su estimación.

## Igualar el volumen de las canciones

`defaults.music.loudness_lufs` (entre −30 y −8; −14 es el nivel de las plataformas de música) iguala la sonoridad integrada de **cada canción al exportarla**: se mide, se aplica la ganancia que falta (como máximo ±12 dB) y pasa por el mismo limitador de picos que el resto; el mp3 se codifica una vez más con el mismo `mp3_bitrate`. Una canción que ya está a 0,3 dB del objetivo no se toca. La síntesis en caché no cambia, de modo que cambiar el objetivo no regenera nada: solo rehace la exportación. El manifiesto guarda por canción `loudness_from` (los LUFS que tenía) y `loudness_gain` (los dB aplicados). Sin ajuste, cada canción sale como la hace el motor. El estudio lo ofrece en «Motor y ejecución» y **Soy un vago** lo fija en −14.

## Revisión automática de cada canción

Al exportar una canción se mide con ffmpeg (menos de un segundo) y el resultado va a la entrada de `manifest.json` como `check`: `peak_db`, `lufs` y `issues` (vacío si todo va bien). Cada problema es un `{code, detail}` y además sale como aviso de la ejecución:

| `code` | Cuándo |
|---|---|
| `clipping` | el pico supera −0,3 dBFS |
| `silence` | hay un silencio (< −50 dB) de 4 s o más, en cualquier punto |
| `quiet` / `loud` | la sonoridad integrada está por debajo de −24 LUFS o por encima de −8 LUFS |
| `duration` | la duración real se desvía más de un 15 % de la pedida |

El estudio muestra la sonoridad junto a cada canción y los problemas con un aviso. Una canción que no ha cambiado desde la ejecución anterior (mismo fichero y mismo `sha256`) conserva su revisión sin volver a medirse. Sin ffmpeg no hay revisión y la canción se crea igualmente.

## Vídeo musical: el vídeo de una canción

Cada canción exportada puede convertirse en un **proyecto de vídeo** (botón «Crear vídeo musical» en los resultados, o la API
`POST /api/projects/{id}/videoclip/plan` y `/videoclip`):

- La canción se divide en **planos**: la letra se separa por sus etiquetas (`[Verse]`, `[Chorus]`...), cada sección recibe
  el tiempo que le corresponde según el texto que canta (una sección sin letra, como una introducción, pesa un par de líneas; una
  canción instrumental se corta en partes iguales) y se corta en planos de unos `shot_seconds` (6 por defecto, nunca más de 60 planos).
  Cada plano lleva las líneas de letra que cubre y un movimiento de cámara (`zoom_in`, `pan_left`, `zoom_out`, `pan_right`;
  más fuerte en el estribillo).
- **Los cortes siguen a la canción.** El texto da una primera estimación de dónde empieza cada sección; después se
  lee el audio (ffmpeg, la envolvente de volumen cada 0,25 s) y cada corte entre secciones se mueve al cambio de volumen más claro
  cerca de esa estimación (hasta 8 s o un tercio de la más corta de las dos secciones; solo si el cambio alcanza el 25 % del
  volumen medio a su alrededor, para no perseguir ruido). Así el estribillo entra en el plano justo donde la canción sube.
  La respuesta del plan indica `sections` y `aligned_cuts` (cuántos cortes se movieron); sin ffmpeg, o sin cambios claros,
  los cortes siguen el texto. Medido en dos canciones de 7 secciones (160 y 180 s): se movieron 5 de los 6 cortes de cada una,
  y en esos el volumen cambia entre 3 y 9 dB a ambos lados del nuevo corte.
- La imagen de cada plano la escribe el **asistente** (Ollama en CPU) en un solo lote por cada 8 planos, con un aspecto común
  (`subject_prompt`) para que el personaje no cambie; si no puede, cada prompt sale del estilo de la canción y de sus líneas
  y la respuesta lleva un aviso.
- El proyecto de vídeo lleva una escena muda por plano (`silence_seconds` = su duración más el fundido que se
  come la siguiente, de modo que el vídeo termina donde la canción: medido con ffprobe, 60,08 s de vídeo para 60,05 s de canción),
  `transition_seconds` entre escenas y la canción copiada en `sources/song.mp3` como `bgm` con **`song_master: true`**: la canción es la maestra del sonido del vídeo, y sale intacta (consulta [la canción como maestra](#la-canción-como-maestra-del-sonido)).
  Los modelos y la resolución los elige **Soy un vago** según el tiempo que estés dispuesto a esperar.
- **Animar los planos**: ninguno (imágenes fijas con movimiento de cámara), **solo los del estribillo** (las secciones cuya etiqueta contiene Chorus, Hook, Estribillo o Coro; la opción está desactivada si la canción no tiene ninguna) o todos. Se escribe como `animate: true` en las escenas elegidas, y el tiempo que estima **Soy un vago** cuenta solo las animaciones que existen.

## Artefactos de salida

Todo termina en `out/<project>/`:

| Artefacto | Ruta |
|---|---|
| Audio (1 variante) | `out/<project>/<id>.mp3` (o `.wav`) |
| Audio (N variantes) | `out/<project>/<id>_v<N>.mp3` (`N` empieza en 1) |
| Carátula (si la hay) | `out/<project>/<id>.png` (o la extensión de tu imagen) |
| Manifiesto | `out/<project>/manifest.json` (`mode: "music"`, escritura atómica) |

Cada entrada del manifiesto registra: `track_id`, `variant`, `effective_seed`,
`lm_seed`, `use_lm`, el `caption` final, `lyrics_requested` y `lyrics_sung` (la que
realmente se cantó, por si el modelo de lenguaje la cambió), bpm, tonalidad,
compás, idioma, `duration_seconds` (la pedida), `audio_seconds` (la del fichero),
los modelos, todos los parámetros enviados al motor (`params`), `title`, `cover` (la imagen exportada), `file` y `sha256` (el
hash del fichero, para que una mezcla sepa si la canción se ha vuelto a crear). Cada
mezcla registra además sus `inputs`: los ficheros que leyó y su hash.

> La duración real del audio sigue los códigos generados por el modelo de lenguaje,
> no siempre el campo `duration_seconds`: una pista pedida a 30 s salió una vez a
> 50 s. Por eso el manifiesto guarda ambas.

## Partir de una canción: cover, repaint y extract

Una pista puede transformar una canción que ya existe en lugar de crear una
nueva. Se indica con `task` y un `source`: un `.mp3` o `.wav` de la carpeta
`sources/` del proyecto (el nombre del fichero, no una ruta).

```yaml
tracks:
  - id: balada_jazz
    prompt: Jazz piano cover with brushed drums and walking bass
    task: cover               # cover | cover-nofsq | repaint | extract
    source: balada.mp3
    cover_strength: 0.6       # cover only: 0 = free, 1 = follows the source
  - id: estribillo_nuevo
    prompt: Same song, bigger chorus with strings
    task: repaint
    source: balada.mp3
    repaint_start: 40         # seconds; the end defaults to the end of the audio
    repaint_end: 65
  - id: solo_voz
    prompt: Isolated vocals
    task: extract
    source: balada.mp3
    stem: vocals              # vocals, backing_vocals, drums, bass, guitar, keyboard,
                              # percussion, strings, synth, fx, brass, woodwinds
```

| Tarea | Qué hace |
|---|---|
| `cover` | La misma canción en otro estilo; el modelo la reinterpreta libremente. |
| `cover-nofsq` | Un cover que se mantiene cerca de la melodía y la estructura originales (el origen se pasa también como referencia de timbre). |
| `repaint` | Regenera una sección (`repaint_start`–`repaint_end`) y conserva el resto. Un inicio negativo o un final más allá del audio la extiende. |
| `extract` | Aísla la voz o un instrumento (`stem`). Necesita un modelo de síntesis que no sea turbo (el SFT del catálogo). |

Reglas:

- Las pistas con tarea **no usan el modelo de lenguaje** (`use_lm` se ignora con un aviso): el origen aporta la estructura y la duración, de modo que `duration_seconds` no se acepta.
- Un campo propio de otra tarea se rechaza, no se ignora (`cover_strength` solo con covers, `repaint_*` solo con repaint, `stem` solo con extract).
- `lego` y `complete` no están soportados (necesitan el modelo base).
- Las variantes, la semilla, el adaptador y el formato funcionan como en una canción nueva.
- La caché de `synth` incluye el **contenido** del origen: sustituir el fichero por otro con el mismo nombre vuelve a sintetizar.
- El manifiesto registra `task` y `source` en cada entrada.

**Extender una canción.** Un `repaint` con `repaint_end` más allá del final del audio
lo extiende: eso es lo que hace el botón **Extender** de cada canción creada. Pide los segundos que
añadir (de 5 a 180, 30 por defecto), copia la canción en `sources/` y añade una pista
`<id>_larga` con `task: repaint`, `repaint_start` 4 s antes del final (para que la
unión no se note) y `repaint_end` = duración + los segundos pedidos. La pista nueva
parte del mismo estilo y de la letra que se **cantó** (o la tuya si no hay), sin
guardar: añade los versos que continúan y crea la pista. Medido: una canción de 30 s con
`repaint_start: 26` y `repaint_end: 60` salió a 60 s. Lo que se repinta lo decide el
modelo; no está garantizado que la continuación conserve el estribillo o la melodía, y
conviene probar más de una semilla.

**La onda de cada canción.** En los resultados cada canción se dibuja como una onda,
con los picos que da `GET /api/projects/{id}/peaks` (600 barras por fila; 1200 en el
selector de sección), una línea que sigue al reproductor y la parte ya escuchada más clara; un clic
salta a ese segundo. Los picos se piden cuando la fila entra en pantalla, de cuatro en
cuatro, y se recuerdan por fichero y hash (una canción regenerada se vuelve a pedir; un
fallo no se repite). Una canción cuyos picos no se pueden leer conserva el reproductor y no muestra
onda. Los proyectos ocultos por el modo de contenido responden 404 a los picos
como cualquier otra ruta.

**La sección de un repaint, en la onda.** Para una pista con `task: repaint` el origen se
dibuja con su reproductor y se arrastra una sección que rellena `repaint_start` y
`repaint_end` (décimas de segundo). Los extremos son controles manejables con el teclado (flechas 0,1 s,
Mayús 1 s, Inicio y Fin), un botón reproduce solo la sección, y con un `bpm` en la pista la
sección se ajusta al pulso (Alt: al compás; el pulso viene de `beat_offset`). Los campos
numéricos siguen ahí y mueven la sección; un final más allá del audio se conserva y se dibuja
hasta el final.

**Repintar esta parte** (botón en cada canción creada) abre la onda,
copia la canción en `sources/`, añade una pista `<id>_repintado` con esa sección, el estilo y
la letra que se cantó, la guarda y **la crea enseguida**, por separado (una ejecución con `only`
de esa pista; las demás canciones no se tocan). **Separar en instrumentos**
(en cada canción creada y en el origen elegido de una pista) añade una pista `extract`
por cada parte marcada (`<canción>_<parte>`, todas con el mismo origen), guarda el proyecto y las
crea **una tras otra**, cada una por separado (una ejecución acepta una sola pista con `only`; el
estudio encadena las ejecuciones y muestra «Pista N de M»; si una falla o se cancela,
las que quedan se quedan añadidas sin crear). Si la canción es una de varias variantes
de su pista, el id lleva la variante: `ballad_v3_vocals`, `ballad_v3_repintado`; con una
sola variante, `ballad_vocals`; un id ocupado se numera. El botón dice cuántas pistas
crea («Crear N pistas») y con más de 3 una línea avisa de que son N
generaciones de unos 10 s. Extraer necesita un modelo de síntesis que no sea turbo: el diálogo lo dice y,
si el modelo del proyecto (`defaults.music.synth_model`) es turbo y hay otro instalado,
ofrece (marcado) pasar el proyecto al nivel **Máxima** (`synth_model` SFT,
`inference_steps: 50`, `shift: 1`): afecta a todo el proyecto, de modo que las demás canciones usarán
ese nivel (más lento) la próxima vez que se creen; si no lo marcas, el servidor rechaza las
pistas `extract`. Si no hay ningún modelo que no sea turbo, no se añade ni se crea nada. Cuando las pistas
ya tienen su canción, **Quitar estas pistas** (con confirmación)
las quita del proyecto con sus canciones y con el origen copiado si ninguna otra pista lo usa,
y guarda; la canción original no se toca, y el botón desaparece en cuanto la lista de pistas
se edita de cualquier otra manera o se recarga el proyecto. Cada canción que transforma otra
muestra en los resultados la tarea, el instrumento de un `extract` y el origen. Con HeartMuLa o DiffRhythm2 no se ofrece ninguna de las dos y una línea explica por qué.

En el panel, cada pista tiene un selector «Qué hacer». Para una
tarea eliges el origen entre los del proyecto, subes un audio
desde tu ordenador o usas una canción ya creada (se copia en
`sources/`, de modo que el cover sigue funcionando si regeneras o borras el
original). Se aceptan `.mp3` y `.wav` de hasta 256 MB. Duplicar un
proyecto copia también sus orígenes; un origen que usa una pista no se puede borrar.

## Arreglista: añadir una parte o completar un boceto

Dos tareas más de una pista junto a `cover`, `repaint` y `extract`, hechas por ACE-Step (necesitan el modelo SFT, igual que `extract`: el turbo se rechaza):

```yaml
tracks:
  - { id: boceto, prompt: ..., lyrics: ... }                 # voz y guitarra, por ejemplo
  - id: bateria
    task: add                    # una parte sobre una canción
    source: song:boceto          # una canción del proyecto (song:<pista>[/<variante>]), una mezcla (mix:<id>) o un fichero de sources/
    part: drums                  # drums, bass, guitar, keyboard, percussion, strings, synth, fx, brass, woodwinds, vocals, backing_vocals
    variants: 2                  # dos tomas de la parte
  - id: arreglo
    task: complete               # el arreglo entero alrededor del boceto
    source: boceto.wav
    parts: [drums, bass]
```

- **La duración es la de la fuente.** El tempo y la tonalidad que recibe el motor son los que nombra la pista; si no, los que se sabe que tiene la canción de origen (el `bpm` y el `keyscale` de su pista, o lo que su última ejecución anotó para ese mismo audio). La tonalidad se mide solo cuando la medida está segura; **el tempo nunca se mide**, porque uno equivocado despista al motor.
- **La fuente tiene que existir antes de que corra la pista** (una ejecución no reordena las pistas por lo que leen): pon antes la canción. Una fuente que necesita la canción de la propia pista, directa o a través de una mezcla, se rechaza al comprobar el proyecto.
- Una canción se lee tal como la hizo el motor (su síntesis en caché, que no cambia entre ejecuciones); una mezcla se renderiza antes a un WAV; un fichero se lee tal cual. Si la fuente cambia, la parte se rehace; si no, una segunda ejecución no hace nada.
- El motor regenera cada fotograma, así que el resultado **no** contiene la fuente literalmente, y que sea solo la parte nueva o la canción con la parte dentro depende del modelo: **escúchalo antes de ponerlo encima de la canción** en una mezcla. Se añade a una mezcla como un clip más; se pueden comparar varias tomas y quedarse con la mejor (sección anterior).

## Partes de una canción: un reproductor de pistas

Una canción de un proyecto de música se puede mostrar como **partes** (batería, bajo, voz...), cada una con su audio, su volumen, su silencio y su solo, como un reproductor de pistas. El servidor es el dueño de las pistas, la mezcla y las fuentes: el cliente solo pide. Todo se escribe en la definición del proyecto, así que lo que hacen las rutas es un `scenes.yaml` normal:

- una parte es una pista con `part_of: <canción>`, llamada `<canción>-<parte>`: las de una división son `task: separate` con `stem` `vocals`, `drums`, `bass` u `other`; una toma hecha con un prompt es `task: add` (`<canción>-<parte>`, y las siguientes `-2`, `-3`...; el número no cambia cuando se borran otras);
- la mezcla de las partes es `<canción>-parts` (`parts_of: <canción>`), un clip por parte con su volumen (`gain`), `mute` y `solo`; la canción lleva `song_parts: [drums, bass]`, los nombres de sus partes. Una canción nueva puede pedirlas en su definición: **el run que hace la canción hace entonces sus partes, después de ella, en el mismo run**.

| Necesidad | Ruta |
|---|---|
| Dividir una canción | `POST /api/projects/{id}/songs/{track}/parts` `{parts, variant?}`: un run hace las cuatro partes y renderiza la mezcla (`202`; `200` si ya estaba todo) |
| Leer | `GET .../songs/{track}/parts`: estado (`pending`, `running`, `ready`, `failed` con su motivo, `stale`), URL del audio, tomas, volumen, mute, solo, y la mezcla con la URL del zip de sus pistas |
| Cambiar una parte con un prompt | `POST .../parts/{part}/change` `{prompt, seed?}`: una toma nueva, que pasa a ser la actual; las anteriores se quedan |
| Añadir partes | `POST .../parts` `{part \| parts, prompt, seed?}` |
| Quitar una parte | `DELETE .../parts/{part}` (su audio queda como toma) |
| Borrarlas todas (deshacer la división) | `DELETE .../songs/{track}/parts` `{confirm: true, force?}`: las pistas de las partes, sus tomas, la mezcla y sus ficheros; la canción queda como antes. Cancelar la ejecución quita solo las que no se llegaron a hacer |
| Mezclarlas | `PATCH .../parts/mix` `{drums: {volume, mute, solo}, ...}`: se escribe en los clips y la mezcla se renderiza de nuevo |
| Tomas | `PUT .../parts/{part}/current` `{take}`, `POST .../parts/{part}/takes/{take}/keep` `{confirm: true}` |
| El tiempo antes de empezar | `GET .../parts/estimate?action=split\|change\|add&parts=a,b` (la misma `estimate` va en cada `202`) |
| Descargar todo | `GET /api/projects/{id}/mixes/{canción}-parts/stems`: un WAV por parte que no esté en silencio, sea cual sea el solo |

**Dividir es un corte de verdad.** Lo hace demucs, en el procesador, sin ningún modelo del motor y sea cual sea el motor que hizo la canción (también una que trajo la persona): `vocals` (voz), `drums` (batería), `bass` (bajo) y `other` (resto). Sumadas son la canción. Una sola separación da las cuatro, así que se escriben las cuatro aunque se nombren menos, y pedir otra después no lanza nada. Cuerdas, sintetizador, metales y demás no se pueden separar: están en `other`, y sí se pueden **añadir** con un prompt. Necesita `bash scripts/get-demucs.sh --build`.

**Las partes hechas por versiones anteriores** (`task: extract`) daban la canción entera otra vez. Se muestran `stale` («método antiguo») y volver a dividir las sustituye.

**Cambiar y añadir** generan material nuevo con `lego` y un modelo ACE-Step **base** (`acestep-v15-base-Q8_0.gguf` o el XL base; sin él las rutas responden `422`; está en el catálogo como «DiT base»). La fuente la construye el servidor: las demás partes mezcladas con los volúmenes y silencios de la mezcla (la propia canción si no hay partes). `lego` devuelve la parte sola, así que no se extrae nada después. El mismo `prompt` con la misma `seed` es la misma toma. Lo que sale no es el instrumento de la canción: es uno nuevo.

**Guitarra y teclado, en las canciones de ACE-Step.** Si se piden, una segunda separación (de seis fuentes, sobre la canción entera) las saca de `other`; la voz, la batería y el bajo no cambian y las partes siguen sumando la canción. Se ofrecen donde el resultado se ha oído y aceptado: hoy, las canciones hechas con ACE-Step (`splittable` en `GET .../parts`, `split_parts` en `GET /api/music/engines`); en las demás se quedan en `other`. La que la canción resulta no tener (por debajo de -28 dB de ella) no se hace y sale en `absent`. La voz, la batería, el bajo y el resto se juzgan igual: la que sale prácticamente vacía (la voz de una instrumental, por ejemplo) también sale en `absent`, pero conserva su pista para que las partes sumen. Una canción separada antes de esto se marca al volver a ejecutarla, sin separar de nuevo. La segunda separación tarda lo mismo que la primera. Necesita los pesos de seis fuentes, que descarga `bash scripts/get-demucs.sh` (55 MB). El teclado es el más flojo de los dos: lo dicen los autores de Demucs.

**Las comprobaciones.** Una toma que es la canción otra vez falla. En una toma de voz, batería o bajo, demucs mira si ese instrumento está: si apenas aparece (menos del 10 % de la energía de la toma), la toma **se guarda con un `warning` y no pasa a ser la actual** (una parte nueva queda silenciada).

**Cuánto tarda.** Dividir: una separación en el procesador, unos 0,8 s por segundo de canción (114 s para 2:15) con unos 6 GB de RAM, sea cual sea la tarjeta. Cambiar o añadir: una llamada de unos 7-13 s por parte en una RTX 4070, más la comprobación con demucs para voz, batería y bajo. `GET .../parts/estimate` lo dice antes de escribir nada; `notices` avisa en tarjetas de menos de 10 GB o sin tarjeta, y **nada se rechaza por ser lento**.

## Patrones de una canción: un secuenciador por pasos

Una canción puede tener **patrones por pasos**, como las rejillas de un DAW: filas de sonidos, una rejilla de pasos, un patrón que se repite. Sirve para lo que una batería generada no da: control. La rejilla dibuja exactamente los golpes que quieres, a tempo.

**Kits.** Un patrón toca los sonidos de un kit, un conjunto con nombre de golpes cortos (`kick`, `snare`, `clap`, `hat`, `tom`, `perc`, `other`) guardado en la carpeta de recursos (`music-kits/<kit>/`) y utilizable por cualquier canción. Un sonido sale de uno de tres sitios:

- **un prompt**, con Stable Audio 3 (`POST /api/music/kits/{kit}/sounds/generate`; un kit entero desde una descripción con `POST .../kits/{kit}/generate`, con el asistente escribiendo un prompt por tipo). Solo se añaden los clips que son un golpe único y limpio. «tight», «dry» y «closed» funcionan; «808», «sub» y «open» suelen dar una nota o un patrón;
- **la propia canción** (`POST /api/projects/{id}/songs/{track}/kit`): su parte de batería se corta en los ataques y se guardan el bombo, la caja y el hi-hat más limpios. Primero hay que dividir la canción. Solo hay hi-hat si la parte lo tiene, y muchas veces no: genéralo;
- **una subida** de hasta 5 s (`POST .../kits/{kit}/sounds`).

**Patrones.** `PUT /api/projects/{id}/songs/{track}/patterns/{nombre}` escribe uno en la definición de la canción, así que las versiones y el deshacer lo cubren: de 8 a 64 pasos de 1/8, 1/16 o 1/32, hasta 16 filas (sonido, volumen, panorama, mute, solo), en cada paso activado o no, una intensidad y una repetición de 1 a 4, de un compás a otro (cuatro pulsos por compás). Se repite hasta llenarlos.

**La rejilla.** Con parte de batería, la rejilla se ajusta a los ataques de sus bombos y cajas (tempo, fase, compás 1 en el bombo). Sin ella, o con una batería demasiado suelta, es la rejilla regular de los pulsos seguidos, que sigue el ritmo de la canción pero no necesariamente su bombo. Para colocarla de oído: `offset_steps`, `offset_ms` y `tempo_ratio` (1.5 cuando la rejilla tomó el tempo a 2/3). `GET .../patterns/{nombre}/grid` dice el segundo de cada paso.

**Renderizado.** `POST .../patterns/{nombre}/render` escribe la parte `pattern-<nombre>` en la mezcla de partes de la canción (hay que dividirla antes), así que el mezclador, el mute, el solo, las pistas y la exportación la tratan como a cualquier parte. Sin GPU; el mismo patrón con los mismos sonidos no se coloca dos veces. La parte lleva la licencia más estricta de sus sonidos: los tuyos (subidos o cortados de una canción) son de uso libre, uno generado tiene las condiciones de Stable Audio 3.

Un patrón **se suma** a lo que hay. Sobre una canción que ya tiene batería suenan dos a la vez y queda raro: silencia la parte `drums` (`PATCH .../parts/mix`) para que el patrón la sustituya. El silencio es para toda la canción, no solo para los compases del patrón.

## Música de fondo en un vídeo

Un proyecto de **vídeo** (no de imágenes ni de música) puede llevar una banda sonora
bajo la narración, con un bloque `bgm`:

```yaml
bgm:
  prompt: Piano suave y atmosférico, tempo lento   # it is generated (instrumental)
  # file: tema.mp3                                 # or an audio from sources/
  volume: 0.25          # 0 to 1, before lowering it under the voice (default 0.25)
  fade_seconds: 2       # fade in and fade out (default 2)
  ducking: true         # lowers the music while the voice speaks (default true)
  seed: 7               # only with prompt; without it, derived from the prompt
```

### Lo que muestra una pieza y lo que nunca escribe

- Una pieza `picture` no se mantiene nunca más de **4 s**: con un motor de animación en el proyecto se anima (las mismas escenas que una pieza generada), sin él se corta en planos de como máximo 4 s, cada uno con su propia imagen y la cámara moviéndose en sentido contrario; `warnings` dice cuál.
- Una pieza `motion` escribe solo sus líneas (`no title, no section name and no other words`); una sin líneas **no escribe ningún texto**, como mucho el título de la canción en la primera o la última pieza. Una pieza motion que muestra sus líneas tiene la letra en `none` por defecto, para que no se dibujen dos veces (pon `lyrics` para dibujarlas igualmente).
- El final silencioso de la canción: consulta `tail` en el corte (`trim` lo deja fuera; `outro` lo conserva como última pieza, **negra** por defecto, siendo `black` un tipo de pieza, con un pequeño `black.png` en las fuentes del proyecto, y sin letra). Como una canción recortada dura más que el vídeo, la mezcla del vídeo hace fundido de salida de la canción en sus últimos 50 ms por donde se corta.

### La canción como maestra del sonido

`song_master: true` (necesita `file`; el vídeo de una canción cortada lo lleva) es para un vídeo donde la canción no debe alterarse. La mezcla es entonces la canción y nada más:
sin fundido de entrada ni de salida (`fade_seconds` no se aplica), sin normalización de sonoridad (`loudnorm`), sin ducking, sin cambio de volumen, sin `amix` con el audio del vídeo, y la
canción no se repite si el vídeo fuera más largo. Conserva su propia frecuencia de muestreo (48 kHz sigue siendo 48 kHz), se codifica como AAC **256k** y se corta con `-t` al vídeo. El
sonido de un clip propio (una escena `clip`, una pieza del tipo `clip`) se **descarta por defecto**: la escena queda muda. Una escena con `clip_audio: true` (en el vídeo de una
canción, `"clip_audio": true` en la pieza de `POST …/songs/{track}/{variant}/project`) conserva el sonido de la parte del clip que usa, bajado a −18 dB, y la mezcla lo
añade entonces bajo la canción tal como viene, sin normalización, de modo que la canción mantiene su nivel. La prueba está en el test que decodifica el audio final y lo compara con la
canción (correlación por encima de 0,99 y el mismo nivel RMS, ±0,5 dB, en sus primeros y últimos 3 s, donde se notaría un fundido o una normalización).

Exactamente uno de `prompt` y `file`. `file` es el nombre de un `.mp3` o
`.wav` de la carpeta `sources/` del proyecto (la misma que usan las carátulas;
el editor permite subirlo). Con `prompt`, hacen falta `ace-synth` y los modelos de
música (síntesis, codificador de texto y VAE), pero no el modelo de lenguaje.

Cómo funciona:

- Cuando termina la concatenación, se mide el vídeo y se genera una pista
  **instrumental** de esa duración redondeada hacia arriba a
  múltiplos de 10 s (entre 10 y 240 s; un vídeo más largo repite la
  pista). Usa `defaults.music` (modelo de síntesis, pasos, adaptador, prefijo de estilo).
- Se guarda en caché como cualquier síntesis: mismo prompt, mismos modelos y mismo
  tramo de duración, no se vuelve a generar. Sin `seed`, la semilla
  sale del prompt, de modo que el mismo prompt da la misma música en cada ejecución.
- Una sola llamada a ffmpeg mezcla: el vídeo se copia sin recodificar; la música
  se baja a `volume`, entra y sale con fundido, se comprime contra la voz
  (`sidechaincompress`), se suma a la narración con `amix` y el resultado se
  normaliza con `loudnorm` (−16 LUFS). El audio sale como AAC 192k, estéreo, a la **frecuencia de muestreo de la música** (una canción de 48 kHz se queda en 48 kHz; los clips se codifican a 44,1 kHz y la narración se lleva a la frecuencia de la música, nunca la música a la de ellos). Un fichero de música con una frecuencia que el codificador AAC no admite, o que no se puede leer, se mezcla a 44100 Hz. El fichero dura lo que el vídeo (`-t`): en el vídeo de una canción cortada no se pierde nada de la canción, porque su última pieza tiene los fotogramas que cubren la canción, de modo que el vídeo nunca es más corto que ella y el audio termina, en silencio, en el último fotograma (menos de un fotograma después de la canción); solo un vídeo más corto que su música pierde la cola de la música.
- Eventos: `bgm` (si se genera) y `mix`, con `scene_id: "_global"`, después de
  `concat`. El vídeo intermedio sin música queda en `tmp/video_nobgm.mp4`.

En el editor del proyecto, la sección **Música de fondo** permite elegir
ninguna, generarla o un fichero, y ajustar el volumen, el fundido y la bajada bajo la voz.

## Referencia: una canción nueva con el sonido de otra

Una pista **sin tarea** puede llevar una `reference`: un `.mp3` o
`.wav` de `sources/` cuyo sonido (timbre) guía la canción nueva. No es
un remix: la estructura, la letra y la duración siguen saliendo
del estilo y del modelo de lenguaje; la referencia solo orienta cómo suena.

```yaml
tracks:
  - id: balada_con_referencia
    prompt: Slow piano ballad
    reference: grabacion.mp3
```

- Se entrega al motor como audio de referencia (`--ref-audio`; con el servidor, la
  parte `ref_audio`) y **no** como origen: no hay `--src-audio`. El modelo de lenguaje
  no la recibe, de modo que cambiar solo la referencia vuelve a sintetizar sin componer de nuevo.
- La caché de `synth` incluye el contenido del fichero; el manifiesto guarda `reference`.
- Una pista con `task` no acepta `reference` (un remix fiel ya usa su origen como referencia).
- Es una tendencia, no una copia: no esperes que reproduzca la grabación.

**Subir un vídeo.** Para una referencia, para el origen de un remix o para la
música de fondo de un vídeo, puedes subir un vídeo (`.mp4`, `.mov`, `.mkv`,
`.webm`, `.avi`): el servidor extrae su audio con ffmpeg a
`sources/<nombre>.mp3` y no conserva el vídeo. Un vídeo sin audio o
ilegible se rechaza indicando el motivo. El límite de 256 MB cuenta el fichero subido.

**Desde YouTube.** Junto a «Subir audio o vídeo», en la
referencia, en el origen de un remix y en la música de fondo de un vídeo, puedes
pegar la dirección de un vídeo de YouTube y pulsar «Añadir»: el servidor toma
**solo el audio** con `yt-dlp` y lo deja en `sources/<título>.mp3`, listo para
elegirse. Hay que instalar `yt-dlp` una vez (`bash scripts/get-ytdlp.sh`, que descarga
el binario oficial en `bin/`; vuelve a ejecutarlo para actualizarlo cuando YouTube cambie y
falle). Solo se aceptan vídeos sueltos de YouTube, de hasta 20 minutos; no se usan cuentas ni
cookies, de modo que un vídeo privado, solo para miembros, con restricción de edad o que
YouTube bloquea como automatizado se rechaza indicando el motivo. Se puede cancelar mientras
descarga. Usa solo material sobre el que tengas los derechos: descargar de YouTube puede ir contra sus términos.

En el panel, bajo «Qué hacer» de cada pista aparece la opcional «Referencia (canción o vídeo)», con las mismas formas de elegir
el audio (uno del proyecto, subir uno o usar una canción ya creada). El
covers se llaman **Remix** en el menú; en el fichero siguen siendo `cover` y `cover-nofsq`.

## Mezclas: unir canciones y audios en uno

Un proyecto de música puede declarar `mixes`: líneas de tiempo de **clips** que se
mezclan en un único fichero, `out/<proyecto>/<mezcla>.mp3`. Sirve
para poner una voz sobre una base, superponer los instrumentos que
produce `extract`, o unir secciones (estrofa, estribillo) en una canción larga.

```yaml
tracks:
  - { id: base, prompt: ..., bpm: 90, keyscale: A minor }
  - { id: estribillo, prompt: ..., bpm: 90, keyscale: A minor }
mixes:
  - id: cancion
    gain: 0.9                    # overall volume of the mix (optional)
    normalize: true              # bring it to -14 LUFS (optional)
    clips:
      - track: base
        trim_start: 1.7          # removes the track's initial silence
        trim_end: 24.6
      - track: estribillo
        start: 22                # comes in at second 22 of the mix, slightly on top
        fade_in: 1.5
        trim_start: 1.3
        trim_end: 25.9
      - file: efecto.mp3         # an audio from sources/
        start: 8
        gain: 0.5
```

| Campo del clip | Notas |
|---|---|
| `track` (+ `variant`) o `file` | **Uno de los dos.** `track` es una pista del proyecto (la variante empieza en 1) y se toma su fichero ya exportado, de modo que antes hay que crearla. `file` es un `.mp3` o `.wav` de `sources/`. |
| `start` | Segundo de la mezcla en el que entra la parte usada (por defecto 0). |
| `gain` | Volumen de 0 a 2 (por defecto 1). |
| `mute` | Silencia el clip: no se lee y no cuenta para la duración. |
| `fade_in`, `fade_out` | Fundidos en segundos, dentro de la parte usada. Si son más largos que ella, solo avisa y se acortan. |
| `trim_start`, `trim_end` | Parte del original que se usa, en segundos (por defecto, toda). |

- La mezcla dura hasta que termina el último clip. Los clips se suman
  **sin normalizar** (respetan los volúmenes que indiques) y
  un limitador evita que dos clips fuertes que se solapan saturen.
- **Volumen general y normalización.** La propia mezcla acepta `gain` (de 0 a 2,
  por defecto 1: escala la suma de los clips) y `normalize: true`, que tras aplicarlo
  lleva la mezcla a −14 LUFS (el nivel de las plataformas de música, con el `loudnorm` de ffmpeg
  y un techo de pico verdadero de −1,5 dB), sea cual sea la suma de los volúmenes de las pistas. Con
  la normalización activada, el volumen general ya no cambia lo fuerte que suena, solo el
  margen del que parte. En «Escuchar sin mezclar» oyes el
  volumen general y, con `normalize`, una **aproximación** de la normalización: se
  calcula con la sonoridad de cada pista (medida por el servidor, `GET /loudness`)
  sumando las potencias donde se solapan; en dos mezclas de prueba quedó a 0,2–0,3 dB
  de la real, pero puede desviarse un par de dB. El fichero que genera «Mezclar»
  es el exacto, y el mezclador muestra su sonoridad en LUFS (el manifiesto
  la guarda como `lufs` en la mezcla). Cambiarlos rehace la mezcla; el manifiesto guarda el `gain` y el `normalize` con los que se hizo.
- El `id` de una mezcla no puede ser el de una pista (comparten `--only` y nombres de fichero).
- **Silencios.** Cada canción generada empieza con ~1,7 s de silencio y termina con una cola de 4–5 s.
  En una secuencia hay que recortarlos, o queda un hueco de varios segundos. El estudio
  lo hace con **Recortar silencios**, que escribe `trim_start` y
  `trim_end` a partir de la sección sonora que calcula el servidor; el render no recorta nada por sí solo.
- **Tempo y tonalidad.** Las pistas no se corrigen entre sí: da el mismo
  `bpm` y la misma `keyscale` a las que vayas a mezclar. Si no, se nota.
- **Fase `mix`.** Se ejecuta después de todas las pistas, una vez por mezcla
  (evento `phase_start`/`phase_end` con el id de la mezcla), y es
  secuencial. Una mezcla a la que le falta un audio (una pista sin crear, un
  origen borrado) falla con un mensaje que nombra el clip, y las demás se hacen igualmente.
- **Caché.** La mezcla se rehace solo si cambian los clips o el **contenido** de
  algún fichero de entrada (regenerar una pista rehace las mezclas que la usan);
  `--force` lo ignora. El manifiesto lleva `mixes` (id, fichero,
  duración, hash y los clips tal como se mezclaron) solo si el proyecto tiene mezclas.
- `--only <id>` acepta una mezcla o una pista: con una mezcla no se genera ninguna pista
  (usa las ya exportadas) y solo hacen falta
  ffmpeg y ffprobe; con una pista no se mezcla nada.
- `GET /api/projects/{id}/peaks` da los picos de la onda y la
  sección sonora de un audio del proyecto (consulta `docs/http-api.md`).

En el estudio, la tarjeta **Mezclas** (plegable; se abre sola
si hay mezclas) lista las mezclas del proyecto, y cada una se abre en una
**ventana modal** (**Abrir mezclador**; «Añadir mezcla»
la abre al momento). La ventana se mueve arrastrando su barra superior, se redimensiona desde
cualquier borde o esquina (puede llegar a ambos bordes de la pantalla), se maximiza con
su botón (o con doble clic en la barra) y se cierra con la X o con Esc.

Sin abrir el mezclador, la fila de cada mezcla permite **escucharla** (si
ya está mezclada), **renombrarla**, **duplicarla** (la copia se
llama `<id>_copia`) y **quitarla** (pide confirmación; el
cambio se aplica al guardar y el fichero que ya exportó no se borra).

**Fundir solapes:** el botón de la línea de tiempo recorre las pistas por orden de
inicio y, donde una empieza antes de que termine la anterior, pone un fundido de salida
en la primera y uno de entrada en la segunda con la duración del solape
(como máximo la de la pista más corta; las silenciadas no cuentan). Escribe
los fundidos en el fichero, de modo que se ven en el panel de cada pista, se pueden
retocar y se deshacen de una vez. Si ya están puestos, el botón está desactivado.

**Mezclas desactualizadas:** si vuelves a crear una canción que usa una mezcla (por ejemplo con
«Crear esta pista»), la fila de esa mezcla muestra **Desactualizada:
una pista cambió** y un botón **Volver a mezclar**; el mezclador también lo avisa. Solo se detecta para las
canciones del proyecto (no para los audios de `sources/`) y en mezclas hechas desde este cambio.

**Mezclar varias pistas a la vez:** marca la casilla de cada pista en
la lista y pulsa **Mezclar estas**: se crea una mezcla
con ellas una tras otra, en el orden de la lista (cada una empieza
donde termina la canción anterior, si ya existe), y se abre el mezclador.

**Deshacer y rehacer:** el mezclador tiene botones de deshacer y rehacer (Ctrl+Z y
Ctrl+Shift+Z, o Ctrl+Y; no actúan mientras escribes en un campo,
donde el navegador deshace el texto). Se aplican a cualquier cambio en el
proyecto desde que se abrió (hasta 100 pasos), y arrastrar un clip
cuenta como un solo paso. Al recargar el proyecto el historial parte de cero.

Por dentro, la mezcla es una línea de tiempo: arrastra las pistas en horizontal, recórtalas con los tiradores
de los extremos, cambia el zoom y el ajuste (además de segundos, ofrece **pulso** y
**compás** según el bpm y el compás de la primera canción que lo tenga, y entonces
dibuja esas líneas detrás de las pistas, y cuando sueltas una pista con el ajuste en pulso
o compás, lo que cae sobre la línea es su **primer golpe**, no el inicio del fichero: el
servidor busca en los primeros 30 s de la canción dónde cae el pulso (el desfase que
mejor encaja con su bpm, probando tempos hasta un 3 % por encima y por debajo) y la pista se ancla en
el primer golpe que sigue sonando tras el recorte. Así una canción que empieza con silencio
o con una entrada suave encaja igualmente. Si no hay un pulso claro, se ancla en su **primer
sonido** (la primera sección que no es silencio). El pulso no distingue el tiempo 1 de los
demás: con el ajuste en compás, el golpe detectado cae en una línea de compás aunque la canción
empiece en otro tiempo), y ajusta volumen, fundidos, inicio, recorte y silencio en el panel de la pista seleccionada.

- **Escuchar una pista sola**: el ▶ a la izquierda de cada pista la reproduce sola
  (la parte que usa, a su volumen y sin los fundidos de la mezcla salvo los suyos); mientras
  suena, una pequeña marca muestra dónde está y los **cambios de volumen, fundidos y
  recorte se oyen al instante**. Una pista silenciada suena igualmente si la escuchas sola.
- **Escuchar sin mezclar**: reproduce **todas las pistas juntas** en el navegador, cada una en
  su `start`, con sus recortes, volumen y fundidos, sumadas sin normalizar y
  limitadas como hace el render, **sin guardar ni renderizar nada**. Lo que
  cambies (mover una pista, subir el volumen, silenciarla…) se oye al instante. Se
  pausa, se detiene y cede ante cualquier otro reproductor. Es una **aproximación** del fichero exportado.
- **La barra de posición**: una barra vertical muestra dónde está la mezcla (la
  vista previa o la ya renderizada) y se queda donde pausas. Se puede
  **arrastrar** (y también la marca de una pista reproducida sola), y un
  clic en la regla de tiempo salta a ese punto; con el teclado, las
  flechas mueven un segundo (diez con Mayús). Funciona aunque nunca hayas mezclado.
- **Mezclar** guarda y renderiza solo esa mezcla;
  el reproductor del fichero aparece cuando coincide con lo que ves.

### Efectos por clip

Un clip de una mezcla puede llevar efectos, renderizados con ffmpeg en un **orden fijo**: `highpass`, `lowpass`, `eq`, `compressor`, `reverb`, `pan`, y después la ganancia y los fundidos del propio clip. Una mezcla sin ninguno se renderiza byte a byte como antes, con la misma clave de caché.

```yaml
clips:
  - track: voz
    highpass: 90                 # Hz (20 a 20000); lowpass igual
    eq: { low: -2, mid: 3, high: 1.5, mid_freq: 2500 }       # dB, -24 a 24; mid_freq 100 a 8000 Hz (por defecto 1000)
    compressor: { threshold: -20, ratio: 3, attack: 15, release: 200, makeup: 2 }
    reverb: { amount: 0.25, size: 0.4 }                      # 0 a 1 cada uno (por defecto 0.3 y 0.5)
    pan: -0.3                    # -1 (izquierda) a 1 (derecha); un balance, la sonoridad se mantiene en el centro
```

- Cada efecto es opcional y sus campos tienen valores por defecto (el compresor: -18 dB, 3:1, 20 ms, 250 ms, sin compensación; el ecualizador: 0 dB en cada banda, con los shelves en 120 Hz y 6 kHz). Un valor fuera de rango es un error de validación que nombra la mezcla, el clip y el campo.
- La reverb es **una sala**: una respuesta al impulso generada (ruido que decae, igual en cada ejecución, sin ficheros) aplicada con `afir`; `size` es cuánto resuena (de unos 0,3 s a 2,5 s) y `amount` cuánto de ella se mezcla. El sonido seco siempre se conserva.
- Los efectos forman parte de la clave de la mezcla: cambiar uno la renderiza de nuevo, nada más lo hace.

### Stems: la mezcla en un WAV por clip

`GET /api/projects/{id}/mixes/{mix}/stems` descarga un zip para terminar la canción en otro programa (Audacity, Reaper...):

- un WAV (44,1 kHz estéreo, 16 bits) por cada clip que **no está silenciado**, llamado `<nn>-<pista o fichero>.wav` (`nn` es el número del clip en la mezcla; una pista con varias tomas añade `_v<toma>`);
- cada uno es el clip tal como suena en la mezcla, recortado a la parte que usa y con sus efectos, fundidos y ganancia, **rellenado con silencio para empezar en 0 y durar lo mismo que toda la mezcla**: ábrelos juntos y encajan sin mover nada;
- el máster de la mezcla (su `gain`, la normalización y el limitador) no se aplica, porque pertenece a la suma: los stems sumados pueden picar algo más alto que la mezcla;
- un `README.txt` con la duración, los clips silenciados que se dejaron fuera y, cuando están anotados, el tempo y la tonalidad de cada canción.

Se hace al pedirlo y se guarda en `cache/stems/` con la clave de la mezcla, así que pedir otra vez una mezcla sin cambios da el mismo fichero al instante; un cambio hace uno nuevo y borra el viejo. Se sirve por streaming y admite rangos. `404` para una mezcla desconocida, `409` mientras hay una ejecución activa, `422` para una canción que aún no se hizo, una fuente que falta o una mezcla con todos los clips silenciados.

## Caché

- `compose` se guarda en caché por (estilo, letra, metadatos,
  semilla efectiva, parámetros `lm_*` y fichero del modelo de lenguaje).
- `synth` se guarda en caché por el contenido de la petición resultante, el fichero del DiT
  y el VAE. **Cambiar solo parámetros de síntesis** (pasos, guidance,
  shift, solver, formato, bitrate) **no vuelve a ejecutar el modelo de lenguaje**.
- Una pista sin `seed` sortea una semilla nueva en cada ejecución,
  de modo que siempre se regenera; fija la semilla de la
  variante que te guste para poder reproducirla y guardarla en caché.
- Con HeartMuLa no hay `compose`: la clave de síntesis incluye el generador, la letra, las etiquetas, la semilla, la duración máxima y el muestreo (consulta [Generador HeartMuLa](#generador-heartmula-opcional)).
- La caché (en `cache/`) se conserva entre ejecuciones, como en los otros modos.

## Flags

- `--only <track-id>`: procesa solo esa pista; el audio de las demás no se
  toca y `manifest.json` conserva sus entradas (las del manifiesto anterior
  cuya pista sigue en el proyecto y cuyo fichero sigue existiendo), junto a las
  nuevas de la pista procesada y en el orden del proyecto. Una ejecución sin `--only`
  reescribe todo el manifiesto. Un id desconocido se rechaza antes de lanzar nada.
- `--force`: regenera todas las fases y variantes de las pistas objetivo.
- `--gpu 0,1`: reparte las pistas entre las GPU (un
  proceso del motor por GPU a la vez). Los procesos del motor
  reservan RAM en el mismo presupuesto que `sd` (tamaño de sus
  modelos × 1,15), el modelo de lenguaje y la síntesis por separado.

## Rendimiento medido

Con el DiT turbo de 8 pasos, el modelo de lenguaje 1,7B y una
pista de 3 minutos, en una RTX 5060 Ti y en una RTX 4070 (12 GB):

| Fase | Tiempo | Pico de VRAM |
|---|---|---|
| `compose` (`ace-lm`) | ~11 s | ~4,0–4,3 GB |
| `synth` (`ace-synth`) | ~8–9 s | ~8,4–8,5 GB |

Una pista de 30 s con letra propia (solo `synth`)
tarda 3–4 s. Ambos procesos caben en la GPU de 12 GB.

## Eventos

En el modo música el flujo `--json` contiene, por pista, los
pares `phase_start`/`phase_end` de `compose` (solo si la pista usa el modelo de
lenguaje), `synth`, `cover` (solo con carátula automática) y `export`, además de un
paso `export` global (`scene_id: "_global"`) con la ruta de `manifest.json`.
El `scene_id` de cada evento es el id de la pista. La forma de los eventos no cambia; consulta `docs/events.md`.

## Tu propia canción

Una pista puede ser una canción que ya tienes en vez de una que compone el motor: un MP3 o WAV en `sources/` del proyecto.

```yaml
tracks:
  - id: mi-cancion
    title: Mi canción
    own_song: mi-cancion.mp3     # en sources/, MP3 o WAV (convierte antes FLAC, M4A u OGG)
    rights_confirmed: true       # obligatorio: ver abajo
    lyrics: |                    # opcional, para el karaoke y los subtítulos
      [Verse]
      ...
```

O `POST /api/projects/{id}/songs/own` con el `source` subido, un `title`, y opcionalmente `lyrics`, `instrumental`, `vocal_language` y `track_id`, y
`rights_confirmed: true` (si no, responde `400` con `reason: rights_confirmation_required`); añade la pista, escribe cuándo se confirmaron los derechos
y qué cliente lo hizo, y lanza solo esa pista.

- **La ejecución copia el archivo, byte a byte.** Sin cambiar el volumen, sin etiquetas, sin carátula, sin recodificar; una fuente que no cambió no se
  copia otra vez. Su entrada tiene `origin: "own"` y ningún modelo, semilla ni descripción.
- **No hace falta motor de música**: una ejecución de solo canciones propias no arranca ningún servicio de música ni carga ningún modelo. En un
  proyecto que también tiene pistas generadas, el motor trabaja solo para esas.
- **Una pista de canción propia no tiene campos de generación**: se rechazan `prompt`, `tags`, `task`, `source`, `reference`, `adapter`, `seed`,
  `variants` distinto de 1, `use_lm`, `duration_seconds`, `cover` y `vocals`, y el mensaje nombra el campo.
- Todo lo que funciona con una canción funciona con ella: la biblioteca, el troceado, el videoclip y su karaoke, las piezas de música en movimiento
  y el lip sync. Las listas dicen `origin: "own"`.
- La receta de un vídeo hecho con ella nombra la canción (`own_song`: título, SHA-256 y duración) y nunca lleva el audio. Al abrir ese vídeo en otra
  instalación, la canción aparece como una fuente que hay que traer, que no se puede descargar (véase [la receta](RECIPES.es.md#una-canción-que-trajiste)).

**Los derechos son tuyos.** `rights_confirmed: true` dice que tienes derecho a usar la canción y su letra en este proyecto: Veritmo no lo comprueba y no
lo confirma nunca por nadie. El karaoke graba la letra dentro del vídeo, así que lo que publiques la lleva.

## Letra sobre tu vídeo

Un vídeo tuyo puede llevar su letra, sincronizada palabra a palabra, como la tienen un videoclip o una pieza de música en movimiento (karaoke, resaltado o
simple). Sube el vídeo a un proyecto de música como clip (`PUT /api/projects/{id}/sources/{name}?as=clip`) y llama a `POST /api/projects/{id}/songs/own-video`
con el `clip`, un `title`, la `lyrics` (pegada: sin ella las palabras son las que se oyen), el `verse_style` (`karaoke`, `highlight` o `plain`), un `preset` y un
`scrim` opcionales y `rights_confirmed: true`. Hace en una petición lo que antes eran cinco pasos:

1. Toma la primera pista de audio del vídeo y la decodifica, sin pérdida y con su propia frecuencia y canales, a una fuente WAV (`<clip>.wav`; si el nombre está
   cogido lleva un número: nada de lo que hay se sobrescribe).
2. Añade ese WAV como una [canción propia](#tu-propia-canción) enlazada al vídeo (`own_song`, `own_video`) y lanza solo esa pista.
3. Hace una pieza de música en movimiento con esa canción, al **tamaño y la tasa de fotogramas del vídeo** (un vídeo vertical de móvil sigue siendo vertical; el
   lado largo es como mucho 1920 y la tasa la más cercana de 24, 30 y 60) y oye las palabras (`transcribe`, por defecto: un tercio de la duración de la canción en la CPU).
4. Guarda el vídeo en la pieza (uno de tasa variable, como el de un móvil, se reescribe a una constante con su sonido intacto) y le da un guion cuya pista de
   vídeo es **un elemento bloqueado** desde el segundo 0 a velocidad 1, con las piezas de la regla fija encima (solo partes que dejan ver el vídeo, para que se vea la imagen).

Después revisas las palabras y el diseño con las rutas de siempre y renderizas con `POST /api/music-motion/pieces/{id}/render`.

- **El elemento está bloqueado a la imagen.** Las palabras conservan el tiempo de la imagen solo si el segundo *t* de la canción es el segundo *t* del vídeo, así que
  un guion que mueva, recorte o cambie la velocidad de ese elemento, cambie su clip, lo quite o lo alargue más allá de la canción o del vídeo se rechaza con `422`
  nombrándolo. Su `scrim` puede cambiar y su `end` acortarse; las propuestas lo dejan como está.
- **El sonido es el del propio vídeo.** El vídeo renderizado lleva el audio original de tu vídeo: copiado tal cual cuando el MP4 admite su códec (AAC, MP3, Opus, ALAC,
  FLAC) y codificado una sola vez a 320 kbit/s cuando no (la ejecución lo dice). Termina donde termina la imagen. El WAV es solo sobre lo que se midieron las palabras.
- **Un vídeo sin sonido se rechaza** (`422`): sin nada que oír no hay nada que sincronizar.
- **Los derechos son tuyos**, sobre el vídeo, su música y su letra, como en una canción propia: `rights_confirmed: true` es obligatorio y Veritmo no lo confirma
  nunca por nadie. El karaoke graba la letra dentro del vídeo.
- La receta del resultado nombra el vídeo (`own_video`: título, SHA-256 y duración), nunca lo lleva, y al abrir el archivo en otro sitio aparece como una fuente que
  hay que traer (véase [la receta](RECIPES.es.md#una-canción-que-trajiste)).
- Una petición rechazada no escribe nada; si un paso falla, se quitan el WAV, la pista, los archivos de su ejecución y la pieza, y la respuesta dice qué paso falló.

## Películas en un estilo

Una pieza puede ser una **película en un estilo** en vez de un guion de piezas: una escena por cada verso cantado, dibujada en código, con un muñeco de madera sin cara de protagonista y en lugares que cambian con la canción (una calle, una habitación, un estudio, el campo, la playa, la nieve, un escenario, una mesa), con cuatro luces (día, noche, amanecer, lluvia). Se crea la pieza con `look` y se pide la película entera: `POST /api/music-motion/pieces/{id}/film`.

Hay tres estilos:

| `look` | Nombre | Cómo se ve |
|---|---|---|
| `miniature` | Miniatura | Un mundo pequeño de piezas macizas, con la cámara en movimiento |
| `diagram` | Esquema de líneas | Dibujo de un solo trazo sobre papel, con un color de acento |
| `comic` | Cómic | El mismo dibujo, entintado: trazo de pincel, dos colores planos, trama de puntos, el verso en una cartela y la palabra grande en mayúsculas gruesas, a doce poses por segundo |

El **cómic** admite el mismo plan que el esquema de líneas (mismos lugares, cosas, actos y movimientos), así que para probarlo basta con cambiar el `look` de la pieza. Lo que elijas de la letra manda sobre lo suyo; los colores que se ofrecen son los que se leen sobre la cartela, y las letras dibujadas a mano (`drawn`) solo existen en `diagram`. En la copia editable no hay cartela: las palabras van en color crema con un halo oscuro.

Retocar una escena con tus palabras, la letra, «sin figura», los movimientos escritos por ti y sus muestras y la copia editable funcionan igual en los tres. El detalle está (en inglés) en [MUSIC_MODE_MOTION.md](MUSIC_MODE_MOTION.md#films-a-look-instead-of-parts).

### Película vertical, versiones y trozos

Una película puede ser **vertical** para el móvil: se crea la pieza con `look` y `resolution` 1080x1920 (o 720x1280). La letra va sobre el dibujo, en la franja que las redes no tapan, y la palabra grande siempre detrás de la figura.

Y de una película ya planificada se saca otra, **sin preguntar al modelo ni volver a escuchar la canción**, con lo que hayas retocado:

- `POST /api/music-motion/pieces/{id}/version` con `{"format": "vertical"}` (o `"horizontal"`) la hace entera en el otro formato.
- Con `from` y `to` (en segundos de la canción) hace un **trozo** de 15 a 60 segundos. No corta nunca una palabra: lo que pides se mueve como mucho 1,5 s hasta el principio de una frase, su final o, donde no se canta, un compás, y la respuesta dice dónde quedó.
- `GET /api/music-motion/pieces/{id}/excerpts?seconds=30` propone hasta tres trozos: el estribillo, lo que se repite, lo más fuerte o el principio.

La nueva es una pieza aparte: tocar o borrar una no cambia la otra.

Una pieza que es un trozo de una canción dice cuál en `excerpt` (segundos de la canción entera), y lo conserva al rehacerla en el otro formato. Lo que pasó al hacer la película se cuenta en `film.notes` (en inglés) y en `film.coded_notes`, con un código y sus datos por cada cosa, para decirlo en el idioma de la pantalla.

Una película vertical tarda más en dibujarse que una horizontal, y no lo mismo en cada estilo. Cada estilo del catálogo dice cuánto, por cada segundo de canción, en `vertical_seconds_per_second` (solo dibujar) y `vertical_total_seconds_per_second` (la película entera).

Si el idioma de la canción no se reconoció bien, se indica y se vuelve a oír: `POST /api/music-motion/pieces/{id}/transcribe` con `{"language": "es"}`, y luego `POST .../film`. La pieza guarda el idioma. La película se vuelve a cortar con las palabras nuevas: las escenas que cantan lo mismo conservan lo suyo, pero se pierden los tiempos de palabras movidos a mano y las palabras corregidas en los versos.

## Importar canciones

Un dataset de canciones se importa con el mismo formato que el de escenas (tuplas
`[id, título, lora, prompt]` en JSON, o HTML con `const data = [...]`):

```bash
bin/veritmo import canciones.json --mode music -o scenes.yaml
```

En el panel, el asistente de importación tiene un selector «Escenas de vídeo /
Canciones», y al crear el
proyecto abre el estudio de música. El `prompt` de cada entrada se lee así:

- Las líneas anteriores al primer marcador son el **estilo** (`prompt`), unidas con un espacio.
- `Lyrics:` inicia la **letra**, que conserva sus saltos de línea
  hasta el siguiente marcador o el final. Solo puede haber un bloque de letra.
- Una línea `Instrumental` (o `Lyrics: [Instrumental]`) marca la pista como
  instrumental; si había letra, se descarta y el informe lo dice.
- `Language:`, `BPM:`, `Duration:` (segundos, acepta `45s`), `Key:`,
  `Time signature:`, `Seed:`, `Variants:` y `Tags:` (etiquetas separadas por comas,
  para el generador HeartMuLa) rellenan sus campos. Los marcadores no distinguen mayúsculas.
- `lora_info` y el título se descartan: los adaptadores se eligen en el estudio.

Una entrada con un número ilegible, un id que no se puede usar como nombre de
fichero o sin estilo se rechaza por sí sola y el resto se importa;
dos ids iguales abortan la importación. La validación no exige que los modelos
de música estén instalados. El resumen cuenta las importadas, las instrumentales y las rechazadas.

## Fuera del alcance de esta versión

- `lego` y `complete` (necesitan el modelo base, que no está en el catálogo).
- Un `ace-server` que sobreviva a la ejecución y se comparta entre ejecuciones: ahorraría más (los modelos se quedarían en memoria), pero necesita su propio ciclo de vida y política de memoria.

### Servicios de música (.NET): arrancar, parar y memoria en reposo

**Desde el 2026-10-22 HeartMuLa, DiffRhythm2 y LAION-CLAP funcionan como servicios .NET** (portes en C# de los modelos originales, con licencia Apache-2.0; `VERITMO_SERVICES_SRC` apunta a otras copias de trabajo de `heartmula`, `diffrhythm2`, `lion-clap` y `musicgen-core`; `scripts/install.sh` ofrece el SDK de .NET y compila los servicios). **Entorno** los arranca y los para con los botones habituales; lo que se lanza es un proceso en esta máquina. `bash scripts/get-services.sh` los compila y los deja en `bin/services/<nombre>` (se requiere el SDK de .NET; `--only lionclap` para uno, `--cpu` sin CUDA); un servicio que falta sale con el motivo `no_service`. Cada proceso se ejecuta en su propia sesión y su pid, puerto y tarjeta se guardan en `.orchestrator/services/`: reiniciar el servidor de la aplicación no los detiene y el nuevo los encuentra. Pararlos termina todo el grupo de procesos y devuelve la VRAM. El arranque dura hasta que el servicio dice «listo» (carga su modelo): mientras tanto el estado es «arrancando» y una ejecución se rechaza como si estuviera parado. HeartMuLa pone el modelo en la tarjeta elegida y el códec en la otra con más memoria libre (juntos no caben en 12 GB; con una sola tarjeta de 12 GB aún no está medido). Los pesos de DiffRhythm2 para el servicio son los convertidos (`decoder.safetensors`, `mulan_text.safetensors`, `mulan_text_tokenizer.json`), en la misma carpeta que el checkpoint descargado.

### Servicios de música: arrancar, parar y memoria en reposo

Los servicios HeartMuLa (`vt-heartmula`) y DiffRhythm2 (`vt-diffrhythm2`) pueden estar **activos a la vez**: cada uno escucha en su propio puerto libre de `127.0.0.1`, de modo que no chocan. Se arrancan y se paran desde **Entorno** (o con `POST /api/music/engines/{heartmula|diffrhythm2|clap}/start` y `/stop`, consulta `docs/http-api.md`); el arranque espera en segundo plano a que el servicio diga «listo» y, si no lo dice, el servicio se detiene y el panel muestra el motivo. No se paran solos al cerrar el servidor de la aplicación y no llevan `--restart`: tras reiniciar la máquina están parados.

En el mismo panel hay una tercera fila, **LAION-CLAP** (`vt-clap`), que no es un generador: un modelo que compara audio con texto, parado hasta que lo arrancas. Con 5 canciones de estilo conocido no distinguió bien los géneros (todas las puntuaciones entre 0,5 y 0,67); aun así es una de las opciones para reconocer una canción (consulta «Sacarla de un vídeo o audio»). El servicio se compila con `scripts/get-services.sh --only lionclap` y los pesos (unos 600 MB) van en `models/music/clap`; ofrece `GET /health` y `POST /classify`.

Si quieres los dos a la vez, pon HeartMuLa (necesita unos 8 GB a pleno trabajo) en la tarjeta de 16 GB y DiffRhythm2 (unos 5,6 GB) en la de 12 GB.

**Memoria en reposo** (medida en esta máquina, RTX 4070 de 12 GB + RTX 5060 Ti de 16 GB, 30 GB de RAM; la VRAM incluye unos 450 MiB del escritorio en la 4070):

| | Recién arrancado | Tras una canción (en reposo) | Durante una canción | Canciones |
|---|---|---|---|---|
| DiffRhythm2 | 0,3 GB de RAM, 0 de VRAM propia | 7,5 GB de RAM (el modelo espera en RAM), la VRAM vuelve a la base | 5,6 GB de VRAM | 1.ª 20 s, 2.ª 8 s (40 s de música) |
| HeartMuLa | 0,35 GB de RAM, ~150 MiB de VRAM (contexto CUDA) | 4,5 GB de RAM, ~220 MiB de VRAM | 8 GB de VRAM | 1.ª 59 s, 2.ª 17 s (20 s de música) |

DiffRhythm2 deja el modelo **en RAM entre canciones** y lo pasa a la GPU solo mientras hace una; al terminar lo devuelve y vacía la caché de la GPU, de modo que dos servicios activos no ocupan VRAM en reposo. HeartMuLa ya liberaba la GPU entre canciones y vuelve a leer los pesos del disco, que el sistema suele tener en su caché de RAM. Es memoria que el sistema puede reclamar: con los dos activos, cargar HeartMuLa empujó a swap el modelo en reposo de DiffRhythm2, y su siguiente canción tardó 13 s en lugar de 8.
