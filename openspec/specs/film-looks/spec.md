# film-looks Specification

## Purpose
A music video made as a film in a look (a miniature world, line drawings or an inked comic): one scene for each sung line, in places that change with the song, with a mannequin as its protagonist. A model plans the film; a fixed rule draws it.

## Requirements

### Requirement: A piece can be made in a look
A piece of the music mode SHALL accept a `look` from the list of the catalog. A piece with a look SHALL take its colours, letters and textures from it, and a piece without one SHALL behave as before.

#### Scenario: A piece in a look
- **WHEN** a piece is created with `look: "miniature"` for a song with lyrics
- **THEN** it answers `201`, keeps the look and has a plan of its film in it

#### Scenario: A look that does not exist
- **WHEN** a piece is created with a look that the catalog does not list
- **THEN** it answers `422` with the names of the looks and nothing is created

#### Scenario: What a look cannot carry
- **WHEN** a piece with a look is given a video track, a layer, a 3D piece or a size that is neither 16:9 nor 9:16
- **THEN** it answers `422` with the reason

#### Scenario: No look
- **WHEN** a piece is created without `look`
- **THEN** its page is the same as before this capability

### Requirement: The looks have drawings for the words of a song
Each look SHALL draw, by name, the pieces of its kit; the diagram SHALL also draw the drawings of a pinned set whose licence allows it. The miniature SHALL draw only solid pieces of its own. The kit SHALL give each piece its size and place from its role, with one or two main pieces that nothing covers. The set SHALL NOT include trademarks. The server SHALL find the drawings for the objects of a scene and give the writer only those.

#### Scenario: An object with a drawing
- **WHEN** a scene asks for `umbrella`
- **THEN** the writer receives its name and both looks draw it

#### Scenario: The thing before what carries it
- **WHEN** `heart` is searched
- **THEN** the first answer is a heart

#### Scenario: An object with no drawing
- **WHEN** a scene asks for an object that has none, by name, tag or synonym
- **THEN** the nearest is given, or the object is left out, and the scene is still written

#### Scenario: A brand
- **WHEN** the name of a company is searched
- **THEN** no drawing of its mark is found

### Requirement: A film is planned before its scenes
The server SHALL make a plan of the whole song before drawing it: for each scene its metaphor, objects, key word and join, and for the film an object that comes back. The plan SHALL be kept, readable and editable.

#### Scenario: Variety
- **WHEN** two scenes in a row would have the same main thing
- **THEN** the second keeps only what tells it apart

#### Scenario: The chorus
- **WHEN** a chorus sounds for the second time
- **THEN** its scenes bring what the first time brought, with another shot, movement or light, and nothing added

#### Scenario: Nobody sings
- **WHEN** a part of the song has no lyric
- **THEN** it has scenes, with no words

#### Scenario: One scene of the plan is edited
- **WHEN** the person changes the metaphor of one scene and asks for the film
- **THEN** that scene is drawn with it and the model is not asked

### Requirement: The model only plans
The film SHALL be planned by the assistant the person has chosen, local or not, and no model SHALL be required by name. The code of every scene SHALL be written from the plan by a fixed rule: no code written by a model, the one an earlier version kept included, SHALL reach a page.

#### Scenario: No assistant
- **WHEN** there is no assistant
- **THEN** the plan is made by the fixed rule too and the film is drawn

#### Scenario: A small card
- **WHEN** the plan is asked of a small model on a card of 8 GB
- **THEN** the model is loaded with the context the question needs and the plan is made

#### Scenario: A film made before
- **WHEN** a piece keeps code a model wrote and a plan with `by: chorus` or an old join
- **THEN** it opens and is drawn again by the rule from its plan

#### Scenario: Scenes asked for
- **WHEN** scenes are asked to be written for a piece in a look
- **THEN** it answers `422` saying the film is drawn from its plan

### Requirement: A scene can be drawn again alone
A film SHALL be drawn scene by scene, with the joins between them, and only what changed SHALL be drawn again.

#### Scenario: One scene changes
- **WHEN** one scene of a drawn film changes and the film is drawn
- **THEN** that scene and at most its two neighbours are drawn, and the rest come from the cache

