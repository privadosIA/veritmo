# La API de Veritmo en diez minutos

[← Volver al README](../README.md) · [English version](QUICKSTART_API.md)

Veritmo es un motor con una API HTTP. Le pides una imagen, un vídeo, una canción o un modelo 3D; él elige el modelo que cabe en tu tarjeta, pone el trabajo en cola, lo ejecuta y guarda el resultado. Esta página hace uno de cada, desde la terminal, y luego otra vez desde JavaScript o Go.

**Todos los ejemplos de abajo se ejecutaron tal como están escritos**, contra un servidor de Veritmo en una máquina con dos tarjetas (una RTX 4070 de 12 GB y una RTX 5060 Ti de 16 GB). Junto a cada uno va lo que tardó: una tarjeta menor tarda más, y las opciones de vídeo que piden más memoria de la que tienes sencillamente no se ofrecen (mira [qué ofrece tu máquina](#qué-ofrece-tu-máquina)).

| Quiero | Llamada | Tarda (medido) | Da |
|---|---|---|---|
| [Una imagen](#una-imagen) | `POST /api/pictures` | 11 s | un PNG |
| [Un vídeo](#un-vídeo) | `POST /api/generations` | 1 min | un MP4 |
| [Una canción](#una-canción) | un proyecto de música y su ejecución | de 6 a 7 s para 40 s de canción | un MP3 |
| [Un modelo 3D](#un-modelo-3d) | `POST /api/models3d/generations` | de 26 a 28 s | un `.glb` |

## Antes de empezar

Hacen falta tres cosas.

**1. Un servidor.** Instala Veritmo ([la guía](INSTALL.es.md)) y arráncalo. Escucha en `http://127.0.0.1:4666` salvo que digas otra cosa. `GET /api/health` contesta sin clave, así que es lo más rápido para saber si está ahí:

```bash
curl -s http://127.0.0.1:4666/api/health      # {"status":"ok"}
```

**2. Su clave, si la tiene.** Un servidor tiene clave cuando se arrancó con una (`--token` o `VERITMO_TOKEN`) o corre como servicio; el que `veritmo setup` instala para escuchar solo en esta máquina no tiene ninguna, y tampoco existe su `~/.config/veritmo/token`. Con clave, cada llamada de `/api/` debe llevarla en una cabecera, `Authorization: Bearer <clave>`, y una llamada sin ella recibe `401 unauthorized`; la clave está en `~/.config/veritmo/token` en la máquina donde corre el servidor (`veritmo service token` la muestra cuando el servidor es un servicio). **Los ejemplos valen de las dos formas**: leen la clave de `VERITMO_TOKEN` o de ese fichero y, si no hay ninguna, no mandan cabecera.

**3. `curl` y `jq`** para los ejemplos de terminal (`jq` solo lee el JSON; vale cualquier herramienta que lo haga), y [Node 18 o posterior](https://nodejs.org) o [Go](https://go.dev) para los otros, sin instalar nada más.

Todos los ejemplos de terminal parten de estas tres líneas (`bash` o `zsh`: las esperas de abajo usan `[[ ]]`, que `sh` no tiene). `VERITMO_URL` y `VERITMO_TOKEN` cambian la dirección y la clave cuando el servidor está en otra máquina; no pegues la clave en un chat:

```bash
VERITMO=${VERITMO_URL:-http://127.0.0.1:4666}      # where the server listens
KEY=${VERITMO_TOKEN:-$(cat ~/.config/veritmo/token 2>/dev/null)}   # its key, if it has one
AUTH=${KEY:+"Authorization: Bearer $KEY"}         # no key, no header
```

### Qué ofrece tu máquina

`GET /api/generation/options` lista las formas de hacer un vídeo y los modelos que dibujan imágenes, cada uno con `available` y, cuando es `false`, un `reason` en palabras (`not installed`, `does not fit this machine: it needs 16 GB of VRAM…`). La primera que esté disponible es la de por defecto cuando una petición no dice `option`. Los ejemplos nombran la opción que usan, para que salgan igual en cualquier máquina que la tenga:

```bash
curl -s $VERITMO/api/generation/options -H "$AUTH" | jq -r '.video[] | select(.available) | .id'
```

Las hechas con los modelos del paquete esencial (la primera instalación) son `ad-low`, `ad-medium` y `ad-high` (AnimateDiff), para el vídeo, y `sd-1-5` para las imágenes.

## Una imagen

`POST /api/pictures` dibuja a partir de un texto: sin proyecto y sin imagen de partida. Contesta al momento (`202`) con un trabajo; tú sigues el trabajo y después coges la imagen. Un trabajo de imagen es el mismo objeto que usan las llamadas de retoque, así que se sigue en `/api/image-edits/{id}`.

![Una cabaña en un bosque de pinos nevado al anochecer, dibujada por Stable Diffusion 1.5 con la petición de abajo](media/quickstart-image.jpg)

*Lo que salió de la petición de abajo (11 s). La `seed` fija el dibujo, pero otra tarjeta puede dibujar la misma semilla algo distinto.*

**En la terminal:**

```bash
# 1. ask for it
ID=$(curl -s $VERITMO/api/pictures -H "$AUTH" -H 'Content-Type: application/json' -d '{
  "model": "sd-1-5", "width": 768, "height": 512, "seed": 3,
  "prompt": "a cozy wooden cabin in a snowy pine forest at dusk, dark blue twilight sky, warm yellow light glowing in the windows"
}' | jq -r .id)

# 2. follow it
while STATE=$(curl -s $VERITMO/api/image-edits/$ID -H "$AUTH" | jq -r .state); [[ $STATE == queued || $STATE == running ]]; do sleep 2; done
echo $STATE

# 3. take the picture
curl -s $VERITMO$(curl -s $VERITMO/api/image-edits/$ID -H "$AUTH" | jq -r '.results[0].image') -H "$AUTH" -o cabin.png
```

**Lo mismo en JavaScript.** Guarda esto como `veritmo.mjs`; los siguientes ejemplos lo usan también:

```js
// veritmo.mjs: what every call of these examples needs (Node 18 or later, nothing to install)
import { readFileSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";

export const base = process.env.VERITMO_URL ?? "http://127.0.0.1:4666";
// the key, if the server has one: VERITMO_TOKEN, or the file of a server on this machine; no key, no header
let key = process.env.VERITMO_TOKEN;
try { key ??= readFileSync(`${homedir()}/.config/veritmo/token`, "utf8").trim(); } catch { /* no file: no key */ }
const auth = key ? { Authorization: `Bearer ${key}` } : {};

// api("/api/...") reads; api("/api/...", {…}) sends JSON. A refusal is an error with the code and the message of the server.
export async function api(path, body) {
  const res = await fetch(base + path, {
    method: body ? "POST" : "GET",
    headers: { ...auth, "Content-Type": "application/json" },
    body: body && JSON.stringify(body),
  });
  if (!res.ok) {
    const { error } = await res.json();
    throw new Error(`${res.status} ${error.code}: ${error.message}`);
  }
  return res.json();
}

// until(path, done) asks every 2 seconds until done(answer) is true
export async function until(path, done) {
  for (;;) {
    const answer = await api(path);
    if (done(answer)) return answer;
    await new Promise((resolve) => setTimeout(resolve, 2000));
  }
}

// save(address, file) downloads a result
export async function save(address, file) {
  const res = await fetch(base + address, { headers: auth });
  writeFileSync(file, Buffer.from(await res.arrayBuffer()));
}
```

y esto como `image.mjs`, y luego `node image.mjs`:

```js
import { api, until, save } from "./veritmo.mjs";

// 1. ask for it
const job = await api("/api/pictures", {
  model: "sd-1-5", width: 768, height: 512, seed: 3,
  prompt: "a cozy wooden cabin in a snowy pine forest at dusk, dark blue twilight sky, warm yellow light glowing in the windows",
});

// 2. follow it
const end = await until(`/api/image-edits/${job.id}`, (e) => e.state === "done" || e.state === "failed");
if (end.state === "failed") throw new Error(end.error);

// 3. take the picture
await save(end.results[0].image, "cabin.png");
```

Apúntalo a otro servidor con `VERITMO_URL` y `VERITMO_TOKEN` (sin ellas es `http://127.0.0.1:4666` y la clave de `~/.config/veritmo/token`, si ese fichero existe: un servidor sin clave no necesita ni una ni otro).

## Un vídeo

`POST /api/generations` hace un vídeo en una sola llamada. Le das un prompt (y, si quieres, una imagen de partida); el servidor planifica lo demás, lo pone en la cola y contesta `202` con el trabajo.

![Un barco de papel rojo en un estanque al amanecer, un vídeo de 4 segundos hecho por Veritmo con la petición de abajo](media/quickstart-video.gif)

*El vídeo de la petición de abajo, en GIF (el MP4 es de 1024×576 y dura 4 s). Tardó cerca de un minuto.*

**En la terminal:**

```bash
# 1. ask for it: the answer comes at once (202), the video is made in the background
ID=$(curl -s $VERITMO/api/generations -H "$AUTH" -H 'Content-Type: application/json' -d '{
  "prompt": "a small red paper boat floating on a calm pond at sunrise, golden light, ripples",
  "option": "ad-medium", "duration": 4, "aspect_ratio": "16:9", "quality": "normal"
}' | jq -r .id)

# 2. follow it: queued, running, then done (or failed)
while STATE=$(curl -s $VERITMO/api/generations/$ID -H "$AUTH" | jq -r .state); [[ $STATE == queued || $STATE == running ]]; do sleep 3; done
echo $STATE

# 3. take the video
curl -s $VERITMO$(curl -s $VERITMO/api/generations/$ID -H "$AUTH" | jq -r .video) -H "$AUTH" -o boat.mp4
```

**Lo mismo en JavaScript** (con el `veritmo.mjs` de antes), como `video.mjs`:

```js
import { api, until, save } from "./veritmo.mjs";

// 1. ask for it: the answer comes at once, the video is made in the background
const job = await api("/api/generations", {
  prompt: "a small red paper boat floating on a calm pond at sunrise, golden light, ripples",
  option: "ad-medium", duration: 4, aspect_ratio: "16:9", quality: "normal",
});

// 2. follow it: queued, running, then done (or failed)
const end = await until(`/api/generations/${job.id}`, (g) => g.state === "done" || g.state === "failed");
if (end.state === "failed") throw new Error(end.error);

// 3. take the video
await save(end.video, "boat.mp4");
```

Lo que conviene saber:

- `option` elige cómo se hace. Sin ella el servidor toma la primera opción disponible en tu máquina, que en una máquina con muchos modelos puede ser una grande y lenta, con una licencia propia. Nómbrala, como aquí, cuando quieras saber qué te sale.
- `duration` va en segundos (el rango de cada opción está en `GET /api/generation/options`) y `quality` es `draft`, `normal` o `high`. Un modelo que hace un clip más corto de lo que pediste lo reproduce hacia delante y luego hacia atrás para llenar el tiempo, y lo dice en `warnings`.
- Una imagen de partida va en una petición `multipart/form-data` (el JSON en una parte `request` y la imagen en una parte `image`): el prompt describe entonces el movimiento.
- **Seguirlo en directo.** La respuesta trae `run_id`. `curl -N $VERITMO/api/runs/$RUN/events -H "$AUTH"` es un flujo de eventos (`phase_start`, `phase_end`, `pipeline_end`…) que dice qué está haciendo ahora, en vez de preguntar cada pocos segundos.

## Una canción

No hay una llamada única para una canción: una canción es un **proyecto de música**. Creas el proyecto, escribes en él una pista (el estilo y, si quieres, la letra) y lo ejecutas. Son tres llamadas, y la ejecución es el trabajo que sigues, como antes.

**En la terminal:**

```bash
# a song is a music project with one track: make the project, write the track, run it
curl -s $VERITMO/api/projects -H "$AUTH" -H 'Content-Type: application/json' -d '{"id": "quickstart-song"}'

cat > song.yaml <<'YAML'
project: quickstart-song
output:
  mode: music
tracks:
  - id: lamplighter
    prompt: warm indie folk ballad, acoustic guitar and soft male vocals, gentle and nostalgic
    lyrics: |
      [Verse]
      The lamps come on along the quiet shore
      I count the boats that do not come home anymore
      [Chorus]
      Keep the light, keep the light
      somebody is sailing through the night
    vocal_language: en
    duration_seconds: 40
    seed: 21
YAML
jq -n --rawfile yaml song.yaml '{yaml: $yaml}' | curl -s -X PUT $VERITMO/api/projects/quickstart-song/config -H "$AUTH" -H 'Content-Type: application/json' -d @-

RUN=$(curl -s -X POST $VERITMO/api/projects/quickstart-song/runs -H "$AUTH" -H 'Content-Type: application/json' -d '{}' | jq -r .run.id)
while STATE=$(curl -s $VERITMO/api/runs/$RUN -H "$AUTH" | jq -r .run.state); [[ $STATE == queued || $STATE == running ]]; do sleep 2; done
echo $STATE

curl -s $VERITMO/api/projects/quickstart-song/artifacts/out/quickstart-song/lamplighter.mp3 -H "$AUTH" -o song.mp3
```

El MP3 vive en el proyecto: `out/<proyecto>/<pista>.mp3`, en `/api/projects/{id}/artifacts/…`. `duration_seconds`, `bpm`, `vocal_language`, `instrumental: true` y el resto de campos de una pista están en [MUSIC_MODE.es.md](MUSIC_MODE.es.md). El proyecto se queda en tu historial; `DELETE /api/projects/quickstart-song` lo quita (y pedirlo otra vez con el mismo nombre es un `409 conflict`: elige otro nombre o bórralo).

*Tardó 6,6 s la primera vez con una semilla nueva, en la versión de terminal, y 6,5 s la de Go: 40 segundos de canción, con voz, en una tarjeta de 16 GB y con el modelo ya cargado. [Escucha la que salió](media/quickstart-song.mp3).*

**Lo mismo en Go** (sin librerías), como `song.go`, y luego `go run song.go`:

```go
// song.go: a song is a music project with one track (go run song.go)
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

var base, key = os.Getenv("VERITMO_URL"), os.Getenv("VERITMO_TOKEN")

func init() {
	if base == "" {
		base = "http://127.0.0.1:4666"
	}
	if key == "" { // the key of a server on this machine, if it has one (no file: no key)
		home, _ := os.UserHomeDir()
		b, _ := os.ReadFile(home + "/.config/veritmo/token")
		key = strings.TrimSpace(string(b))
	}
}

// setKey adds the key to a request, when there is one.
func setKey(req *http.Request) {
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
}

// call sends a request and reads the JSON answer; a refusal is a panic with the code and the message of the server.
func call(method, path string, body any) map[string]any {
	var in io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		in = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, base+path, in)
	setKey(req)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode >= 300 {
		e, _ := out["error"].(map[string]any)
		panic(fmt.Sprintf("%d %v: %v", res.StatusCode, e["code"], e["message"]))
	}
	return out
}

// save downloads a result to a file.
func save(address, file string) {
	req, _ := http.NewRequest("GET", base+address, nil)
	setKey(req)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer res.Body.Close()
	f, _ := os.Create(file)
	defer f.Close()
	_, _ = io.Copy(f, res.Body)
}

const track = `project: quickstart-song
output:
  mode: music
tracks:
  - id: lamplighter
    prompt: warm indie folk ballad, acoustic guitar and soft male vocals, gentle and nostalgic
    lyrics: |
      [Verse]
      The lamps come on along the quiet shore
      I count the boats that do not come home anymore
      [Chorus]
      Keep the light, keep the light
      somebody is sailing through the night
    vocal_language: en
    duration_seconds: 40
    seed: 21
`

func main() {
	call("POST", "/api/projects", map[string]any{"id": "quickstart-song"})
	call("PUT", "/api/projects/quickstart-song/config", map[string]any{"yaml": track})

	// the run is the job: queued, running, then succeeded (or failed)
	run := call("POST", "/api/projects/quickstart-song/runs", map[string]any{})["run"].(map[string]any)["id"].(string)
	for {
		state := call("GET", "/api/runs/"+run, nil)["run"].(map[string]any)["state"].(string)
		fmt.Println(state)
		if state == "succeeded" {
			break
		}
		if state == "failed" || state == "cancelled" {
			panic(state)
		}
		time.Sleep(2 * time.Second)
	}
	save("/api/projects/quickstart-song/artifacts/out/quickstart-song/lamplighter.mp3", "song.mp3")
}
```

## Un modelo 3D

`POST /api/models3d/generations` hace un modelo 3D a partir de una frase (primero dibuja una imagen y de ella hace el modelo) o de una imagen tuya (`multipart/form-data` con una parte `image`). Los motores son servicios aparte: cuando uno no está en marcha la llamada se rechaza con `503` y `reason: not_running`, así que el ejemplo lo arranca antes si no lo está.

![Un pequeño cofre de madera con refuerzos de hierro, el modelo 3D hecho con la petición de abajo](media/quickstart-3d.png)

*La miniatura del modelo de la petición de abajo (26 s; el fichero es un glTF binario de 2 MB que se abre en Blender y en cualquier visor de glTF).*

**En la terminal:**

```bash
# the engine of 3D models is a service: start it if it is not available (it says why in `reason`)
[[ $(curl -s $VERITMO/api/models3d/engines -H "$AUTH" | jq -r .engines.triposr.available) == true ]] ||
  curl -s -X POST $VERITMO/api/models3d/engines/triposr/start -H "$AUTH"

# 1. ask for it
ID=$(curl -s $VERITMO/api/models3d/generations -H "$AUTH" -H 'Content-Type: application/json' -d '{
  "prompt": "a small wooden treasure chest with iron bands, game asset", "engine": "triposr"
}' | jq -r .id)

# 2. follow it
while STATE=$(curl -s $VERITMO/api/models3d/generations/$ID -H "$AUTH" | jq -r .state); [[ $STATE == queued || $STATE == running ]]; do sleep 3; done
echo $STATE

# 3. take the model: a binary glTF (.glb)
MODEL=$(curl -s $VERITMO/api/models3d/generations/$ID -H "$AUTH" | jq -r .model)
curl -s $VERITMO/api/models3d/models/$MODEL/file -H "$AUTH" -o chest.glb
```

**Lo mismo en Go**, como `model3d.go`:

```go
// model3d.go: a 3D model from a sentence (go run model3d.go)
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

var base, key = os.Getenv("VERITMO_URL"), os.Getenv("VERITMO_TOKEN")

func init() {
	if base == "" {
		base = "http://127.0.0.1:4666"
	}
	if key == "" { // the key of a server on this machine, if it has one (no file: no key)
		home, _ := os.UserHomeDir()
		b, _ := os.ReadFile(home + "/.config/veritmo/token")
		key = strings.TrimSpace(string(b))
	}
}

// setKey adds the key to a request, when there is one.
func setKey(req *http.Request) {
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
}

// call sends a request and reads the JSON answer; a refusal is a panic with the code and the message of the server.
func call(method, path string, body any) map[string]any {
	var in io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		in = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, base+path, in)
	setKey(req)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode >= 300 {
		e, _ := out["error"].(map[string]any)
		panic(fmt.Sprintf("%d %v: %v", res.StatusCode, e["code"], e["message"]))
	}
	return out
}

// save downloads a result to a file.
func save(address, file string) {
	req, _ := http.NewRequest("GET", base+address, nil)
	setKey(req)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer res.Body.Close()
	f, _ := os.Create(file)
	defer f.Close()
	_, _ = io.Copy(f, res.Body)
}

func main() {
	// the engine is a service: start it if it is not available (it says why in "reason")
	if engine := call("GET", "/api/models3d/engines", nil)["engines"].(map[string]any)["triposr"].(map[string]any); engine["available"] != true {
		call("POST", "/api/models3d/engines/triposr/start", nil)
	}

	job := call("POST", "/api/models3d/generations", map[string]any{
		"prompt": "a small wooden treasure chest with iron bands, game asset", "engine": "triposr",
	})
	id := job["id"].(string)
	for {
		g := call("GET", "/api/models3d/generations/"+id, nil)
		fmt.Println(g["state"])
		if g["state"] == "done" {
			save("/api/models3d/models/"+g["model"].(string)+"/file", "chest.glb")
			return
		}
		if g["state"] == "failed" || g["state"] == "cancelled" {
			panic(g["error"])
		}
		time.Sleep(3 * time.Second)
	}
}
```

El modelo queda además en la biblioteca de modelos 3D (`GET /api/models3d/models`), en el paquete `generated`.

## Cuando algo sale mal

El cuerpo de un error es siempre el mismo: `{"error": {"code": "…", "message": "…", "reason": "…"}}`; el `reason` solo está cuando hay una causa que nombrar. Estos son los que te vas a encontrar, tal como los contestó el servidor (los mensajes salen en inglés):

| Hiciste | Respuesta |
|---|---|
| una llamada sin la clave (o con una equivocada) | `401` `unauthorized`: `missing or invalid access token`. Diez claves malas en un minuto desde una dirección: `429` `too_many_attempts`, con `Retry-After` |
| un prompt en blanco | `422` `validation_failed`: `a prompt or a start picture is needed` |
| una opción que no existe | `422` `validation_failed`: `option "nope" is unknown: use one of the identifiers of GET /api/generation/options` |
| un tamaño con un solo lado | `422` `validation_failed`: `width and height go together: send both or neither` |
| pedir algo que ahora no puede ejecutarse | `503` `unavailable`, con el `reason`: `not_running` (`the TripoSR service is not running: start it from the Environment screen`), o que el modelo no está instalado, que no se aceptó su licencia, que no cabe. No se crea nada |
| buscar lo que no existe | `404` `not_found`: `generation "api-gen-nope" not found` |
| crear un proyecto que ya existe | `409` `conflict`: `project "quickstart-song" already exists` |
| llegar a un servidor que escucha solo en esta máquina por un nombre que no es `localhost`, `127.0.0.1` ni `[::1]` | `421` `host_not_allowed` (es lo que impide que una página web maneje tu servidor; [cómo permitir un nombre](SERVER.md)) |

Un trabajo que se aceptó y luego falló no es un error HTTP: su `state` es `failed` y `error` dice por qué. Los ejemplos de arriba se paran ahí.

## Para seguir

- El contrato es `GET /api/openapi.json` (OpenAPI 3.0.3, con la misma clave): genera con él un cliente en el lenguaje que uses, en vez de escribir las llamadas a mano.
- Cada endpoint, con sus campos y sus errores: [http-api.md](http-api.md). El servidor, su clave y cómo llegar a él desde otra máquina: [SERVER.md](SERVER.md).
- Lo que la API no hace en una sola llamada (una canción con videoclip, un guion entero de escenas, editar un vídeo que ya tienes) es el mismo servidor con más llamadas: [OVERVIEW.md](OVERVIEW.md) y [VIDEO_EDIT.md](VIDEO_EDIT.md).
- El panel es un cliente más de esta API. [La web de ejemplos](https://veritmo.xuxo.net/) enseña lo que se ha construido encima.
