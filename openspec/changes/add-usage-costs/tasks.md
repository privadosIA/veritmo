# Tasks: add-usage-costs

**When**: after the publication (owner, 2026-12-11), with `embed-generation-recipe`. Commit messages in Spanish. **(owner)** marks the owner's tasks.

## 1. Meter and prices

- [x] 1.1 The meter in `llm` (D1): task, project and job from the context; tokens from each provider's answer (OpenAI-compatible `usage`, Ollama
  counts, OpenRouter cost); estimate when none; the `llm_usage` table with retention. Verify: tests with recorded answers of each provider; every
  routed task records (a test that walks the routing tasks); no text stored (a test greps the table).
- [x] 1.2 `prices.json` with the presets' models (Anthropic, Gemini, OpenAI, OpenRouter), dated with sources; Settings override; cost stored at call
  time. Verify: cost tests; a model without price; a price change does not rewrite old rows.

Commit: `Uso de los modelos de lenguaje: cada llamada medida (tokens, tiempo, coste) sin guardar su texto`


## 3. API and page

- [x] 3.1 `GET /api/usage`, the CSV export, prices endpoints, `DELETE` of old rows (D4); openapi. Verify: route tests per filter and grouping.
- [x] 3.2 Request to `dashboards-lab` (`docs/requests/dashboards-lab-usage-costs.md`) for the "Costes" page (D5), with real samples of the API.
- [ ] 3.3 **(owner)** One real call per provider you use (Anthropic, Gemini) and compare the page with each provider's console.


## 4. Close

- [x] 4.1 Docs (`docs/ASSISTANT.md`: usage and costs; `docs/http-api.md`), CHANGELOG; `go test ./...`; archive.
  2026-12-18: the docs and the CHANGELOG were already written (checked); build and vet in both editions; the full suite of the private edition (93 packages ok) and of the public one (91 ok, exit codes read from the file, not a pipe). The only failures are two that pass alone: `internal/setup` (a browser test, a different one each run, Chrome's temp dir not empty when it is removed) and `internal/platform/proc` (once, under the load of the whole suite; 3 of 3 alone). Neither package was touched. **Archive after 3.3 (owner).**
