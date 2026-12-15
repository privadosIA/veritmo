## ADDED Requirements

### Requirement: The language is detected where the voice is

When a transcription or a word timing is asked without `language`, the server SHALL detect the language on up to three 30-second windows of the
audio that have sound (the loudest stretches, apart from one another, never silence), SHALL choose by the summed probability of the windows, and
SHALL then transcribe the whole file in that language. The answer SHALL add `language_confidence` (0 to 1) and, when the windows disagree,
`language_candidates` with each language and its share. With `language` given, no detection SHALL run.

#### Scenario: A song with a long intro
- **WHEN** a Spanish song whose first 40 seconds are instrumental is transcribed without `language`
- **THEN** the windows fall where the voice is, the answer has `language: "es"`, `language_detected: true` and a `language_confidence`

#### Scenario: The windows disagree
- **WHEN** two windows detect Spanish and one English
- **THEN** the answer has the language with the highest summed probability and `language_candidates` listing both

#### Scenario: A short song
- **WHEN** the song lasts less than 30 seconds
- **THEN** the detection runs once on the whole file

#### Scenario: The language is given
- **WHEN** the request has `language: "es"`
- **THEN** no detection runs and the answer has no `language_confidence`
