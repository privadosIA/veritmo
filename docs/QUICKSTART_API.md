# The Veritmo API in ten minutes

[← Back to the README](../README.md) · [Versión en español](QUICKSTART_API.es.md)

Veritmo is an engine with an HTTP API. You ask it for a picture, a video, a song or a 3D model; it picks the model that fits your card, queues the job, runs it, and keeps the result. This page makes one of each, from the terminal, and then again from JavaScript or Go.

**Every example below was run exactly as written**, against a Veritmo server on a machine with two cards (an RTX 4070 with 12 GB and an RTX 5060 Ti with 16 GB). The time of each one is given with it: a smaller card takes longer, and the video options that need more memory than yours has are simply not offered (see [what your machine offers](#what-your-machine-offers)).

| I want | Call | Takes (measured) | It gives |
|---|---|---|---|
| [A picture](#a-picture) | `POST /api/pictures` | 11 s | a PNG |
| [A video](#a-video) | `POST /api/generations` | 1 min | an MP4 |
| [A song](#a-song) | a music project and its run | 6 to 7 s for 40 s of song | an MP3 |
| [A 3D model](#a-3d-model) | `POST /api/models3d/generations` | 26 to 28 s | a `.glb` |

## Before you start

You need three things.

**1. A server.** Install Veritmo ([the guide](INSTALL.md)) and start it. It listens on `http://127.0.0.1:4666` unless you say otherwise. `GET /api/health` answers without a key, so it is the quickest way to know it is there:

```bash
curl -s http://127.0.0.1:4666/api/health      # {"status":"ok"}
```

**2. Its key, if it has one.** A server has a key when it was started with one (`--token` or `VERITMO_TOKEN`) or runs as a service; the one `veritmo setup` installs to listen on this machine only has none, and neither does its `~/.config/veritmo/token`. With a key, every call of `/api/` must carry it in a header, `Authorization: Bearer <key>`, and a call without it gets `401 unauthorized`; the key is in `~/.config/veritmo/token` on the machine where the server runs (`veritmo service token` shows it when the server is a service). **The examples work both ways**: they read the key from `VERITMO_TOKEN` or from that file, and when there is none they send no header.

**3. `curl` and `jq`** for the terminal examples (`jq` only reads the JSON; any tool that does will do), and [Node 18 or later](https://nodejs.org) or [Go](https://go.dev) for the others, with nothing else to install.

All the terminal examples start from these three lines (`bash` or `zsh`: the waits below use `[[ ]]`, which `sh` does not have). `VERITMO_URL` and `VERITMO_TOKEN` override the address and the key when the server is on another machine; keep the key out of what you paste in a chat:

```bash
VERITMO=${VERITMO_URL:-http://127.0.0.1:4666}      # where the server listens
KEY=${VERITMO_TOKEN:-$(cat ~/.config/veritmo/token 2>/dev/null)}   # its key, if it has one
AUTH=${KEY:+"Authorization: Bearer $KEY"}         # no key, no header
```

### What your machine offers

`GET /api/generation/options` lists the ways of making a video and the models that draw pictures, each with `available` and, when it is `false`, a `reason` in plain words (`not installed`, `does not fit this machine: it needs 16 GB of VRAM…`). The first one that is available is the default when a request does not say `option`. The examples name the option they use, so that they run the same on any machine that has it:

```bash
curl -s $VERITMO/api/generation/options -H "$AUTH" | jq -r '.video[] | select(.available) | .id'
```

The ones made with the models of the essential package (the first install) are `ad-low`, `ad-medium` and `ad-high` (AnimateDiff), for the video, and `sd-1-5` for the pictures.

## A picture

`POST /api/pictures` draws from a text: no project, no starting picture. It answers at once (`202`) with a job; you follow the job and then take the picture. A picture job is the same object the retouching calls use, so it is followed at `/api/image-edits/{id}`.

![A cabin in a snowy pine forest at dusk, drawn by Stable Diffusion 1.5 from the request below](media/quickstart-image.jpg)

*What came out of the request below (11 s). The `seed` fixes the draw, but another card can draw the same seed a little differently.*

**In the terminal:**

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

**The same in JavaScript.** Save this as `veritmo.mjs`; the next examples use it too:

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

and this as `image.mjs`, then `node image.mjs`:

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

Point it at another server with `VERITMO_URL` and `VERITMO_TOKEN` (without them it is `http://127.0.0.1:4666` and the key in `~/.config/veritmo/token`, if that file exists: a server with no key needs neither).

## A video

`POST /api/generations` makes a video in one call. You give it a prompt (and, if you want, a picture to start from); the server plans the rest, puts it in the queue and answers `202` with the job.

![A red paper boat on a pond at sunrise, a 4 second video made by Veritmo from the request below](media/quickstart-video.gif)

*The video of the request below, as a GIF (the MP4 is 1024×576 and lasts 4 s). It took about a minute.*

**In the terminal:**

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

**The same in JavaScript** (with the `veritmo.mjs` above), as `video.mjs`:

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

Things worth knowing:

- `option` chooses how it is made. Without it the server takes the first option that is available on your machine, which on a machine with many models can be a large, slow one with a licence of its own. Name it, as here, when you want to know what you get.
- `duration` is in seconds (the range of each option is in `GET /api/generation/options`) and `quality` is `draft`, `normal` or `high`. A model that makes a clip shorter than you asked plays it forward and then backwards to fill the time, and says so in `warnings`.
- A picture to start from goes in a `multipart/form-data` request (the JSON in a `request` part, the picture in an `image` part): the prompt then describes the movement.
- **Following it live.** The answer carries `run_id`. `curl -N $VERITMO/api/runs/$RUN/events -H "$AUTH"` is a stream of events (`phase_start`, `phase_end`, `pipeline_end`…) that says what it is doing now, instead of asking every few seconds.

## A song

There is no single call for a song: a song is a **music project**. You create the project, write in it a track (the style and, if you want, the lyrics), and run it. It is three calls, and the run is the job you follow, as before.

**In the terminal:**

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

The MP3 lives in the project: `out/<project>/<track>.mp3`, at `/api/projects/{id}/artifacts/…`. `duration_seconds`, `bpm`, `vocal_language`, `instrumental: true` and the rest of the fields of a track are in [MUSIC_MODE.md](MUSIC_MODE.md#tracks-tracks). The project stays in your history; `DELETE /api/projects/quickstart-song` removes it (and asking for it again with the same name is a `409 conflict`, so pick another name or delete it).

*Ran in 6.6 s the first time with a new seed, in the terminal version, and 6.5 s the Go one: 40 seconds of song, with the voice, on a card with 16 GB, with the model already loaded. [Listen to the one that came out](media/quickstart-song.mp3).*

**The same in Go** (no libraries), as `song.go`, then `go run song.go`:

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

## A 3D model

`POST /api/models3d/generations` makes a 3D model from a sentence (it draws a picture first and makes the model from it) or from a picture of yours (`multipart/form-data` with an `image` part). The engines are services of their own: when one is not running the call is refused with `503` and `reason: not_running`, so the example starts it first if it is not.

![A small wooden treasure chest with iron bands, the 3D model made from the request below](media/quickstart-3d.png)

*The thumbnail of the model of the request below (26 s; the file is a binary glTF of 2 MB that opens in Blender and in any glTF viewer).*

**In the terminal:**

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

**The same in Go**, as `model3d.go`:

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

The model is also kept in the library of 3D models (`GET /api/models3d/models`), in the pack `generated`.

## When something goes wrong

The body of an error is always the same: `{"error": {"code": "…", "message": "…", "reason": "…"}}`; the `reason` is only there when there is a cause to name. These are the ones you will meet, as the server answered them:

| You did | Answer |
|---|---|
| a call without the key (or with a wrong one) | `401` `unauthorized`: `missing or invalid access token`. Ten wrong keys in a minute from one address: `429` `too_many_attempts`, with `Retry-After` |
| a blank prompt | `422` `validation_failed`: `a prompt or a start picture is needed` |
| an option that does not exist | `422` `validation_failed`: `option "nope" is unknown: use one of the identifiers of GET /api/generation/options` |
| a size with one side only | `422` `validation_failed`: `width and height go together: send both or neither` |
| ask for something that cannot run now | `503` `unavailable`, with the `reason`: `not_running` (`the TripoSR service is not running: start it from the Environment screen`), or that the model is not installed, that its licence is not accepted, that it does not fit. Nothing is created |
| look up what does not exist | `404` `not_found`: `generation "api-gen-nope" not found` |
| create a project that exists | `409` `conflict`: `project "quickstart-song" already exists` |
| reach a server that listens on this machine only by a name that is not `localhost`, `127.0.0.1` or `[::1]` | `421` `host_not_allowed` (it is what stops a web page from driving your server; [how to allow a name](SERVER.md)) |

A job that was accepted and then failed is not an HTTP error: its `state` is `failed` and `error` says why. The examples above stop there.

## Going further

- The contract is `GET /api/openapi.json` (OpenAPI 3.0.3, with the same key): generate a client in the language you use from it, instead of writing the calls by hand.
- Every endpoint, with its fields and errors: [http-api.md](http-api.md). The server, its key and how to reach it from another machine: [SERVER.md](SERVER.md).
- What the API does not do in one call (a song with a music video, a whole script of scenes, editing a video you already have) is the same server with more calls: [OVERVIEW.md](OVERVIEW.md) and [VIDEO_EDIT.md](VIDEO_EDIT.md).
- The dashboard is one more client of this API. [The examples site](https://veritmo.xuxo.net/) shows what has been built on top of it.
