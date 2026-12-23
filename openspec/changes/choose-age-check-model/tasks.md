# Tasks

## 1. The test

- [x] 1.1 The pictures of D1 with their licences, and the test as a function of the package. Verify: a pretend model that always says "adult" fails; one that always says "cannot be judged" fails.
- [x] 1.2 `gemma4:26b` against it, on the real Ollama. Write the result here. **If it fails, stop.** Run 2026-12-22: passes with the second question about teenagers and the margin of D1 (see the design).

## 2. The choice

- [x] 2.1 The setting, automatic and chosen, and the `503` that names what would fit. Verify: tests with a pretend Ollama.
- [x] 2.2 The judge through any provider (D3), with the wider consent for a remote one. Verify: with no Ollama on the machine and a pretend OpenAI server whose model passed, a video is described.
- [x] 2.3 List and verify, API and command, tied to the digest, or to provider, address and name for 30 days. Verify: a changed digest has to pass again; a `neverJudge` model is refused.
- [x] 2.4 Contract, the section of D2 in the docs, CHANGELOG.

## 3. Close

- [ ] 3.1 **(owner)** Choose another model that passes and describe a video.
- [ ] 3.2 `openspec validate`; request for the dashboard (the choice in Settings) in `docs/requests/`; archive in its own commit.
