## ADDED Requirements

### Requirement: An animated clip can be stored forward only

A project SHALL be able to ask, for all its scenes or for one, that the animation is stored forward and played once, with its last frame held for the rest of the scene. Without it the clip SHALL be the same as before, with the same hash.

#### Scenario: A scene that asks for it
- **WHEN** a scene has `playback: forward`
- **THEN** its clip has no reversed half and its last frame is held until the scene ends

#### Scenario: A project from before
- **WHEN** a project without `playback` runs again
- **THEN** its animations are taken from the cache
