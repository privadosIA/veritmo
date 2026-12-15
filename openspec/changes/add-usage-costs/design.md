# Design: add-usage-costs

## D1. The meter

One place records every call: the `llm` package's provider layer (Ollama and OpenAI-compatible), so that no task can skip it. The caller passes
the task id (the routing task: `storyboard`, `assist`, `describe`, `check`, `writer`, `review`…), and the project and job when there are any, in the
request's context. Tokens come from the answer: OpenAI-compatible `usage.prompt_tokens`, `completion_tokens`, `prompt_tokens_details.cached_tokens`
(and Anthropic's `cache_read_input_tokens` through its compatible layer if present); Ollama `prompt_eval_count` and `eval_count`; OpenRouter's
`usage.cost` when asked for with `usage: {include: true}`. A provider that reports nothing is recorded with characters in and out and
`tokens_estimated: true` (characters / 4), and the page says so.

Event row (table `llm_usage`, in the server's database, through `settingsdb`'s store): `time, task, provider_id, provider_kind (local|remote),
model, tokens_in, tokens_cached, tokens_out, chars_in, chars_out, estimated, duration_ms, result, cost_usd, cost_source (price_table|provider|none),
project_id, job_id, device (gpu|split|cpu|null), compression_id`. Retention: 365 days by default (setting), older rows summed per day and model.

## D2. Prices

`internal/assistant/usage/prices.json`: per provider preset and model, USD per million tokens for input, cached input and output, with `as_of`
(date) and `source` (the provider's pricing page). Read at start, overridden by Settings (`PUT /api/usage/prices`). A remote model with no price is
recorded with `cost_usd: null` and the page lists it under "sin precio" with a link to set one. The cost is computed when the call is recorded
and stored, so a later price change does not rewrite history (a "recalculate" action can, on purpose).


## D4. API

- `GET /api/usage?from&to&project&provider&model&task&group=day|provider|model|task|project` → totals (calls, tokens, cost, time, errors), the
  groups, the remote models without price, and the compression totals (count, chars and tokens before and after, saving %, money saved, by engine
  and result).
- `GET /api/usage/export.csv` with the same filters (one row per call, no text).
- `GET /api/usage/prices`, `PUT /api/usage/prices`.
- `DELETE /api/usage?before=` to forget old rows on purpose.

## D5. The page (request to dashboards-lab)

Modelled on the orchestrator's `stats-workspace`, adapted to Veritmo (no plans or tasks; projects and jobs instead), in Veritmo's dashboard and
with its own design tokens (the dashboards are independent: the layout is copied, not imported):
- Filters: dates (today, 7 days, 30 days, custom), project, provider (local/remote), model, task.
- Tiles: total cost (remote), tokens in/out, calls, time, errors, compression saving (% less text, tokens saved, money saved), and "sin precio" when
  a remote model has none.
- Charts: cost and tokens per provider and model; activity per day; time per task.
- Tables: per provider/model/task (calls, tokens, cost, time, errors); per project (what a videoclip's director cost, for example).
- Shown only with data: with no remote provider, the page says that all calls were local and free and shows tokens and time.