#### Scenario: The joins
- **WHEN** the scenes are drawn apart and put together
- **THEN** each join is the same as in the film drawn whole

#### Scenario: The words
- **WHEN** a line is sung
- **THEN** every word of it can be read, whole, inside the frame, at its time, and no drawing is over the large word

### Requirement: The looks are public
The looks, their drawings and their contract SHALL be in the public repository, with the credits of what they carry.

#### Scenario: The published copy
- **WHEN** the published copy is made
- **THEN** the looks work in it and the licences of the drawings and of three.js are in the notices

### Requirement: A film can have a figure
The looks SHALL draw, by the name `figure`, a jointed mannequin with no face that moves as a scene says, from movements kept as data, those of the look or those the person made; no other person nor any face SHALL be drawn and no model SHALL run to draw it.

#### Scenario: A movement
- **WHEN** a scene draws the figure with `does`
- **THEN** it does that movement, with the piece it needs, its feet on the floor

#### Scenario: A movement it does not have
- **WHEN** a scene asks for a movement that is neither in the list nor one of the person's
- **THEN** it waits and the scene is warned

#### Scenario: The protagonist
- **WHEN** a scene has a figure
- **THEN** it is the main piece and the others are drawn at their size beside it

#### Scenario: The plan
- **WHEN** a film is planned
- **THEN** the figure is in at least two of every three scenes, in the first and the last, never missing from two in a row, and each says what it does

#### Scenario: The verse says what it does
- **WHEN** a line says to dance, to walk or to close the eyes
- **THEN** the figure dances, walks, or lies down or lowers its head, whatever the model answered

#### Scenario: A movement of the person
- **WHEN** a scene says a movement the person made
- **THEN** both looks draw it, by the same rules as those of the list

### Requirement: A film happens in places
A scene of a film SHALL stand in a set with a light, both built by the kit; the plan SHALL give the song two to four sets by its parts.

#### Scenario: Verse and chorus
- **WHEN** a song has verses and a chorus
- **THEN** each part is always in its own set and the chorus in another than the verse

#### Scenario: One after another
- **WHEN** two scenes in a row stand in the same set
- **THEN** the camera goes on through it, with no join

#### Scenario: A thing that can be used
- **WHEN** a scene brings a bed and a figure
- **THEN** the figure lies on it

#### Scenario: Always in the picture
- **WHEN** a line is sung in a scene with a figure
- **THEN** the figure is inside the frame

### Requirement: A set admits its own things
Each set SHALL admit a list of pieces and the plan SHALL bring no other, at most one symbol and one or two things a scene; no piece SHALL stand on a stick, rain SHALL not fall under a roof, and a large word that would cover the figure or what the scene shows SHALL not be written. The page SHALL show what the plan says, whatever the code of the scene asks.

#### Scenario: A bed in the street
- **WHEN** a scene in the street asks for a bed
- **THEN** it is changed for a thing of the street or left out

#### Scenario: No room for the large word
- **WHEN** the large word fits nowhere without covering the figure
- **THEN** it is only in the line

### Requirement: The person's scenes stay
A new plan and the rules of the server SHALL leave a scene with `by: person` as it is, unless all of the film is asked again; the server SHALL tell, for a look, the pieces, movements, shots, joins, sets and lights a scene can be made of.

#### Scenario: A new plan
- **WHEN** a plan is asked again after the person changed a scene
- **THEN** that scene is the same and the model was told of it

### Requirement: A film shows what is sung
Each scene SHALL hold at most one line, and a written line that is not heard where it is put SHALL be left out and reported.

#### Scenario: A line nobody sings
- **WHEN** a written line is not heard in the song
- **THEN** no scene shows it and the person is told which

### Requirement: A new plan can be asked for
The person SHALL be able to have the model plan a film again, and changing words SHALL keep the scenes whose line did not change.

#### Scenario: A word is moved
- **WHEN** the time of a word changes
- **THEN** the scenes that sing the same keep their plan

### Requirement: The whole film is one job

