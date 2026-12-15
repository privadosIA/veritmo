# Proposal: add-usage-costs

## Why

Veritmo can route its language-model tasks (the videoclip's director, the assistant, describe, the quality check, the writers of parts and
scenes, the reviewer) to remote providers with an API key (Anthropic, Gemini, OpenAI, OpenRouter) as well as to local Ollama.
Nothing records what those calls cost. The owner's orchestrator
(`orquestator`, `features/stats/stats-workspace`) has a stats page he likes: totals as tiles (cost, tokens, time, compression saving), time and
tokens per agent and model, activity over time, a table per agent and model, the detail of each plan, filters by date and project. The owner
(2026-12-11): a similar page in Veritmo for the external providers with an API key.

## What changes

- **Every language-model call is metered**: task, provider (local or remote), model, tokens in and out (and cached input tokens when the provider
  says), duration, result (ok, refused, error), the project and the job it belongs to, and for local Ollama where it ran (GPU, split, CPU).
  No prompt or answer text is stored: only counts.
- **Cost of remote calls** from a price table per model (USD per million input, cached input and output tokens), shipped with presets for the
  provider presets Veritmo already has, dated ("prices as of"), editable in Settings; OpenRouter's own reported cost is used when it gives one.
  Local calls cost 0 and show their time and tokens.
- **An API** (`GET /api/usage` with dates, project, provider, model and task filters and groupings; CSV export) and a **"Costes" page** in the
  dashboard (request to `dashboards-lab`), modelled on the orchestrator's stats page.

## Out of scope

- Spending limits and alerts (a later change if wanted).
- Costs of GPU time or electricity.
- Fetching prices from the providers automatically.

## Parity criterion

Not applicable (new feature). The numbers are checked against the providers' own usage figures in a test call per provider.
