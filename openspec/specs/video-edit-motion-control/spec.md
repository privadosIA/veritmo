# video-edit-motion-control Specification

## Purpose
Moving the movement of the people of a video (or of a motion of the library) onto the people of a reference picture.

## Requirements

### Requirement: The motion of the people of a video is moved onto another picture

The tool `motion-control` SHALL take a reference picture and one source of movement: a video of people, the identifier of a motion of the library (see `video-edit-motion-library`) or a kept written movement. It SHALL make a video at 16 frames per second, of 2 to 18 seconds as the card allows, in the shape of the picture (832x480 for a landscape one, 480x832 for a portrait one, 640x640 for one that is near square, and 832x480 when its shape is not known), in which what the picture shows moves that way, with the background of the picture and not the video's. It SHALL take a prompt, a length (`seconds`), a framing, a strength (0.2 to 1, the default 0.6) of how much the motion rules and, for the small model only, a guidance (1 to 10, the default 6) of how closely the prompt is followed. It is meant for subjects with a human outline: the options SHALL say so.

#### Scenario: two people to two other people

- **WHEN** a video of two people and a picture of two other people are given
- **THEN** the result shows the people of the picture doing the movements of the video, in the picture's place

#### Scenario: the background is not copied

- **WHEN** a video of people in a park is used with a picture set indoors
- **THEN** the result is indoors, not in the park

#### Scenario: the shape of the picture

- **WHEN** the reference picture is portrait
- **THEN** the result is 480x832

#### Scenario: a source longer than the clip

- **WHEN** the video lasts more than the clip
- **THEN** the control is taken from `start` for as long as the clip, and the result says which part was used

#### Scenario: a source with nobody

- **WHEN** no person is found in the frames used of the video
- **THEN** the request is refused with `422` saying so, and nothing is made

### Requirement: Motion control says what it needs

`motion-control` SHALL be listed unavailable, with the reason, when no graphics card has the memory it needs, when the program or a model file of the model of the biggest card is missing, or when no model that passed the age test can run; it SHALL say which of them. The vision service SHALL NOT make the tool unavailable: without it only a video as the source SHALL be refused, and the options SHALL say so.

#### Scenario: the video model is missing

- **WHEN** a file of the model that the card takes is not in the models folder
- **THEN** the tool is listed with `available: false` and says that file is missing

#### Scenario: a card with little memory

- **WHEN** no graphics card has the memory the tool needs
- **THEN** the tool is listed unavailable with the memory it needs and the one there is

#### Scenario: the vision service is stopped

- **WHEN** the vision service is not running
- **THEN** the tool is available, `sources.video` says why it cannot be used and a request with a video is answered `503`

### Requirement: A written movement can drive a picture

`motion-control` SHALL take a movement kept by the person (see `written-gestures`), named in `gesture`, instead of a video or of a motion of the library. The control SHALL be drawn from the movement, with no video of anybody and without the vision service, in the shape of the picture.

#### Scenario: a kept movement and a picture

- **WHEN** a kept movement and a picture of a person are sent to `motion-control`
- **THEN** the server answers `202` and the result is the person of the picture doing that movement

#### Scenario: without the vision service

- **WHEN** the vision service is stopped and a kept movement is used
- **THEN** the request is accepted

#### Scenario: a movement shorter than the length asked for

- **WHEN** the movement lasts less than `seconds`, counted from `start`, by more than a quarter of a second
- **THEN** the request is refused with `422` and the reason, and nothing is made

### Requirement: The model and the length follow the card

On a card with 12 GB or more `motion-control` SHALL use VACE 14B. One run of the model makes from 2 to 5 seconds when the card has 16 GB and 2 seconds when it has 12; a longer clip SHALL be made in pieces that share pictures, colour matched and cross-faded, only where the figure of a kept movement faces the camera, of at most 4 pieces and 18 seconds, and the result SHALL say so. On a smaller card with 6 GB or more it SHALL use VACE 1.3B for 2 seconds, and the result SHALL say that it comes out worse.

#### Scenario: a length the card does not make

- **WHEN** 10 seconds are asked for and no card has 16 GB
- **THEN** the request is refused with `422` saying how long the card makes

#### Scenario: a turn where two pieces would meet

- **WHEN** a longer clip is asked for and the figure shows its back where two pieces would be joined
- **THEN** the clip is made of one run, shorter, and the result says why

