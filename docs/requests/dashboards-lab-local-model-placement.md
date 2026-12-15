# Request for the dashboards: where the local model runs, and how long the director has left

> **For the dashboard side.** Server side: OpenSpec change `share-gpu-with-local-llm` (tasks 2.1 and 2.2). The contract is in `internal/server/openapi.yaml` (`/api/assist/placement`, `/api/assist/placement/reload`, `AssistPlacement`, the `placement` and `working` of the direction answers, `slow_on_cpu` of the models list); the commit that carries it is named at the end of this file.

A local model that was meant for the GPUs can end on the CPU (about 20 times slower) or half and half, and another program's model that Ollama keeps loaded for ever can hold the video memory. The server now says so; this asks the dashboard to show it and to offer the one click that puts it right.

## What the server does now

| Need | Route |
|---|---|
| Where the model is | `GET /api/assist/placement` → `{model, device, chosen?, placed?, why?, notice?, reload?, tokens_per_second?, loaded: [...], pinned: [...]}`; `placed` is `GPU`, `GPU and CPU` or `CPU` |
| Put it right | `POST /api/assist/placement/reload` with `{free?: ["name:tag"]}` → the same body after the reload; `503` names who holds the GPUs; `400` for a name that is not loaded or is our own |
| In the director | the answers of `POST .../chop/treatment`, `.../chop/prompts` and `.../chop/prompts/{n}/rewrite` carry `placement`; `GET .../chop/direction` carries `working: {task, seconds, done, of, seconds_left?, where?, notice?, tokens_per_second?}` while it writes |
| The routing dialog | `GET /api/assist/models`: `slow_on_cpu: true` on a model of 10 GiB or more while the assistant device is `cpu` |

## How the dashboard would use it

1. **The notice.** When `placement.notice` (or `working.notice`) is set, show it next to the job (it names the model and the slowdown) with a **Reload on the GPUs** button that calls `POST .../reload`. While it waits for its turn the call stays open (up to ten minutes); show the answer's `placed` when it ends, or the `503` message (it says who holds the GPUs).
2. **The other program's model.** `pinned` lists models of other programs that hold video memory and are kept for ever. Show each by name and size with an explicit **Free it and reload** that sends its name in `free`. Veritmo never unloads one of them without that click; do not send names the person did not choose.
3. **The time left.** While the director writes, poll `GET .../chop/direction` and show `done` of `of` pieces, the seconds so far and `seconds_left` (absent until the first batch is done; show "estimating…" until then), with `tokens_per_second` when present.
4. **The routing dialog.** When the person routes a task to a model with `slow_on_cpu`, warn that it will write about 20 times slower than on the GPUs and link to the setting `assistant_device` (`gpu` or `auto`).

## What to know

- Nothing here needs a feature flag: `placement` and `working` are absent when there is nothing to say (a remote or generic provider has no placement).
- `placed` and `notice` are those of the assistant's **last call**; they are empty before the first call, and `loaded` is read from Ollama at the moment of the request.
- The estimate is the time per piece of the pieces done so far, times the pieces left: a rough figure, not a promise.
