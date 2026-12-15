# video-colour-grade Specification

## Purpose
The correction of the oversaturated skin that generated clips can come out with (a face lit red, orange skin): the style and the negative prompt that ask the models for natural skin, and the colour grade that measures each clip when the video is put together and brings its saturation down, so that a videoclip does not show a red face next to a natural one.

## Requirements

### Requirement: The colour grade measures the skin of each clip and brings down the ones that are too colourful

A project that has `output.colour_grade` (video mode only) SHALL, after the clip of each scene is made and before the clips are joined, measure the colour of the skin on a few frames of the clip (the pixels in the Cb/Cr box of skin tones, their CIELAB chroma) and compare it with the same measure of a reference picture: `output.colour_grade.reference` (a file of the sources) when it is there, else the first picture the run drew. A clip whose skin chroma is more than `tolerance` times the reference's (`output.colour_grade.tolerance`, 1.15 by default, never below 1) SHALL be joined as a copy with one `eq=saturation` factor for the whole clip: the largest factor, never below 0.5, with which the skin chroma measured on the clip's frames as that factor leaves them falls to the limit (the chroma does not fall in step with the factor, so the first guess, the limit over the clip's skin chroma, is checked on the frames and lowered, at most five measurements); a clip whose first guess would be above 0.98, one with no skin to measure, and every clip of a project without the block SHALL be joined as they are. The kept clip and the cache entry SHALL stay the plain clip, the graded copy SHALL be cached by clip and factor (one per scene), and the sound SHALL be copied untouched.

#### Scenario: a clip with red skin

- **WHEN** the skin of a clip has a chroma of 42 and the reference's 26 with the default tolerance
- **THEN** the joined clip is a copy of it with an `eq=saturation` factor between 0.5 and the first guess of 0.712 (29.9 over 42), the largest that brings the measured skin to 29.9, and the run's `grade` phase names it

#### Scenario: a clip with natural skin or none

- **WHEN** the skin of a clip is under 1.15 times the reference's, or the clip shows no skin
- **THEN** the clip is joined as it is and no `grade` event is emitted for it

#### Scenario: the grade is not repeated

- **WHEN** a run is repeated with the same clip and the same factor
- **THEN** the graded copy of the cache is used and the phase is `skipped`

#### Scenario: it never fails a run

- **WHEN** the reference cannot be read, the frames cannot be measured or ffmpeg fails
- **THEN** the scene keeps its clip and the run says why in a warning

### Requirement: The run leaves what it measured

A run with the colour grade SHALL write `cache/colour-grade.json` with the reference, its look, the tolerance and, for each scene, the look of its clip (mean HSV saturation, share of skin, skin chroma) before and after and the factor applied, and SHALL say once, in a warning of `_global`, how many clips it brought down.

#### Scenario: the report

- **WHEN** a run with the grade ends
- **THEN** `cache/colour-grade.json` has an entry for every scene that was measured and the warning counts the clips with a factor under 1

### Requirement: A videoclip project has the grade on unless it is turned off

`chop/project` SHALL take `colour_grade` (default `true`). With it on, the project SHALL have `output.colour_grade` whose reference is the picture of the singer of the cast, else of the first member that has one, else none (the first picture of the run); and, when the base project has no negative prompt, `defaults.negative_prompt` SHALL be `oversaturated, red skin`. With `false` the project SHALL have no `output.colour_grade` (the negative prompt of the base is never replaced when it has one).

#### Scenario: the default

- **WHEN** `chop/project` is called without `colour_grade` for a song whose singer has a reference picture
- **THEN** the project has `output.colour_grade.reference` set to that picture

#### Scenario: turned off

- **WHEN** `chop/project` is called with `colour_grade: false`
- **THEN** the project has no `output.colour_grade`

### Requirement: The style of the image prompts names natural skin

The style Veritmo puts once at the end of every image prompt (`Style: palette; era; grain; lens.`) SHALL end with `natural skin tones`, and a prompt written with the style as it was before SHALL be taken clean (the style is never doubled).

#### Scenario: the style

- **WHEN** a treatment has a palette, an era, a grain and a lens
- **THEN** the suffix of every image prompt ends with `; natural skin tones.`
