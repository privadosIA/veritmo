# Proposal

## Why

The age check of the descriptions runs on one model, `gemma4:26b`, fixed in the code. It is large: on a modest machine it does not fit and then nothing can be described. The owner (2026-12-22): the choice has to be the person's, one model cannot be forced on everybody, **and neither can Ollama**: today whoever describes with LM Studio, llama.cpp or a paid provider still has to install Ollama only for this.

What cannot be chosen is **whether** the check is done or how strict it is. A model earned its place in the list by a test (`TestAgeModelGate`), and that test has a hole: it has a covered face, a person from behind, a dark
picture and an adult, and **no minor**. A model that calls everybody an adult passes it.

## What Changes

- **The test is completed first**: minors in photographs, drawings and framed pictures, and adults who look young. No model is added before.
- **Veritmo brings no model for this and looks for none** (the owner, 2026-12-22): each person uses the one they have or finds one, and the documentation says what it needs.
- **The person chooses the judge** in Settings among the verified ones; "Automatic" takes the best one that is installed and fits.
- **Any vision model of any provider the person has set up can be tried**: Ollama, another local server that speaks the OpenAI API, or a paid one. "Verify" runs the same test and, if it passes, it can be chosen. Ollama is not needed.
- No option skips the check, in either edition. Nothing changes in what is refused.

## Capabilities

### Modified Capabilities
- `describe-reference`: which model judges the age is chosen among the verified ones.

## Impact

`internal/assistant/describe`, `internal/platform/settings`, the settings API and its contract, `docs/ASSISTANT.md`. The dashboard has its own change afterwards.