#### Scenario: the free memory is not enough

- **WHEN** no run holds the card and its free memory is below what the length needs
- **THEN** the request is refused with `422` saying what is free and what is needed, and nothing is made

### Requirement: The control is framed as the picture

The people of the control SHALL have the size and the cut of the person of the picture: full body, from the knees up or half body, said in `framing` or read from the picture. Without the vision service the cut said by hand SHALL be enough.

#### Scenario: a picture cut at the hips

- **WHEN** the picture shows a person from the hips up and a movement of the whole body is applied
- **THEN** the control shows the body from the hips up, the same size

### Requirement: A movement that travels does not leave a tiny figure

A movement that travels SHALL come towards the camera or be cut short, so that the person is never less than half the size of the picture's, and the result SHALL say what was done.

#### Scenario: a walk

- **WHEN** a kept movement walks two metres forwards
- **THEN** the figure comes towards the camera, ends at the size of the picture and the result says so

### Requirement: The figure of a written movement starts facing the camera

The first pose of a kept movement SHALL face the camera unless its sentence asks for the back or the side of the figure without asking it to turn round.

#### Scenario: a turn

- **WHEN** the sentence of the movement asks the figure to turn round and turn back
- **THEN** the clip starts with the figure facing the camera

#### Scenario: asked from behind

- **WHEN** the sentence asks for a person waving with their back to the camera
- **THEN** the figure starts with its back to the camera

### Requirement: The figure stays inside the picture

When the head, or the hands and feet that the picture shows, would leave the picture, the figure SHALL be moved or made smaller, down to 60 %, just as much as is needed. A warning SHALL be given only when even so something is left out.

#### Scenario: a movement a little too wide

- **WHEN** a movement would take a hand a little out of the picture
- **THEN** the figure is moved or made smaller, no warning is given and the result says what was done

### Requirement: The body of the control is as broad as the person

The figure of a kept movement SHALL be drawn slim, medium or broad, as `body` says; `auto` SHALL measure the person of the picture, and when it cannot it SHALL use the medium one and say so.

#### Scenario: a turn

- **WHEN** the movement turns its back to the camera
- **THEN** the body is chosen as always and the result warns that the turn may not be followed

#### Scenario: chosen by hand

- **WHEN** `body` is `broad`
- **THEN** the control is drawn broad whatever the picture shows

### Requirement: Fast movements are slowed

A kept movement SHALL be slowed where the head would cross the picture faster than 0.7 metres a second.

#### Scenario: a quick descent

- **WHEN** a movement goes down to the ground in half a second
- **THEN** the control takes longer to go down and the result says so

### Requirement: Memory and reason are said before starting

The options of `motion-control` SHALL give the free memory of each card and, for each length it makes, the memory that length needs, why it cannot be made now and, with more than one card, which one a run would take. The reason SHALL be the sentence the request would be refused with, from the same decision.

#### Scenario: the memory is taken

- **WHEN** something else holds the memory of the only card
- **THEN** the length carries the reason, and a request for it answers `422` with the same words

#### Scenario: a card held by a run

- **WHEN** one card is filled by something outside the server and another is held by a run
- **THEN** the request waits its turn on the held card instead of being refused

### Requirement: Nobody is animated whose age cannot be checked

Before anything is animated the age of the people of the picture, and of the video when the movement comes from one, SHALL be checked with the same questions as for a description. A person who is or looks under 18, an age that cannot be judged, a picture with nobody to judge or no model able to judge SHALL stop the run, and nothing SHALL be animated. With a minor the files sent SHALL be deleted.

#### Scenario: a minor

- **WHEN** the picture shows a person who looks under 18
- **THEN** the edit fails saying so, there is no result and the picture is deleted

#### Scenario: an age that cannot be judged

- **WHEN** the face of the person cannot be seen
- **THEN** the edit fails saying so and there is no result

#### Scenario: nobody to judge

- **WHEN** no model that passed the age test can run
- **THEN** the request is refused with `503` and nothing is made

### Requirement: The time is forecast and corrected

The options of `motion-control` SHALL give the seconds expected for each card and length, and SHALL correct them with what the runs of the tool took on that card.

#### Scenario: after a run

- **WHEN** a run of the tool has ended on a card
- **THEN** the forecast of that card uses what it took
