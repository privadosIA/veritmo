## ADDED Requirements

### Requirement: The voices step offers and accepts Chatbox voices

`GET .../story/voices` SHALL list the voices of the library whose language is the story's apart in `offered` (with their engine), `PUT .../story/voices` SHALL accept a `chatbox:` voice for any member, mixed with Piper voices, and the lines SHALL be measured with the voice chosen. `POST .../story/voices` (the automatic assignment) SHALL never choose a Chatbox voice. A Chatbox voice that is not in the library or whose engine is not available SHALL be refused with `422` naming it.

#### Scenario: One member with a cloned voice
- **WHEN** the person gives a member `chatbox:marta@qwen3` and the others keep Piper voices
- **THEN** the lines of that member are measured with it, the shots are cut by those durations and the prompts of the beats whose cut changed are dropped

#### Scenario: Automatic assignment
- **WHEN** the voices are assigned automatically and the library has voices of the language
- **THEN** every member gets a Piper voice