The server SHALL make the film of a piece in a look with one request, `POST /api/music-motion/pieces/{id}/film`: hearing the words, planning and drawing, without hearing or planning again what is heard and planned. The piece SHALL say where it is in `film` (`step`, `done`, `total`, `error`, `notes`, `started_at`, `finished_at`, `step_started_at`, `seconds_left`).

#### Scenario: A new piece
- **WHEN** the film of a piece just made is asked for
- **THEN** it goes through `listening`, `planning` and `drawing` to `done`, and the piece has its video

#### Scenario: After a change
- **WHEN** a person changes one scene of the plan and asks for the film again
- **THEN** the model is not asked and the video is drawn again

#### Scenario: Stopped or interrupted
- **WHEN** the job is stopped with `DELETE`, or the server restarts while it works
- **THEN** `film.step` is `cancelled` or `failed`, what was done stays, and asking again goes on from it

### Requirement: The time of the whole film is told

Each look of the catalog SHALL say `total_seconds_per_second`, the time of the three steps for each second of song corrected with what this machine has taken. `film.seconds_left` SHALL be absent when it is not known.

#### Scenario: A step past its forecast
- **WHEN** a step with nothing to count takes longer than forecast
- **THEN** `film` has no `seconds_left`

### Requirement: The pieces are listed by look

`GET /api/music-motion/pieces` and `/pieces/counts` SHALL take `look`, a name of a look, `any` or `none`, and answer `400` to another value. `none` SHALL keep only the pieces made in no look; with no `look` every piece is listed.

#### Scenario: Only the films
- **WHEN** the list is asked for with `look=any`
- **THEN** it holds the pieces made in a look and no other

#### Scenario: Only the pieces edited by parts
- **WHEN** the list or the counts are asked for with `look=none`
- **THEN** they hold the pieces made in no look, a copy of a film among them, and no film

### Requirement: The figure uses the place

With no movement asked by its line, the figure of a scene SHALL do something of its set, not the same as in the scene before, also where nobody sings; it SHALL only look around in one scene of five at most.

#### Scenario: A line that names a thing
- **WHEN** a line names something the figure knows how to use and the set admits it
- **THEN** the figure uses it

#### Scenario: A line with nothing to act
- **WHEN** a line asks for no movement
- **THEN** the figure sits, lies, looks out of the window, plays, leans or dances where there is rhythm

#### Scenario: A plan of before
- **WHEN** a plan joins a scene by a house or by a clock
- **THEN** it is read as a window and nothing is refused

### Requirement: Nothing covers the figure
Nothing of the set nor of the scene SHALL stand between the camera and the figure: what would is moved aside or farther back, or painted behind it in the line drawing. The light of the night that is the figure's SHALL not fall on what it holds or sits on.

#### Scenario: A thing in the way
- **WHEN** a piece of the set or of the scene would pass before the figure at some moment of its scene
- **THEN** it is placed where it does not, or left out when there is no such place

#### Scenario: Writing at the table
- **WHEN** the figure writes at a table
- **THEN** nothing stands on the table between it and the camera

#### Scenario: At night
- **WHEN** a figure sits or plays in a scene at night
- **THEN** the chair and the instrument are lit as the set is

### Requirement: The person writes what is read in a scene
A scene of the film plan SHALL take a `text` that is read in place of what is sung, at the time of its line, and an empty one that shows nothing. The song, its lyric and the times of its words SHALL NOT change.

#### Scenario: another phrase
- **WHEN** a line sung in six words is given a text of six words
- **THEN** each new word is lit at the time of the word it replaces, and the song map is as it was

#### Scenario: a longer one
- **WHEN** the text has more words than the line and they fit in its time
- **THEN** they share the time of the line by their length

#### Scenario: one that does not fit
- **WHEN** the words would have to pass faster than one every 0.12 seconds
- **THEN** the answer is `422` and says how many words fit

### Requirement: The letter of a film can be changed
The film plan SHALL take the typeface, size, colours, place and entrance of the letter, for the film and for a scene, from what the look lists. Whatever is chosen, the words SHALL follow the voice, be read over what is behind them, stay in the frame and not cover the figure.

