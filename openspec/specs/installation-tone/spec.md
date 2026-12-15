# installation-tone Specification

## Purpose
The voice of the installation of Veritmo: close, funny and honest, in Spanish and in English. It says where humor belongs, where it never does, how a joke crosses into English, that waits are announced, and what is checked automatically.

## Requirements

### Requirement: The installation talks like people, with humor where it is safe

The human-facing texts of the installation SHALL use a close and funny tone in welcomes, waits, successes, summaries and empty states, with at most one joke per screen or step. Those texts are the setup page and its wizard, the unattended install output, the service commands, the install and build scripts of the components, and the Proxmox script with its windows and its login banner.

#### Scenario: A welcome
- **WHEN** the person opens the setup page or the Proxmox script for the first time
- **THEN** the welcome says what is about to happen in plain words and may carry one light joke

### Requirement: A joke is never at the cost of the person

A joke SHALL NOT be about the person's hardware, experience or choices, and SHALL NOT carry a double meaning. The fact a text has to give SHALL come first and the joke after it.

#### Scenario: A weak machine
- **WHEN** the machine is too small for a feature
- **THEN** the text says plainly what does not fit and why, and does not make fun of the machine

### Requirement: Waits are announced

A step that can take minutes (a large download, a build, a driver compile) SHALL say before it starts that it takes a while and that it is not stuck, and SHALL show progress or what it is doing.

#### Scenario: A long wait
- **WHEN** a download of more than a gigabyte starts
- **THEN** the text says that it takes a few minutes and that it is not stuck, and a progress bar is shown

### Requirement: Serious things stay serious

Errors, warnings about irreversible actions (removals, deletions, overwrites), licences, Secure Boot, drivers, security and permissions SHALL be written plainly and completely, with no joke in them. A text near one of them MAY be light, but the message itself never is.

#### Scenario: A removal
- **WHEN** the setup page asks to confirm the removal of the install or of the person's data
- **THEN** the confirmation says exactly what will be removed and that it cannot be undone, in plain words

#### Scenario: An error
- **WHEN** a step fails
- **THEN** the message says what failed, why when it is known, and what to do, with no humor

### Requirement: A joke has to be understood in both languages

Every text with humor SHALL exist in Spanish and in English. A joke that only works in one language SHALL be replaced in the other or carry a short explanation of it; the English text SHALL be understandable without knowing Spanish.

#### Scenario: A Spanish-only word
- **WHEN** a Spanish joke rests on a word with no English equivalent
- **THEN** the English text says what it means in a few words or uses another joke

### Requirement: Machine-readable output is not touched

JSON answers, API fields, exit codes, the output of `--status` and anything a program reads SHALL be unchanged by the tone: humor lives only in text meant for a person.

#### Scenario: A script reads the status
- **WHEN** a script runs `veritmo setup --status` or reads an API answer
- **THEN** the fields and values are the same as before this change

### Requirement: The Python parts wink at the Knights Who Say Ni

The install and build steps of the Python engines SHALL greet with one line about the Knights Who Say Ni (they want a shrubbery), once per install and not once per package, and never inside a message that reports an error.

#### Scenario: Python engines are installed
- **WHEN** the install reaches the Python services
- **THEN** one line with the wink is shown at the start of that part, and the rest of the output is as usual

### Requirement: The tone is written down and checked

The rules (where humor goes, where it never goes, how it is written and translated) SHALL be in `docs/TONE.md` and `docs/TONE.es.md`. The texts with humor SHALL be in a catalogue that a test reads: it SHALL fail when a catalogued text is missing in one language, and when a text of a serious kind (errors, removals, licences, Secure Boot, drivers) carries a catalogued joke.

#### Scenario: A joke in one language only
- **WHEN** a catalogued text has Spanish and no English
- **THEN** the test fails and names the text

#### Scenario: A joke in an error
- **WHEN** an error message contains a catalogued joke
- **THEN** the test fails and names the message
