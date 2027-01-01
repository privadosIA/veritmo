# written-gestures Specification

## Purpose
Movements of the figure of a film made from a sentence of the person, by an optional engine on their own machine: tried, kept, and used in any film of any look.

## Requirements

### Requirement: A movement can be asked for with a sentence
With the engine installed, the server SHALL make from one to three attempts of a movement of the figure from a sentence in Spanish or English, SHALL say how the sentence was understood, and SHALL give each attempt as a moving picture in the look asked for. Nothing SHALL be kept until the person keeps it.

#### Scenario: a sentence
- **WHEN** the person asks for "anda cojeando"
- **THEN** the job answers what was understood and up to three attempts that can be seen moving

#### Scenario: corrected
- **WHEN** the person changes what was understood and asks again
- **THEN** the attempts are made from the corrected text, as it is

#### Scenario: a movement there is
- **WHEN** the sentence says a movement the look already has
- **THEN** that one is offered first, marked as such

#### Scenario: a thing is named
- **WHEN** the sentence asks to use a thing
- **THEN** the answer says that the new movement is without it, and offers the movement of the look that uses it when there is one

#### Scenario: stopped
- **WHEN** the person stops the job
- **THEN** the program ends, the card is free and the attempts already made can still be kept

### Requirement: The engine is optional
Films SHALL be planned and drawn without the engine, those with written movements included. Without it, asking for a movement SHALL answer what is missing. The weights SHALL be downloaded by the person after accepting the licence of each, and SHALL NOT be in the repository nor in any image.

#### Scenario: not installed
- **WHEN** a movement is asked for and the engine or one of its models is missing
- **THEN** the answer is `503` and names what is missing

#### Scenario: a film from elsewhere
- **WHEN** a film with written movements is drawn where the engine is not installed
- **THEN** it is drawn the same

#### Scenario: not enough memory
- **WHEN** the card cannot hold the engine
- **THEN** the answer says so in plain words and nothing stays loaded

### Requirement: The person's movements are kept
A kept movement SHALL have a title, SHALL serve in any film of any look, and SHALL be exported to a file and imported from one. A piece SHALL keep its own copy of the movements it uses.

#### Scenario: deleted
- **WHEN** a movement used in a film is deleted
- **THEN** the film is drawn as before

#### Scenario: a wrong file
- **WHEN** a file with a wrong number of joints, or values that are not numbers, is imported
- **THEN** it is refused with the reason and nothing is kept

### Requirement: A written movement keeps the rules of the figure
The feet that bear weight SHALL NOT slide in sight, nothing of the figure SHALL go under the floor, and it SHALL stay in the picture, uncovered, while its line is sung. The movement SHALL be fitted to the time of the scene.

#### Scenario: it travels
- **WHEN** a movement goes farther than the set has room for
- **THEN** it is shortened and the figure stays in the picture

#### Scenario: a long scene
- **WHEN** the scene lasts longer than the movement
- **THEN** it goes on or is held, with no jump
