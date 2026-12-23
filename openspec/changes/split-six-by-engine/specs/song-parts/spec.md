## ADDED Requirements

### Requirement: The engine of a song decides which parts its split can give

The server SHALL say for each song which parts its split can give. Every song SHALL be able to give vocals, drums, bass and the rest; a song of an engine whose separation was listened to and accepted SHALL also be able to give guitar and keyboard, only when they are asked for. The parts SHALL still add up to the song, and asking for the two more SHALL NOT change the vocals, drums and bass there are.

#### Scenario: An ACE-Step song
- **WHEN** guitar and keyboard are asked for in the split of a song made with ACE-Step
- **THEN** the song gets its four parts and those two, with the rest holding what is left

#### Scenario: Another engine
- **WHEN** they are asked for in a song of an engine without them, or in an uploaded one
- **THEN** the answer is `422` and says that guitar and keyboard stay in the rest

#### Scenario: The instrument is not in the song
- **WHEN** the song has no piano
- **THEN** no keyboard part is made and the answer says so

#### Scenario: One of the four is practically empty
- **WHEN** the voice, the drums, the bass or the rest of a split is under -28 dB of the song
- **THEN** the answer lists it in `absent` and also keeps it as a part with its audio, so the parts add up to the song