#### Scenario: another typeface for the film
- **WHEN** the person chooses another typeface and a large size
- **THEN** every scene has it, with no word cut or out of the frame, lit at the same times as before

#### Scenario: over the drawing
- **WHEN** the person places the line over the drawing
- **THEN** the picture takes the whole frame, nothing of it moves, and the line is read at its foot in every set and light, clear of the figure

#### Scenario: the large word behind the figure
- **WHEN** a new film is planned
- **THEN** its large word stands behind the figure, moved aside where the figure would hide one of its letters

#### Scenario: a colour that is not read
- **WHEN** a colour of the palette has too little contrast in the light of a scene
- **THEN** it is not offered for that light, and a plan that says it is answered `422`

### Requirement: A film can have no letter
The film plan SHALL take `letter: false`, which draws no line and no large word and gives the picture the whole frame, and SHALL keep the texts so that the letter can come back.

#### Scenario: without letter
- **WHEN** a film in `miniature` with `letter: false` is drawn
- **THEN** no word is seen and the picture has no band under it

### Requirement: The things of a scene act
Each piece of a look SHALL have movements of its own, listed with the look, and a scene SHALL say which one each of its pieces makes, whether it is the main one or not.

#### Scenario: the clock runs back
- **WHEN** a scene whose main piece is the clock says `runs-back`
- **THEN** its hands turn backwards from the word that names it, or from the start of the scene when none does

#### Scenario: an act the piece does not have
- **WHEN** a scene asks a chair to go out
- **THEN** the answer is `422` naming the piece and what it can do

### Requirement: A scene can be asked for in the person's words
The server SHALL answer a sentence of the person with the scene as it was, changed only in what the sentence names, without saving it, and SHALL say what of the sentence cannot be shown. What a sentence names SHALL be read by a fixed rule, in Spanish and English: a place, a light, what the figure does or feels, a thing and what it does, the camera and the large word. What it names SHALL be in the scene, whatever the model answers; what it does not name SHALL stay. `left_out` SHALL hold only what the person asked for, in their words.

#### Scenario: a mood
- **WHEN** the person says "que esté triste, viendo llover por la ventana"
- **THEN** the answer is a scene in a place with a window, with a movement that says it, and the film plan is as it was

#### Scenario: something the look has not
- **WHEN** the person asks for a dragon
- **THEN** `left_out` says so in the person's words, and the rest of the sentence is answered

#### Scenario: several things named
- **WHEN** the person says "en la playa de día, triste, y un reloj que va hacia atrás" of a scene in a room at night
- **THEN** the scene is on the beach, by day, with a sad gesture and the clock running back, although the beach does not usually have a clock

#### Scenario: only the place
- **WHEN** the person says "que esté en la playa"
- **THEN** the place is the only change: nothing is added nor taken away, and the shot and the large word are as they were

### Requirement: A film can be copied to a piece that is edited by parts
The server SHALL make, from a film, a new piece of the same song that has the film without its letter as its video track and its verses as parts over it, each editable. The film SHALL NOT change.

#### Scenario: the copy
- **WHEN** a film of twenty-five scenes is copied
- **THEN** the new piece has one video item from the start to the end, a typographic piece for each scene that reads something, and takes the routes that a film refuses

#### Scenario: the large word
- **WHEN** a film with large words is copied and `big_word` is not `false`
- **THEN** the video of the copy has them as the film has them, and no line under the picture

#### Scenario: a film with its letter
- **WHEN** the film was drawn with its letter
- **THEN** it is drawn again without it for the copy, the new piece says how far it is, and the video of the film is still the one with letter

### Requirement: The shade of a drawn scene reaches its edges
While a light that goes on, off or flickers darkens a `diagram` scene, what is painted the colour of the paper under the line and around its letters SHALL be darkened by as much.

#### Scenario: a streetlamp going out by day
- **WHEN** a scene with the line under the picture darkens
- **THEN** the edge of the frame under the line darkens as the opposite edge does, and the line is read

### Requirement: A vague sentence is answered with a guess
When the fixed rule recognises nothing in the sentence a scene is asked for with, and the sentence does not ask for something the look has not, the model SHALL propose a scene and the answer SHALL say it is a guess.

