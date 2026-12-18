# Desde ComfyUI

Veritmo abre los workflows y las imágenes de ComfyUI y convierte lo que puede en una escena propia. No ejecuta ComfyUI ni carga ningún nodo personalizado: **lee** el grafo y dice qué encontró. Esta página dice qué esperar.

## Qué se puede abrir

- Un workflow `.json` guardado con *Save* (formato del editor, con sus subgrafos y nodos de grupo) o con *Save (API format)*.
- Una imagen o un vídeo que hizo ComfyUI: lleva su grafo.
- Suéltalo en **Abrir un archivo** (o `POST /api/import/file`). No se crea nada hasta que confirmes.

## Qué sale

De los workflows que traduce (texto a imagen, imagen a imagen, cadenas de LoRAs, imagen a vídeo con Wan 2.2 y LTX 2.3):

- la **escena**: prompt, negativo, semilla, pasos, CFG, sampler, tamaño, LoRAs con sus pesos, la imagen de la que parte el clip;
- los **modelos** que nombra (checkpoint, UNET, codificadores de texto, VAE, LoRAs) emparejados por nombre y por hash con lo instalado y con el catálogo, y el plan para descargar los que faltan, cada uno bajo su licencia;
- las **entradas**: imágenes y vídeos que el grafo cargaba y que el archivo no trae. Se las das a la escena;
- el **informe**: cada parte que no se tradujo, se aproximó o se te pide, con lo que le faltará al resultado («nodo personalizado X: no traducido, las caras no se redibujarán»).

## Qué no sale

Un workflow que hace audio, 3D, texto o algo que Veritmo no tiene lo dice y no da escena. Las partes sin equivalente (ControlNet, prompts regionales, un refiner o un hires, nodos personalizados que procesan la imagen) se dejan fuera y **se listan con su efecto**, y el resultado será distinto del que dio ComfyUI. Medido sobre los 851 workflows de la biblioteca de plantillas del propio ComfyUI (MIT): 17 se traducen enteros, 212 en parte y 622 no dan escena (casi todos son audio, 3D, texto o herramientas que Veritmo no hace). La lista, nodo por nodo, con cuántos workflows usan cada uno, está en [COMFYUI_COVERAGE.md](COMFYUI_COVERAGE.md); se regenera con `go test ./internal/project/comfyimport -run TestCorpusCoverage -update` (con `VERITMO_CORPUS_DIR` para el conjunto completo).

El formato del editor se lee por posición: cada clase de nodo tiene una tabla de sus widgets. Un nodo cuyos widgets no coinciden con su tabla (un nodo personalizado que cambió entre versiones) se avisa como ilegible y se conservan sus enlaces; Veritmo nunca lee un valor a ojo.

## Ayúdanos a traducir el siguiente nodo

Abre el archivo y guarda **lo que no se tradujo** (`POST /api/import/file?report=export`). El archivo lista clases de nodo, ajustes y extensiones con cuántas veces aparece cada uno, y nada más: ni prompt, ni nombres de modelo o de archivo, ni rutas. Veritmo no lo envía a ningún sitio: tú decides si lo mandas. Los nodos que más aparecen en esos archivos son los que se traducen primero.

## Guardarlo como plantilla

Si un workflow es de los que vas a usar otra vez (un imagen a vídeo con tus LoRAs), guárdalo: **Guardar como plantilla**. Conserva los ajustes y deja para rellenar el prompt, el negativo y las imágenes; se aplica a cualquier proyecto con valores nuevos. Mira [Recetas](RECIPES.es.md#guardar-un-archivo-abierto-como-plantilla).

## Otros generadores

Las imágenes de AUTOMATIC1111, Forge, SD.Next, SwarmUI e InvokeAI se abren igual y sus modelos se encuentran por hash. Mira [Recetas](RECIPES.es.md#imágenes-de-automatic1111-forge-sdnext-swarmui-e-invokeai).
