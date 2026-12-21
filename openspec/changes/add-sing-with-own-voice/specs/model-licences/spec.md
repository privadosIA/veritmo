# Spec Delta

## ADDED Requirements

### Requirement: Vevo2 is downloaded only after its licence is accepted and its weights are never bundled or converted

Downloading the Vevo2 weights (`RMSnow/Vevo2`, CC BY-NC-ND 4.0) SHALL require the explicit acceptance of the licence (`accept_licence`) through every way
a model is downloaded (the setup, the unattended setup, the Models screen and `POST /api/downloads`), given after the terms are shown: non-commercial use
only, no derivatives, and the person's responsibility. Without it the download SHALL be refused with the reason. The weights SHALL NOT be in the
repository, in a component archive, in an image or in a release, and Veritmo SHALL NOT convert, quantise or re-save them in another format: the service
reads the files as they were downloaded. Nothing SHALL preselect, install or choose it for the person.

#### Scenario: Download without acceptance
- **WHEN** a client asks for the Vevo2 download without `accept_licence`
- **THEN** it is refused and the answer carries the licence's terms to show

#### Scenario: Setup "all"
- **WHEN** the person selects "all" in the setup
- **THEN** Vevo2 is left out and the page says why

#### Scenario: Files as downloaded
- **WHEN** the weights are downloaded and the service starts
- **THEN** it reads the downloaded files, and no converted copy of them is created anywhere on the machine

#### Scenario: Packaging
- **WHEN** a component archive, an image or a release is built
- **THEN** a check fails if any Vevo2 weight file is inside it

### Requirement: The licences each voice conversion engine needs are read and written down

`docs/MODEL_LICENCES.md` SHALL list, for Vevo2 and for RVC, the licence of the weights and of every other file the engine needs at inference (Vevo2:
tokenizers, acoustic model, vocoder, any encoder it pulls in; RVC: the content encoder, the pitch extractor and the pretrained generators), and the
licence of the code each port follows, each read from its source at a pinned revision; a file whose licence
is not found SHALL be listed as not found and SHALL block the download of that file until it is read.

#### Scenario: The table
- **WHEN** a person opens `docs/MODEL_LICENCES.md`
- **THEN** there is a table with each file, its licence, where it was read and the date

### Requirement: A voice model made from the person's own voice is theirs

A voice model the person made from their own voice SHALL be treated as the person's, not as a catalog model: Veritmo SHALL NOT download, ship or ask for
a licence acceptance for it, SHALL keep it on this machine, and SHALL say in `docs/MODEL_LICENCES.md` that the licences that bind its base files (the files
it was trained on top of) are those of the table.

#### Scenario: Using a trained voice
- **WHEN** a person uses their own voice model with RVC
- **THEN** no licence acceptance is asked for the model, and the acceptance asked (if any) is for the base files that need it