#### Scenario: a vague sentence
- **WHEN** the person says "más romántico"
- **THEN** the answer is a scene the model proposes, marked as a guess, and nothing is saved

#### Scenario: something is recognised
- **WHEN** the sentence names a place, a light, a thing or what the figure does
- **THEN** only what it names changes, and the answer is not a guess

### Requirement: A look carries what films are made of
A look SHALL be added only if it draws the sets, lights, pieces, acts, movements and lettering that a film plan can say, by the same rules of the figure as the others, so that the same plan can be drawn in any look. What a look cannot draw SHALL be told by the server before the film is made.

#### Scenario: the same plan
- **WHEN** a plan made for one look is drawn in another
- **THEN** its scenes happen in the same places, with the same things doing the same, and nothing covers the figure

#### Scenario: something it does not draw
- **WHEN** a look has no way to draw a piece the plan names
- **THEN** the server says which before drawing

### Requirement: There is an inked comic look
The catalog SHALL list a look `comic`, "Cómic" in Spanish and "Comic" in English, that draws the plan of a film with the drawing of `diagram`, inked: brush lines, two flat colours a light, dots for the shade, the line in a caption box and the large word in heavy capitals, moving on twelve poses a second. It SHALL do all that the other looks do, and what a person chooses of the letter SHALL win over its own. What the figure holds SHALL be drawn so that it is told apart from the figure.

#### Scenario: the same plan as the diagram
- **WHEN** a plan made for `diagram` is drawn in `comic`
- **THEN** its scenes have the same places, things, acts and movements

#### Scenario: its forecast
- **WHEN** the catalog is asked for the looks
- **THEN** the seconds of drawing it tells for `comic` are those measured for `comic`

#### Scenario: a plan in the street
- **WHEN** the plan of a film is made and its scenes are in the street
- **THEN** the time left counts what a scene in the street takes, not a middle figure of every place

#### Scenario: a copy edited by parts
- **WHEN** a film in `comic` is copied to a piece edited by parts
- **THEN** its words are read over the drawing with no caption box

### Requirement: What the letter brings is seen
A thing a scene brings from the letter SHALL be drawn with an inside, unless it is only lines; no thing of the set SHALL stand between it and who looks; on the floor near a figure that walks it SHALL stand to a side of the walk. A figure that lies on a bed SHALL lie on a mattress of its length. This holds in every look.

#### Scenario: a balloon in front of a wall
- **WHEN** a scene brings a balloon
- **THEN** the wall is not seen through it

#### Scenario: a heart and a chair
- **WHEN** a scene brings a heart in a room with a chair
- **THEN** the heart is not under the chair nor behind it

### Requirement: A film can be vertical
A look SHALL draw a film at 9:16 as well as at 16:9 from the same plan. A vertical film SHALL frame its scenes for that proportion, not crop the wide picture, and SHALL keep every rule of the figure. A film at 16:9 SHALL be drawn as if there were no other, but for two who hug, who are drawn the same way in both proportions.

#### Scenario: the same scene in both
- **WHEN** a scene with a figure standing in a street is drawn at 16:9 and at 9:16
- **THEN** both have the same place, light, things and movement, and in the vertical one the figure is whole and takes at least 45 % of the height (36 % in a scene that writes a large word)

#### Scenario: a movement that crosses the set
- **WHEN** a vertical scene has a movement of the person that crosses the set
- **THEN** the camera goes with it, the figure stays whole inside the picture and the picture is never taller than 5 m

#### Scenario: a wide film
- **WHEN** a film at 16:9 is drawn
- **THEN** its frames are the same as before there were vertical ones, but for the scenes where two hug

#### Scenario: two who hug
- **WHEN** a scene has two figures and they hug, at 16:9 or at 9:16
- **THEN** they stand face to face, close, the arms of each round the back of the other and their heads side by side; a scene with one figure that hugs is as it was

#### Scenario: the bare table of the miniature
- **WHEN** a scene of the miniature on its table is drawn at 9:16
- **THEN** the table fills the picture, with no empty wall over the figure, and it is not darker than at 16:9 in the same light

