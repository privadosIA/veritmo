## ADDED Requirements

### Requirement: The preview and the synthesis accept Chatbox voices

`POST /api/tts/preview` SHALL accept a voice named `chatbox:<id>[@engine]` with the same 600-character limit, and the pipeline SHALL speak such a voice through the Chatbox service instead of Piper, applying the scene's `speed` to the clip. A busy service (`429`) SHALL be retried a few times and then reported; an unavailable one SHALL be `503` with its reason.

#### Scenario: Listening before choosing
- **WHEN** a preview asks for a Chatbox voice with a line of the story
- **THEN** the answer is `audio/wav` of that voice saying the line

#### Scenario: Piper is untouched
- **WHEN** a voice is `voices/<name>.onnx`
- **THEN** it is spoken by Piper exactly as before
