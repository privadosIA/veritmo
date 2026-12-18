# La receta en cada archivo

Cada imagen, vídeo, canción y modelo 3D que hace Veritmo dice cómo se hizo, como los de las herramientas de imagen habituales: abre el archivo en Veritmo y puedes rehacerlo o usarlo como entrada de un dataset. Lo mismo vale para las imágenes y vídeos que hizo **ComfyUI**, en los grafos habituales.

Por defecto **un archivo lleva sus prompts** (como los de ComfyUI): lo que escribes en la escena está en la imagen. El [ajuste de privacidad](#privacidad) lo reduce y `veritmo strip` lo quita.

## Qué lleva un archivo

Tres capas, cada una en su sitio del contenedor:

| Capa | Qué es | Dónde |
|---|---|---|
| `parameters` | El texto de las herramientas de imagen habituales: el prompt, `Steps`, `CFG scale`, `Seed`, `Size`, `Model`. Lo lee cualquier herramienta que lea ese formato. | PNG: trozo `tEXt` `parameters`; MP4: etiqueta `parameters` |
| `veritmo.dataset` | La entrada del dataset que escribe [`veritmo export`](IMPORT.md#export-take-a-project-to-another-installation) para esa escena: `[id, título, lora_info, full_prompt]`. Es lo que lee `veritmo import`, así que el archivo sirve como entrada de dataset. | PNG: `iTXt` `veritmo.dataset`; MP4: etiqueta `veritmo_dataset` |
| `veritmo.recipe` | La receta (JSON, `v: 1`): el motor, los ajustes resueltos (con los que se calcula la caché), los ficheros de modelo con su SHA-256 y las licencias que necesitan, las LoRAs, las imágenes de las que salió (por hash) y, en un vídeo final, las recetas de sus escenas. | PNG: `iTXt` `veritmo.recipe`; MP4: etiqueta `veritmo_recipe` |

Los valores de más de 2 KiB van comprimidos (`deflate:` y base64). Los lectores tienen límites (1 MiB de metadatos, 4 MiB descomprimido, 2000 partes): un archivo que los pase se lee como si no tuviera receta. Una receta de una versión más nueva se lee en lo que esta versión conoce.

Qué la lleva: las imágenes y clips de las escenas en modo `video` e `images`, el vídeo final de un proyecto (con las recetas de sus escenas como partes: imágenes, clips y los gráficos que dibuja una página o Blender), las canciones del modo `music`, los modelos del modo `models3d`, las piezas en que se trocea una canción para un videoclip (cada WAV y MP4), lo que hacen `POST /api/generation/*` y la API de retoque de imagen, y lo que producen las herramientas de edición de vídeo (alargar, escalar, interpolar, reencuadrar, control de movimiento, quitar fondo, profundidad), que listan como parte la receta del vídeo del que partieron. Una canción que trajo la persona es suya: se copia como vino y nunca se reescribe.

### Dónde guarda cada contenedor la receta

El contenedor se lee por el contenido del archivo, nunca por su nombre.

| Contenedor | `parameters` | `veritmo.recipe` y `veritmo.dataset` |
|---|---|---|
| PNG | `tEXt parameters` | `iTXt` (comprimido) |
| WebP | EXIF `UserComment` | atributos XMP `veritmo:recipe` y `veritmo:dataset` (un WebP simple pasa al formato extendido, la imagen no se recodifica) |
| MP4, MOV, WebM, MKV | etiqueta `comment` | etiquetas `veritmo_recipe`, `veritmo_dataset` (los flujos se copian) |
| MP3 | ninguno | fotogramas ID3v2 `TXXX` (los demás fotogramas y el audio se copian byte a byte) |
| WAV | ninguno | un trozo RIFF `vrtm` con el JSON tras el audio y una nota `LIST/INFO` que lo dice; las muestras no cambian |
| FLAC, Ogg, Opus | ninguno | comentarios Vorbis `VERITMO_RECIPE`, `VERITMO_DATASET` |
| GLB | ninguno | `asset.extras.veritmo` |

La receta de una canción lleva su pista (con la semilla con que se hizo) y los ajustes del generador, para poder rehacerla; la de un modelo 3D, su entrada de `models` con la semilla y el detalle con que se hizo; la de un gráfico, su escena. Una pieza de una canción troceada nombra la canción por su hash y dice dónde se cortó: se recompone troceando la canción otra vez.

**Nunca se escribe**, sea cual sea el nivel: un directorio (solo nombres de fichero), un usuario, un host, un token o la clave de un proveedor, el texto de una fuente privada (solo su hash) ni las etiquetas de un dashboard.

## Rehacerlo o usarlo como entrada de dataset

```bash
bin/veritmo import imagen.png                          # describe la receta y los modelos
bin/veritmo import imagen.png -o otra-vez.yaml         # escribe el scenes.yaml que lo rehace
bin/veritmo import clip.mp4 --as dataset -o entrada.json   # escribe la entrada del dataset
```

O `POST /api/import/file` (el archivo como cuerpo o como parte `file` de un formulario), que responde el mismo plan; `again` va a `POST /api/import/confirm` y `dataset` a `POST /api/import/preview`.

Los modelos del archivo se marcan según lo que tiene **este** servidor: `present` (instalado), `missing` (el catálogo lo tiene y no está instalado; `catalog_id` dice la entrada), `unknown` (no está en el catálogo) o `licence` (necesita una licencia que nadie aceptó aquí: MiniMax H3, Ideogram, Krea 2, FLUX.1 Kontext…). **Ese elemento se rechaza** (`refused` dice qué licencia) hasta que se acepte (`POST /api/licences/{id}/accept` lo registra sin instalar nada, también con el modelo ya en disco); la entrada de dataset se sigue ofreciendo, porque no necesita ningún modelo.

Rehacerlo usa los mismos ajustes y la misma semilla: en un servidor con los mismos modelos da la misma imagen. Una imagen que era una edición de otra, o una animación que partía de una imagen, la lista en `inputs`: no está en el archivo, y sin ella el resultado difiere.

## Archivos de ComfyUI

ComfyUI escribe el **grafo de la API** en sus imágenes (`prompt`) y, guardado con *Save (API format)* o con *Save*, en un archivo de workflow `.json`, que `POST /api/import/file` abre como una imagen que lo lleva (se lee por su contenido). Se abren los dos formatos: el de la API (un objeto cuyas claves son ids de nodo, cada uno con `class_type` e `inputs`; también vale `{"prompt": grafo}`) y el del editor (`nodes` y `links`), que primero se convierte en el grafo de la API: sus widgets se leen por posición con una tabla de cada clase de nodo (un nodo cuyo número de widgets no coincide con su tabla se avisa como ilegible, sus enlaces se conservan y nada se lee a ojo), y se resuelven los subgrafos, los nodos de grupo, los nodos en bypass o silenciados, Reroute, Set/Get y los widgets convertidos. Cualquier otro JSON es `415`. Veritmo recorre el grafo desde el nodo de salida y traduce los habituales a una escena: texto a imagen, imagen a imagen (el denoise pasa a ser la fuerza), cadenas de LoRAs e imagen a vídeo con Wan 2.2 (también los dos expertos) y LTX 2.3, con los nodos personalizados más usados (cargadores y guardadores de Video Helper Suite, KJNodes, IPAdapter como imagen de referencia; los preprocesadores de ControlNet se conocen y se avisan con lo que le faltará al resultado). El checkpoint, los UNET, los codificadores de texto y el VAE pasan a ser los modelos de la escena, emparejados **por nombre** con el catálogo. El código de ComfyUI no se ejecuta ni se carga ningún nodo personalizado. [Desde ComfyUI](FROM_COMFYUI.es.md) explica qué esperar, con la cobertura medida sobre 851 workflows reales ([COMFYUI_COVERAGE.md](COMFYUI_COVERAGE.md)).

Los modelos que un workflow nombra con dirección (`properties.models`, los que ComfyUI ofrece descargar) se proponen en el plan `install`, y cada uno pasa por la misma comprobación de licencia que un modelo del catálogo: Veritmo lee la licencia en su página de Hugging Face, muestra una permisiva (Apache, MIT…) y pide que la persona acepte cualquier otra (también si la página no se puede leer o el host no es Hugging Face); un modelo con acceso restringido en Hugging Face necesita la clave de una cuenta que aceptó sus términos. No se descarga nada de una dirección que la persona no haya confirmado. Un modelo descargado así se guarda con un registro de su origen (`origin: comfyui` y su licencia, en `GET /api/assets`), para que un cliente lo etiquete y lo borre como cualquier otro.

Lo que no se traduce se lista en `report` y `differs` es verdadero: ControlNet, inpainting, condicionado regional, nodos personalizados, hires y refiner, ampliaciones, el scheduler (Veritmo no tiene), LoRAs en un motor de vídeo que no las admite. Cada línea dice su **efecto** (qué le faltará al resultado), y el mismo informe va en `entries` como datos: `{part, what, effect, kind}` con `kind` `untranslated`, `approximated` (un hires fix, un sampler que empieza en el paso 10 y se muestrea entero) o `asked` (una imagen que el archivo no traía). Un grafo de más de 2000 nodos o 4 MiB se rechaza.

## Imágenes de AUTOMATIC1111, Forge, SD.Next, SwarmUI e InvokeAI

La misma ruta abre las imágenes de los otros generadores, por lo que escriben en el PNG, y responde con la misma forma con `source` `a1111`, `swarmui` o `invokeai`:

- **AUTOMATIC1111, Forge, SD.Next** (el texto `parameters`): el prompt y el negativo, pasos, sampler (y el schedule, que Veritmo no tiene y se avisa), CFG, semilla, tamaño, etiquetas `<lora:nombre:peso>`, embeddings, imagen a imagen (`Denoising strength`, la imagen se pide en `inputs`), hires fix (aproximado: se hace una vez al tamaño, se avisa), y los hashes del modelo, de las LoRAs y de los embeddings, y los recursos de Civitai que la imagen lista. ADetailer, unidades de ControlNet, máscaras de inpainting, hypernetworks y cualquier ajuste que Veritmo no conozca se avisan con su efecto.
- **SwarmUI** (`sui_image_params`): los mismos ajustes con sus LoRAs y pesos y la imagen inicial con su creatividad; lo que no tiene equivalente se avisa.
- **InvokeAI** (`invokeai_metadata`): lo mismo; sus hashes son BLAKE3, que no se pueden buscar, así que sus modelos se emparejan solo por nombre.

### Encontrar los modelos por su hash

Un modelo se busca entre los instalados por su **nombre**, luego por su **SHA-256**, luego por **AutoV2** (los 10 primeros caracteres hexadecimales del SHA-256, lo que A1111 escribe como `Model hash`) o un prefijo más corto, y después contra los hashes del catálogo. Los hashes de la carpeta de modelos se guardan en la base de datos (tabla `model_hashes`) y se refrescan en segundo plano con la prioridad más baja: un archivo solo se vuelve a leer si cambian su tamaño o su fecha, así que una carpeta de modelos de muchos gigas se lee una vez. Un modelo instalado con otro nombre está `present` (`installed_as`, `matched_by`) y la escena apunta a ese archivo. Un modelo que no está instalado se lista con su nombre, sus hashes y su `civitai_version_id`; **solo la edición privada** ofrece descargarlo de Civitai (bajo la licencia de su página, con la clave de la cuenta); la edición pública dice que no descarga de Civitai y no trae nada.

## Lo que no se tradujo, para enviar

`POST /api/import/file?report=export` responde solo el archivo `untranslated.json` (también en `untranslated` de la respuesta normal): cada clase de nodo, ajuste o extensión que quedó fuera, con cuántas veces aparece, y cuántas entradas de cada tipo tuvo el informe. No lleva prompt, ni nombres de archivo o de modelo, ni rutas, y Veritmo no lo envía a ningún sitio: la persona lo guarda y decide si lo manda. Es lo que dice qué nodo traducir después.

## Guardar un archivo abierto como plantilla

`POST /api/templates {from_import: <la respuesta de la importación>, name}` guarda la escena como plantilla: el prompt, el negativo y las imágenes que pide son lo que se rellena, y los ajustes, las LoRAs y el tamaño quedan fijos. `GET /api/templates` las lista y `DELETE /api/templates/{id}` borra una. `POST /api/projects/{id}/scenes/from-template {template, values: {prompt?, negative_prompt?, seed?, inputs?}, scene_id?, with_defaults?}` añade a un proyecto una escena con valores nuevos (una imagen es un archivo de las fuentes del proyecto). El modelo, el sampler, los pasos y el tamaño son ajustes del proyecto: solo se copian con `with_defaults`, y `defaults_differ` dice cuáles tiene el proyecto de otra manera.

## Una canción que trajiste

El vídeo de una [canción propia](MUSIC_MODE.es.md#tu-propia-canción) (un videoclip o una pieza de música en movimiento) nombra la canción en su receta: `own_song`
con su título, el SHA-256 de su audio y su duración en segundos. El audio nunca va en el archivo, ni su letra más allá de lo que la capa de dataset tenga de las
escenas. Al abrir ese vídeo la canción aparece en `sources` como `{kind: "song", state: "bring"}` y `report` lo dice: nadie puede descargarla, quien tiene el vídeo
tiene que traer la canción (el hash dice si es la misma) para rehacerlo. Solo se escribe en el nivel `full`, como el resto de la receta.

Un [vídeo con letra sobre un vídeo tuyo](MUSIC_MODE.es.md#letra-sobre-tu-vídeo) nombra también ese vídeo: `own_video` con los mismos tres campos
(`{kind: "video", state: "bring"}` en `sources`); el hash es el de la copia que guardó la pieza (el mismo archivo salvo que el vídeo tuviera una tasa de fotogramas
variable, que se reescribe a una constante). El vídeo tampoco va en el archivo y nadie puede descargarlo.

## Privacidad

`metadata` fija cuánto lleva cada archivo: `full` (por defecto: `parameters`, dataset y receta), `dataset` (`parameters` y dataset), `basic` (solo `parameters`) o `none` (nada). Se fija para el servidor (`PUT /api/settings {"metadata": "basic"}`; vacío lo quita) y para un proyecto (`metadata:` en `scenes.yaml`); **gana el proyecto**. Vale para los archivos que se hagan desde entonces.

Para compartir un archivo que ya la lleva:

```bash
bin/veritmo strip imagen.png clip.mp4         # en el sitio: quita la receta y el texto de generación de otras herramientas
bin/veritmo strip --all imagen.png            # también todos los textos del archivo (título, autor, descripción)
```

o pide al servidor una copia: `GET /api/projects/{id}/artifacts/out/…?strip=true` (`all` para todos los textos). El archivo del proyecto conserva su receta. El zip de un proyecto (`GET /api/projects/{id}/export?format=zip&strip=true`) deja fuera la receta de sus `sources/` del mismo modo.

Lo que ningún nivel escribe: un directorio, un usuario, un host, una dirección de este equipo, una clave o token, el texto de una fuente privada (una canción que trajo la persona) ni una ruta dentro de la carpeta de modelos (solo el nombre del archivo y su hash).

`scripts/check-docs.sh` falla si una imagen o vídeo del repositorio (`README`, `docs/`, los ejemplos) tiene en sus metadatos un directorio, un usuario o un host de una máquina; mira en imágenes, vídeos, canciones y modelos 3D.

## Un workflow de ComfyUI se convierte en un proyecto que se puede crear aquí

Los ficheros de modelo que nombra un grafo vienen con su nombre suelto; `again` les da la ruta que tienen en esta máquina (uno del catálogo donde el catálogo lo pone, cualquier otro bajo `models/`, las LoRA bajo `models/loras/`). En un clip de LTX 2.3 o MiniMax H3, los ficheros del motor que un grafo nunca lleva (el codificador de texto, los VAE, los conectores) se rellenan con la entrada instalada aquí, y lo que el grafo nombra (su checkpoint, sus LoRA) se queda: son las necesidades del plan de instalación de abajo. La respuesta lista en `notes` lo que escribió; con el motor sin instalar, `notes` lo dice y `again` conserva lo que nombraba el grafo.

## Instalar lo que un archivo necesita

Un archivo abierto en otra instalación puede necesitar modelos, LoRAs o programas que esa instalación no tiene. La respuesta de `POST /api/import/file` trae entonces `install`, el **plan**, hecho antes de descargar nada:

- **Cómo se resuelve.** Cada modelo se busca por hash entre lo instalado (un archivo con otro nombre y el mismo contenido se reutiliza) y luego en el catálogo. Una entrada del catálogo trae su conjunto entero (modelo, codificador de texto, VAE, una LoRA turbo) y el programa en que corre su motor; una LoRA trae el modelo sobre el que va; nada sale dos veces.
- **Qué dice el plan.** Qué instalar (con su tamaño), qué ya está, las licencias que aceptar, las claves que faltan (Hugging Face, Civitai), el disco que ocupa frente al que hay, cómo corre el resultado en este equipo (`yes`, `tight`, `no`) y, aparte, lo que no se puede resolver con lo que hacer.
- **Fuera del catálogo.** Un archivo que no está en el catálogo pero cuya dirección anotó la receta o un workflow de ComfyUI se propone solo en un host permitido (huggingface.co, civitai.com, github.com y los que se añadan en `import_hosts` de los ajustes: `PUT /api/settings {"import_hosts": ["host.example"]}`, solo nombres de host) y en un formato seguro (`.safetensors`, `.gguf`); un `.ckpt` o `.pt` (pickle) no se instala nunca. La dirección solo se sigue cuando la persona ha visto el host y el archivo. Sin hash se marca como no verificable, salvo en Hugging Face, de quien se usa su SHA-256. Sin dirección, el plan pide el archivo: vale cualquiera con el hash que anotó la receta, y se acepta con el nombre de la receta (`POST /api/import/drop`). Un workflow de ComfyUI guardado en formato API solo nombra sus modelos, sin dirección ni hash (el formato del editor, guardado con «Save», trae `models: [{name, url, directory}]` y se lee): la persona puede decir dónde está uno con `urls` en `POST /api/import/plan` (el plan se rehace, con el host y la licencia a leer antes de confirmar nada) o en `POST /api/import/install`, o dar el archivo por su nombre (`POST /api/import/drop?name=…`: sin hash que comparar, solo se acepta un `.safetensors` o `.gguf` entero y se marca como no verificado).
- **Encontrar dónde está un archivo que falta.** `POST /api/import/find {install_id}` pregunta a Hugging Face, solo cuando se llama, qué repositorios tienen un archivo con exactamente el nombre que le falta al plan y sugiere hasta tres (primero el del propio autor, con su licencia y tamaño). Solo se envía el nombre del archivo; no se descarga ni se elige nada: la que la persona escoge va como `urls` a `POST /api/import/plan`, con las mismas comprobaciones de host, licencia y hash que una dirección escrita a mano. `PUT /api/settings {"import_search": false}` apaga la búsqueda. `sources` (`["huggingface", "civitai"]`) elige los sitios; sin ella solo se busca en Civitai lo que Hugging Face no tiene, y solo en la edición privada (la pública no descarga de Civitai). Una sugerencia de Civitai dice que necesita tu clave de Civitai y da la página del modelo, donde está su licencia; los modelos que Civitai marca para adultos los deja fuera un servidor que los oculta.
- **Un equivalente instalado.** Para un checkpoint de LTX 2.3, MiniMax H3 o Wan 2.2 que el plan no puede conseguir y del que la máquina tiene otra versión, `install.unresolved[].alternatives` ofrece la instalada y lo que cambia (por ejemplo un Q4 en lugar del checkpoint fp8). Solo se usa si la persona lo pide (`use` de `POST /api/import/plan`), que responde el `again` con la ruta instalada.
- **Instalar.** `POST /api/import/install` lanza las descargas de lo que la persona aceptó: una licencia solo si la petición la lista (el servidor nunca acepta una), una dirección de fuera solo si se confirma. Cada archivo se comprueba contra su SHA-256; el que no coincide se borra y esa descarga falla. Al terminar, se rehace el elemento.

Desde la terminal: `veritmo import archivo.png --install` imprime el plan y pregunta; `--yes` responde a «¿instalar esto?» pero nunca a una licencia (hay que escribir su id) ni a una dirección de fuera.

Los programas (motores) del plan se nombran y se comprueban por si están en el equipo; instalarlos es cosa de la página de Entorno y de `veritmo setup`.
