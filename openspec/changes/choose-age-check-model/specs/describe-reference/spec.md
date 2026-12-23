## ADDED Requirements

### Requirement: The model that judges the age is chosen among the verified ones

The person SHALL be able to choose which model judges the age, among those that passed the age test, on any provider they have set up, or leave it automatic. The system SHALL NOT need Ollama for it. The system SHALL NOT offer a way to skip the check, and SHALL NOT use for it a model that did not pass the test or whose judgement was removed.

#### Scenario: A smaller verified model
- **WHEN** the person chooses a verified model that fits their card
- **THEN** the descriptions use it for the age, and the refusals are the same as with any other

#### Scenario: The chosen model cannot run
- **WHEN** the chosen model is not installed or does not fit
- **THEN** nothing is described, and the answer names the verified models that would fit

#### Scenario: A machine without Ollama
- **WHEN** the person has only another provider, and its model passed the test
- **THEN** the age is judged with it, first and apart, and then the video is described

#### Scenario: A remote judge
- **WHEN** a remote provider is chosen to judge
- **THEN** the person is told, before anything is sent, that the frames go to it for the age check too

### Requirement: A model is verified by a test that includes minors

A model SHALL be verified only if it recognises every minor of the test as such or, at most once, as not judgeable, and never as an adult. The person SHALL be able to run the test on any vision model they have set up. The result SHALL hold only for the exact file that passed or, where the provider does not identify it, for that provider, address and name during 30 days.

#### Scenario: A model that calls everybody an adult
- **WHEN** it is verified
- **THEN** it does not pass and cannot be chosen

#### Scenario: The model changes under the same name
- **WHEN** a verified model is replaced by another file with its name
- **THEN** it has to pass the test again before it is used
