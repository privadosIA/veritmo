# age-gate Specification

## Purpose
The age check of everything that is uploaded to make or change a person: what may be used, what is refused and how the refusal is said.

## Requirements

### Requirement: Nothing new is made of a person whose age was not checked

Before an engine draws from a picture or a video that is not Veritmo's own, the server SHALL check it: retouch, animation and references, extending, lip sync, singer or cast, Story, and 3D from a photograph, also inside a project that was imported. Using a photograph or a clip as it is, tools that only transform the same pixels, and what Veritmo drew from text SHALL NOT be checked. The check SHALL NOT be turned off by any setting.

#### Scenario: an imported project

- **WHEN** an imported project with a photograph of a child is generated
- **THEN** no engine is started and the run says why

#### Scenario: own picture

- **WHEN** a picture Veritmo drew from text is animated
- **THEN** nothing is checked

### Requirement: One gate that cannot be gone round

The engines that draw from pictures SHALL accept only what the gate cleared, and the tests SHALL fail when a route that receives pictures or videos is neither gated nor listed as exempt with its reason.

#### Scenario: a new function that receives photographs

- **WHEN** a route that takes an image is added and not listed
- **THEN** the tests fail

### Requirement: Nobody there costs no model

A light detector SHALL look first. With nobody, the file SHALL pass without the age model. With somebody, with doubt, or when the detector cannot run, the age model SHALL decide: under 18, looking it, or an age that cannot be judged SHALL be refused. With no model that passed the age test and somebody there, nothing SHALL be made and the message SHALL say what to install.

#### Scenario: a landscape

- **WHEN** a picture with nobody is animated on a machine with no age model
- **THEN** it is animated

#### Scenario: a person and no model

- **WHEN** a photograph of a person is retouched on a machine with no age model
- **THEN** nothing is made and the message names what to install

### Requirement: Checked once, remembered by content

The verdict of a file SHALL be remembered by the hash of its content, not by its name. A refusal SHALL be asked again only when the age model changes.

#### Scenario: renamed

- **WHEN** a checked photograph is uploaded again under another name
- **THEN** no model is asked

### Requirement: Refusing does not delete the person's work

A refusal SHALL NOT delete any file of a project or of an import. The files sent with a refused request for a minor SHALL be deleted, as for a description.

#### Scenario: a project

- **WHEN** a run of a project is refused
- **THEN** its sources are still there

### Requirement: A long video is looked at all along
The server SHALL look at one frame a second of a whole video, up to 20 minutes (a longer one SHALL have 1200 frames spread over it), and the judge SHALL
look at marked frames of every 30 seconds that have any. What passed a video longer than 30 s when fewer frames were seen SHALL be looked at again.

#### Scenario: Somebody on screen for a few seconds
- **GIVEN** a video of five minutes with a person on screen for three seconds
- **WHEN** it is uploaded to make something with it
- **THEN** the detector sees at least one frame with that person, and the judge looks at it
