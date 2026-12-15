# usage-costs

## ADDED Requirements

### Requirement: Every language-model call is metered without its text

Every call Veritmo makes to a language model, local or remote, SHALL be recorded with its task, provider, model, tokens in, cached and out (or
characters, marked as an estimate, when the provider reports none), duration, result, project and job, and SHALL NOT store the prompt or the answer.

#### Scenario: The director on a remote provider
- **WHEN** the videoclip's director writes the prompts of a song with `storyboard` routed to Anthropic
- **THEN** each of its calls is recorded with the provider's token counts, the task `storyboard` and the project, and the cost from the price table

#### Scenario: A provider that reports no usage
- **WHEN** a provider answers without token counts
- **THEN** the call is recorded with characters in and out and marked as estimated

### Requirement: Remote calls have a cost from a dated price table

The cost of a remote call SHALL come from the provider's own reported cost when it gives one, otherwise from a price table per model with its date
and source, editable in Settings; a remote model without a price SHALL be recorded without cost and listed as such.

#### Scenario: A model without price
- **WHEN** a call goes to a remote model the price table does not have
- **THEN** it is recorded with no cost and the usage page lists the model under "sin precio"


### Requirement: Usage can be queried and exported

`GET /api/usage` SHALL return totals and groups by day, provider, model, task or project for a date range and filters, and an export SHALL give
one CSV row per call without any text.

#### Scenario: What a videoclip cost
- **WHEN** the usage is asked for the project of a videoclip grouped by task
- **THEN** the answer gives the calls, tokens, time and cost of its director, writers and reviewer
