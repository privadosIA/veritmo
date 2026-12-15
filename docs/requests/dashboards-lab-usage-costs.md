# Request for dashboards-lab: a "Costes" section in Settings for the language models

From veritmo, 2026-12-12 (change `add-usage-costs`). Veritmo now counts every call it makes to a language model (local Ollama or a provider with an API key: Anthropic,
Gemini, OpenAI, OpenRouter), **without storing any text**, and prices the remote ones from a dated table the person can edit. **Where (owner, 2026-12-12): inside the Settings page, as its own section next to the providers, not a page of its own.** The section is
modelled on the orchestrator's `stats-workspace` (tiles, charts, tables, filters), adapted to Veritmo: projects and jobs instead of plans and tasks. The layout is
copied, not imported; use the dashboard's own design tokens. Details in `docs/ASSISTANT.md` ("What the models cost: usage and prices"); the contract is in `openapi.yaml`.

## The API

- `GET /api/usage?from&to&project&provider&remote&model&task&group` (`from`/`to` are days, `YYYY-MM-DD`, both included; `provider` is a provider id, `remote=true|false`;
  `group` is `day`, `provider`, `model`, `task` or `project`). One call gives everything the page shows. A real answer (three calls: one paid, one local, one
  to a remote model with no price) of `GET /api/usage?group=model`:

  ```json
  {"group":"model",
   "totals":{"calls":3,"tokens_in":13200,"tokens_cached":2000,"tokens_out":1500,"duration_ms":12600,"errors":0,"cost_usd":0.0206,"estimated_calls":0,"remote_calls":2,"local_calls":1},
   "groups":[
     {"key":"gemma4:26b","calls":1,"tokens_in":3000,"tokens_cached":0,"tokens_out":500,"duration_ms":4200,"errors":0,"cost_usd":0,"estimated_calls":0,"remote_calls":0,"local_calls":1},
     {"key":"gpt-4.1","calls":1,"tokens_in":9000,"tokens_cached":2000,"tokens_out":700,"duration_ms":4200,"errors":0,"cost_usd":0.0206,"estimated_calls":0,"remote_calls":1,"local_calls":0},
     {"key":"some-new-model","calls":1,"tokens_in":1200,"tokens_cached":0,"tokens_out":300,"duration_ms":4200,"errors":0,"cost_usd":null,"estimated_calls":0,"remote_calls":1,"local_calls":0}],
   "without_price":[{"model":"some-new-model","provider_id":"openai","calls":1}],
   "all_local":false,"prices_as_of":"2026-12-12"}
  ```

  - `cost_usd` is `null` when nothing in the group has a cost (a remote model without a price): show "sin precio", never 0. A local model costs `0`.
  - `estimated_calls` counts calls whose tokens are characters / 4 because the provider reported none: say "estimado" next to those numbers.
  - `group=day` comes in order; the others by number of calls. `group=provider` has `label` (the provider's name). A server that hides adult content leaves
    out the calls of the projects it hides, so the page needs no rule of its own.
- `GET /api/usage/export.csv` with the same filters: one row per call (`time, task, provider, provider_name, remote, model, tokens_in, tokens_cached, tokens_out, estimated, duration_ms, result, cost_usd, cost_source, project, job, device, calls`). A real one:

  ```
  2026-12-12T06:56:48Z,assistant,openai,OpenAI,true,gpt-4.1,9000,2000,700,false,4200,ok,0.0206,price_table,videoclip-1,,,1
  2026-12-12T06:56:48Z,assistant,ollama,Ollama,false,gemma4:26b,3000,0,500,false,4200,ok,0,none,videoclip-1,,gpu,1
  ```
- `GET /api/usage/prices` → `{as_of, note, defaults, overrides, effective}` (USD per million tokens: `input`, `cached_input`, `output`); `PUT /api/usage/prices
  {"prices": [{"model", "input", "cached_input"?, "output"}]}` replaces the ones the person set (400 for a negative or absurd price). The table that ships only has the models whose price
  is known and says its date: **show `as_of` and `note`** next to it ("compruébalo en la página del proveedor"). A price change does not rewrite old costs;
  `POST /api/usage/recalculate` → `{recalculated}` does it, on purpose: offer it as a separate button with a warning.
- `DELETE /api/usage?before=YYYY-MM-DD` → `{deleted}` forgets older calls (ask for confirmation).
- Calls are tagged with a task: `assistant`, `describe_image`, `describe_video`, `quality`, `motion_graphics`, `provider_test` or `other`, and with the project (and, in a run, the run id).

## What the section should do

It lives in Settings, near the providers: the filters and tiles on top, the charts and tables below, and the prices form as a
sub-block of the same section (no separate "prices screen"). Collapsed by default, it loads `GET /api/usage` only when opened.

- Filters: dates (today, 7 days, 30 days, custom), project, provider (local / remote and each provider), model, task.
- Tiles: total cost (remote, USD), tokens in and out, calls, time, errors. A tile "sin precio" when `without_price`
  is not empty, linking to the prices form with the model filled in.
- Charts: cost and tokens per provider and model; activity per day (`group=day`); time per task (`group=task`).
- Tables: per provider / model / task (calls, tokens, cost, time, errors); per project (what a videoclip's director cost, for example).
- With `all_local: true` say that every call was local and free, and show tokens and time only. 
- The prices form, in the same section (edit the table, "Recalcular el histórico").
- Both languages.
