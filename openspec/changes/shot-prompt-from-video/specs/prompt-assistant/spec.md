## ADDED Requirements

### Requirement: The assistant writes a timed shot prompt from a video

The assistant SHALL write a timed shot prompt from an uploaded video of at most 120 s: its blocks from the video's shot changes, each block's action
from frames seen by the vision model of the describing task, its spoken lines from the words heard with their times, checked by the shot prompt reader.
It SHALL keep nothing of the video, SHALL write nothing the video does not show or say, and SHALL warn of the lines whose speaker it guessed.

#### Scenario: A take of ours
- **WHEN** a 31 s take with four spoken lines is uploaded
- **THEN** the answer is a shot prompt whose sequence has those lines near their seconds and converts with the shot prompt import

#### Scenario: A paid provider
- **WHEN** the call names a remote provider without consent
- **THEN** it is refused asking for consent, and the consent says frames of the video are sent

### Requirement: A person whose age cannot be judged is not described

When a person in the video looks under 18 in any frame seen, the assistant SHALL refuse and describe nothing. When a person's age cannot be judged, it SHALL look at more frames and, if it still cannot, SHALL
describe the video without that person: the subject left blank for the person who uploads it to fill in, and nothing of the body, face, clothes or age. The two cases SHALL have different messages.

#### Scenario: Face covered at the start
- **WHEN** a person covers their face in the first frames of a block and is seen as an adult in a later one
- **THEN** the video is described in full

#### Scenario: Never seen
- **WHEN** the face of the only person is never visible
- **THEN** the answer has the action, the camera, the light and the lines, a blank subject and `subject_unknown: true`

#### Scenario: Looks under 18
- **WHEN** any frame seen shows someone who looks under 18
- **THEN** the video is refused and nothing is described

#### Scenario: Never seen, with nudity
- **WHEN** an age cannot be judged and there is nudity, or it cannot be ruled out
- **THEN** it is refused

#### Scenario: Other uses of the check
- **WHEN** a picture, a clip, a reference look or a shot of a reference video has a person whose age cannot be judged and no nudity
- **THEN** it is described without the person, the file is kept, and a reference goes on with its other shots

### Requirement: The times of a shot prompt from a video are written by the server

The server SHALL write the blocks in whole seconds, each heard line at a second inside its block, the sound and the restrictions, with `NO cuts` only when the video has no shot change; the model SHALL only write the descriptions. No token of the model (such as `<0xC2>`) SHALL be in the text.

#### Scenario: A video with a cut
- **WHEN** the video changes shot
- **THEN** the sequence says where and the restrictions do not forbid cuts

### Requirement: A long take is read in pieces

A block longer than 7.5 s SHALL be cut in pieces of at most that length, also in a video that has cuts.

#### Scenario: A continuous take
- **WHEN** a 70 s video has one cut at 64 s
- **THEN** its first 64 s are read in nine pieces, not in one

### Requirement: A take with more speech than the model says can be stretched

The conversion SHALL keep the words of every line. When lines step on each other it SHALL say in `blocking` how long the take would last stretched, and with `fit: "stretch"` it SHALL lengthen the take and spread the lines so that none does.

#### Scenario: A fast talker
- **WHEN** the take is converted with `fit: "stretch"`
- **THEN** the clips hold every line whole and `duration` is longer than the video's