### Requirement: The letter of a vertical film is clear of what the apps lay over it
In a vertical film no line and no large word SHALL enter the top 15 %, the bottom 20 % nor the outer 12 % of each side of the frame. A line SHALL be drawn over the picture in at most three rows, or go smaller before it takes a fourth, and SHALL not cover the figure.

#### Scenario: a long line
- **WHEN** a line of eleven words is sung in a vertical film
- **THEN** it is read whole in two or three rows inside that space, each word at its time

#### Scenario: the line above
- **WHEN** the person places the line above
- **THEN** it stands just under the top 15 %

#### Scenario: the large word
- **WHEN** a vertical scene writes a large word
- **THEN** the word is behind the figure and over its head, a long one takes at least 70 % of the width between the margins, and no letter of it is hidden more than in a wide film

#### Scenario: the box of a line of the comic
- **WHEN** a line of three rows is sung in a vertical comic film
- **THEN** its box has its width and its place from the first word, shows the rows that have begun and grows down a row at a time, and no word moves

### Requirement: A film can have versions
The server SHALL make from the plan of a film, with what the person changed in it, a piece of its own in the other format, whole or an excerpt of it, without asking a model nor listening to the song again, and SHALL say in it which film it comes from. Neither SHALL change with the other.

#### Scenario: also in vertical
- **WHEN** a vertical version of a wide film with two scenes changed by hand is asked for
- **THEN** it answers `202` with a new piece in the same look, those two scenes are as the person left them, and the first film is untouched

#### Scenario: the same film
- **WHEN** a version in the format the film has is asked for with no excerpt
- **THEN** it answers `422` and nothing is created

#### Scenario: no plan yet
- **WHEN** a version of a film that has not been planned is asked for
- **THEN** it answers `409`

#### Scenario: a part stays a part
- **WHEN** an excerpt is made again in the other format, or a version of that version
- **THEN** the piece says which part of the whole song it is, in the seconds of that song

#### Scenario: the notes in another language
- **WHEN** a film has notes
- **THEN** each thing they say is also given with a code and its data, and the notes stay as they were

#### Scenario: how long a vertical film takes
- **WHEN** the looks are asked for
- **THEN** each says what a second of song takes for a vertical film, drawing and whole, beside what it takes for a wide one

### Requirement: An excerpt is cut where the song allows
An excerpt SHALL last from 15 to 60 seconds and SHALL never cut a word; where it was asked SHALL be moved at most 1.5 s to the nearest place between lines, or to a bar where nobody sings, and the answer SHALL say where it was left. Its words and its beats SHALL keep their place against the sound.

#### Scenario: a chorus
- **WHEN** an excerpt from 0:41.2 to 1:10.9 is asked for and a line begins at 0:40.6 and another ends at 1:11.5
- **THEN** it takes both lines whole and says its times

#### Scenario: too long
- **WHEN** an excerpt of 90 seconds is asked for
- **THEN** it answers `422` with the two limits

### Requirement: Excerpts are proposed
The server SHALL propose up to three excerpts of a film of a length asked for, the chorus first when the song has one, each with its times, why it was chosen and its first line.

#### Scenario: a song with a chorus
- **WHEN** excerpts of 30 seconds of a song with a chorus are asked for
- **THEN** the first has `why: "chorus"` and begins with a line of it

#### Scenario: a song with no lyric
- **WHEN** excerpts of an instrumental song are asked for
- **THEN** they are taken by how loud it is, on whole bars, with no first line

### Requirement: The language of a song can be said and the song heard again
`POST .../transcribe` SHALL take a `language`, hear the song in it and keep it as the piece's, which the piece SHALL say when it is read. A
refusal of that route SHALL say which it is with a `reason`.

#### Scenario: said once, it is kept
- **WHEN** a piece is heard with a language and then again with none
- **THEN** both readings are in that language and the piece says it

#### Scenario: not a language
- **WHEN** what is sent is not a code of two or three letters
- **THEN** it is refused with `language_format` and nothing changes

#### Scenario: a film being made
- **WHEN** the film of the piece is being made
- **THEN** hearing it again is refused with `film_busy`
