## MODIFIED Requirements

### Requirement: The duration is the length of the scene and the motion loops

The duration of a request SHALL be the length of the scene (`silence_seconds`). When it fits in one pass of the option on this machine, the clip SHALL be that long. When it does not, the clip SHALL be as long as the option makes by its settings and the server SHALL stretch it as the clip phase already does (slowed by at most 2x, then looped, or cut), and SHALL NOT chain clips. The answer to the request SHALL say the length of the clip (`clip_seconds`), and the options the longest pass, so a client can tell that a longer video repeats the same motion.

#### Scenario: a duration longer than the clip

- **WHEN** a video of 20 seconds is requested with an option whose clip is about 4 seconds
- **THEN** the scene lasts 20 seconds, the clip is looped to fill it, and the answer reports `clip_seconds`

#### Scenario: the cost does not follow the duration

- **WHEN** the same option is estimated for 15 and for 20 seconds, both longer than one pass
- **THEN** the time to generate the clip is the same and only the stretching changes

#### Scenario: the cost of a longer pass

- **WHEN** it is estimated for 2 and for 5 seconds, both within one pass
- **THEN** the estimate of the longer one is higher, because more frames are made

## ADDED Requirements

### Requirement: A generation plays forward when the model can make all of it

When the option can make the duration asked for in one pass on this machine, the generation SHALL ask for all of it and play it once, forward. When it cannot, the request SHALL be able to choose between going back and forth and holding the last frame, and the answer SHALL say which one is used, with a warning when half of the video will be seen in reverse.

#### Scenario: Someone walking for four seconds
- **WHEN** 4 s are asked for with an option that makes 5 s in one pass
- **THEN** the clip is made of 4 s and no part of it is played in reverse

#### Scenario: Longer than one pass
- **WHEN** 10 s are asked for without `playback`
- **THEN** the video goes back and forth as before, and the answer says so in `playback` and in a warning

#### Scenario: Knowing it before
- **WHEN** a client reads the options
- **THEN** each one says the longest pass it can make on this machine
