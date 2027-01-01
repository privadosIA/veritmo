# De una historia a una película

[English version](STORY_TO_FILM.md)

Veritmo puede hacer un cortometraje a partir de una historia igual que hace un videoclip a partir de una canción: un director (un modelo, local por defecto) escribe un
**tratamiento** y los **planos narrativos** (qué pasa en cada lugar, quién está y qué dice), una persona mira cada paso y lo aprueba, y después se hacen las imágenes,
las voces y la música. Es el mismo director, las mismas imágenes del reparto y los mismos modelos de edición que el videoclip de una canción (ver
[MUSIC_MODE.es.md](MUSIC_MODE.es.md)); el flujo de las canciones no se toca. Las ideas de los pasos vienen de
[`local-director`](https://github.com/ratneshjha/local-director) (MIT; solo ideas, nada de código).

Una historia se hace **en un proyecto de vídeo** (`POST /api/projects` con `output.mode: video`); todo cuelga de `/api/projects/{id}/story` y cada ruta responde el mismo
objeto (`StoryView` en [openapi.yaml](../internal/server/openapi.yaml)), cuyo `next` dice el paso que toca. Los ficheros están en la carpeta `story/` del proyecto.

## Los pasos

| # | Paso | Ruta | Qué se hace |
|---|---|---|---|
| 1 | Historia | `POST /story` `{text, mode, seconds?, language}` | Se guarda el texto y el director escribe el **tratamiento**: sinopsis, aspecto (paleta, objetivo, época, grano), arco, reparto (nombre, género, descripción), lugares y **vestuario**. `mode` es `narrative` (lo que pida la historia) o `timed` (unos `seconds`). |
| 2 | Tratamiento | `PUT /story/treatment` | La persona lo edita y lo aprueba (`approved: true`). |
| 3 | Planos | `POST /story/beats`, `PUT /story/beats` | El director escribe los planos con su **diálogo**. Quien habla sin estar en el plano, una línea de más de 220 caracteres, más de 4 personas o (en `timed`) una duración con más de un 15 % de desvío se pregunta otra vez una vez; lo que sigue mal queda en el `review` del plano. Unos planos con fallos no se pueden aprobar. |
| 4 | Reparto y vestuario | `POST /story/cast/{name}/reference`, `PUT` (imagen propia), `POST /story/costumes`, `POST /story/cast/approve` | La imagen de referencia de cada miembro; cada prenda es **la referencia del miembro redibujada con esa ropa** con el modelo de edición y la semilla del propio miembro, así que la cara sigue siendo suya. Una imagen ya hecha se reutiliza. La persona aprueba el reparto y su vestuario juntos. |
| 5 | Voces | `GET/POST/PUT /story/voices` | Cada miembro que habla recibe una voz de Piper instalada del idioma de la historia que case con su género y que no tenga otro miembro; la persona puede cambiarla y escucharla con `POST /api/tts/preview`. Las voces de la biblioteca de voces de referencia (`chatbox:<id>@chatterbox|qwen3`, ver [CHATBOX_VOICES.es.md](CHATBOX_VOICES.es.md)) se ofrecen aparte en `offered.chatbox` y se pueden elegir para cualquier miembro, nunca por la asignación automática. Una voz que no está instalada sale con la petición que la instala (`POST /api/downloads {"id"}`). |
| 6 | Prompts | `POST /story/prompts`, `PUT /story/prompts/{scene}`, `POST /story/prompts/{scene}/rewrite` | El prompt de imagen, el movimiento, la cámara y el tamaño de plano de cada plano, de ocho en ocho. Un plano donde alguien habla nunca es abierto. |
| 7 | Música | `POST /story/score` | `{generate: true}` hace una pista instrumental con el modo música; o `{project, track}`, `{file}`, `{none: true}`. |
| 8 | Película | `POST /story/project` `{dry_run?, subtitles?, lipsync?}` | Las escenas del proyecto pasan a ser los planos. Después una ejecución del proyecto hace la película. |

## Cuánto dura un plano

El diálogo pone el tiempo. Cada línea se dice una vez con su voz (se guarda por lo que la hace, nunca se dice dos veces) y se mide. Un plano dura la suma de sus líneas más
0,4 s entre líneas y 0,6 s al final; un plano de más de 10 s se corta en el límite de una línea (o, dentro de una línea larga, en su última pausa). Un plano sin líneas es
silencio durante sus `seconds` (4 s si no dice ninguno). Los `shots` de la respuesta traen el id de cada escena (`b01`, `b01a`, `b01b`...), sus líneas y sus segundos.

## Vestuario: cambia la ropa, no la cara

Una prenda es `{member, place | from_beat..to_beat, look}` en el tratamiento. Su imagen se dibuja a partir de la imagen de referencia del miembro, no desde palabras, así que un
miembro con impermeable en el muelle sigue siendo la misma persona que en el pasillo. Si la persona cambia la imagen del miembro o la ropa, solo se vuelve a dibujar esa prenda.

## La película

`POST /story/project` escribe, en el mismo proyecto, una escena por plano:

- el **diálogo** es el audio de la escena (`lines` en [SCENES_YAML.md](SCENES_YAML.md#lines-a-conversation-in-a-scene)): cada línea con la voz de su personaje, colocada en el tiempo;
- la **imagen** se dibuja desde el prompt del plano o, donde hay gente en pantalla, redibujando su referencia o su prenda con el modelo de edición (un modelo de edición que
  admite una sola referencia deja fuera a los demás, y `warnings` lo dice);
- la **música** va debajo como `bgm`, bajada mientras alguien habla;
- `subtitles: true` pone el diálogo en pantalla (`dialogue.ass` en las fuentes);
- `lipsync: true` pide la sincronía labial donde se puede, con el diálogo del propio plano ([LIPSYNC.es.md](LIPSYNC.es.md)). El servicio sigue una cara y no puede elegir cuál: un plano con dos
  voces, o con caras que no distingue, **se deja como está** y la revisión lo dice; un primer plano tampoco lleva lip sync (ahí se notan sus defectos).
- `speech: "model"` hace que **el modelo de vídeo diga las frases** en vez de las voces del reparto (ver [habla el modelo](#habla-el-modelo)).
- `animation_engine` (`ltx-2.3` o `minimax-h3`) elige el modelo que mueve las imágenes, sin editar antes la configuración del proyecto. Sin él se conserva la animación del proyecto. La respuesta nombra el motor usado (`animation_engine`), también en un `dry_run`; un motor que no está instalado da `422` con su nombre y cualquier otra palabra `400`. Cambiar de motor parte de los ajustes propios de ese motor (no se arrastran los ficheros ni los LoRA del otro); nombrar el motor que el proyecto ya tiene conserva sus ajustes. MiniMax H3 solo anima: con `speech: "model"` se rechaza (`409`), y `animation_engine: "ltx-2.3"` cambia un proyecto que animaba con él.

Todo debe estar aprobado y, salvo que hable el modelo, cada hablante debe tener una voz instalada (el `409` dice qué falta). `dry_run` responde la película sin hacerla. La definición que tenía el proyecto
se guarda como versión.

## La música

Sin motor de música (o sin sus modelos) no se hace nada y `score.left` dice por qué: **la película se hace sin música, y lo dice**. La música de `{generate: true}` es una pista
del proyecto `<id>-score`; la película la usa cuando su ejecución ha terminado (`score.run_id`), y `score_left_out` lo dice si todavía no.

## Qué se midió y qué no

Los pasos, los tiempos, las comprobaciones, las voces por género, el vestuario, la película y sus rechazos están probados con un modelo guionizado, un Piper y un ffprobe falsos y un
motor de edición falso. Además se hizo una película a mano con los motores reales (2026-12-16, una RTX 4070 y una RTX 5060 Ti, el director `gemma4:26b` en Ollama): una historia de dos
personajes y dos lugares, 62 s de diálogo escrito, 56,2 s de película a 1280x720.

| Paso | Resultado real |
|---|---|
| Tratamiento y planos (`gemma4:26b`) | Los planos del director sumaban 45 s para los 60 s pedidos, se preguntó otra vez y siguió corto: es un fallo del plan, y la persona añadió diálogo hasta que cupo (62 s planeados, 56 s medidos con las voces) |
| Voces (Piper, `es_AR-daniela-high` y `es_ES-sharvard-medium`) | Cada línea dicha una vez (12 líneas), los planos cortados por sus duraciones reales (de 6,2 a 10,2 s) |
| Imágenes de referencia | 26 s cada una (SDXL Juggernaut). **Un hombre salió dibujado como mujer**: la descripción no lo decía y el género de la historia no iba en el prompt; arreglado (`FoldGenders`) |
| Vestuario (Qwen-Image-Edit Q4) | 558 s para dos. La cara, el pelo y el cuerpo se mantienen, la ropa cambia |
| Música (`ace-lm` + `ace-synth`) | 12 s para 58,2 s de música instrumental; la película la mezcla bajo el diálogo |
| La película (8 planos, imágenes fijas redibujadas con Qwen-Image-Edit, subtítulos, lip sync) | 15 min 48 s en total; el lip sync (MuseTalk) tardó de 14 a 23 s por plano |

La película enseñó además dos cosas, ya arregladas: un plano donde habla una persona y hay una segunda en pantalla (aunque el modelo de edición solo redibuje una cara) no lleva lip sync, y con
dos tarjetas el servicio de lip sync, que hace un clip a la vez, contestó `409` al segundo plano de una ejecución: ese plano conserva su clip y una segunda ejecución (todo lo demás está en
caché) le hace el lip sync. El lip sync sigue siendo experimental: un primer plano deja ver sus defectos, así que un primer plano no lleva lip sync (el aviso dice que pidas un plano medio) y en esta película los planos de un solo hablante se reescribieron como planos medios.

El género de una voz sale del catálogo (`gender` de una entrada de voz) o de su propia tarjeta, nunca de su nombre: donde ninguno lo dice, la voz es *sin especificar* y solo se da a un
miembro cuyo género la historia no indica. Las imágenes no tienen animación: añade `defaults.animate` al proyecto antes de hacer la película para animar cada plano.

## Empezar de nuevo

`DELETE /api/projects/{id}/story` tira la historia entera (texto, tratamiento, planos, voces, prompts, música, las imágenes del reparto y de los vestuarios y las líneas habladas) para que el proyecto
empiece de cero: `GET .../story` responde `next: story` sin `input`. Lo que la historia ya hizo se queda (las escenas del proyecto, sus `sources/` y la canción de la música, que es un proyecto aparte).
`204` haya historia o no, `409` mientras un modelo la escribe, `404`/`422` como las demás rutas.

## Listar las historias

Un proyecto que tiene una historia se lista con `kind: "story"` (`GET /api/projects` y `GET /api/storage`), y `GET /api/projects?kind=story` deja solo esos, para que un dashboard pueda ofrecer «mis historias» aparte de los demás proyectos de vídeo. El tipo se deriva de la carpeta `story/` del proyecto: aparece cuando se escribe la historia o cuando se importa un paquete que la trae, se mantiene en cada guardado del proyecto y se va cuando `DELETE .../story` tira la historia. Un duplicado del proyecto no se lleva la historia (su carpeta no se copia) y por eso no lo es. El proyecto sigue siendo de tipo `video` y conserva su `client`.

## Llevarse una película: el paquete

`GET /api/projects/{id}/export?format=zip` lleva consigo la historia de una película: `story/story.json` (el tratamiento, los planos, las aprobaciones, las voces, los prompts del director de cada plano, la música y
las líneas medidas) y las imágenes del reparto y de los vestuarios (`story/cast/`, `story/costumes/`), junto a `scenes.yaml` y `sources/`. Las líneas habladas (`story/lines/`) son una caché y se quedan fuera: el paso
de las voces las rehace. Al importar el paquete (`POST /api/import/package/preview` y luego `/confirm`) la historia vuelve en el paso en que estaba: la película se puede editar y volver a hacer, no solo ejecutar.
Lo que la historia nombra y es del proyecto de origen se vuelve portable: una música que era una canción de otro proyecto pasa a ser el fichero de música del paquete (el `bgm` de la película), o la película va sin
música y el informe lo dice; una voz que esta máquina no tiene sale en `story.missing_voices` y el paso de las voces ofrece las instaladas. Una historia que no se puede leer entera es un `problem` de la vista previa
y el proyecto se crea sin ella. El formato dataset no puede llevar una historia (`X-Export-Notes` lo dice).

## Habla el modelo

Las voces de Piper se entienden pero son frías, y el lip sync que las acompaña es experimental y se nota. `speech: "model"` hace la
película de otra manera: **LTX 2.3 dice cada frase él mismo**, así que la voz, la expresión y la boca salen de un solo clip y no hace falta lip sync.

- La animación del proyecto pasa a ser LTX 2.3 con `model_audio` y `model_audio_speech` (ver [SCENES_YAML.md](SCENES_YAML.md#faster-video-with-audio-ltx-23)); el modelo debe estar instalado (`422` si no).
- Cada frase es un clip propio, desde la imagen del plano, pedido como *el movimiento del plano y luego «The woman Marta says clearly in Spanish, with feeling: "…"»* (el idioma es el `language` de la historia; solo se ha medido en español): se nombra al que habla con lo que
  dice la historia de él o ella, porque un plano puede mostrar a dos personas. Un plano mudo es un clip de sus segundos.
- Un clip dura lo que piden sus palabras (unas 2,5 palabras por segundo y 1,2 s más: la voz empieza al cabo de un momento y una palabra después de la última se corta), sobre los fotogramas del motor (8k+1). Una frase
  que no cabe en 185 fotogramas (7,7 s: medido en una tarjeta de 16 GB a 768x416, con 177 y 185 arranca y con 193 o más falla al preparar los pesos) se corta en sus pausas, en varios clips
  (`b01-1`, `b01-2`).
- No hace falta voz (se puede saltar el paso de las voces), `lipsync` se ignora (los avisos lo dicen) y los subtítulos se colocan sobre los clips (se da por hecho que la voz empieza medio segundo después).
- Cuesta tiempo: unos 45 s de tarjeta por cada segundo de película (un clip de 7 s tardó 320 s en una RTX 5060 Ti), frente a los segundos de las voces. Las caras son algo menos estables que un fotograma
  redibujado y los rojos salen saturados en el único clip que se miró (no se midió más).
