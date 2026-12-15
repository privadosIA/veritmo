# setup-manage Specification

## Purpose
TBD - created by archiving change add-setup-manage-mode. Update Purpose after archive.

## Requirements

### Requirement: The installer records what it installed

The installer SHALL write, inside the install folder, a record of each item it installed with the files and folders it put in place (relative to the folder), their size, the release they came from and the features that asked for them, and SHALL record only items that finished.

#### Scenario: A finished install
- **WHEN** an install finishes
- **THEN** the record lists every file it put in place and no path outside the install folder

### Requirement: `veritmo setup` on an installed folder opens the management screen

When the folder holds a record, `veritmo setup` SHALL show what is installed and how much it takes, and offer to add features, remove a feature and uninstall everything; the machine SHALL be evaluated again and the features that fit now and did not before SHALL be pointed out. A folder with no record SHALL open the first-time wizard.

#### Scenario: A new card
- **WHEN** the machine can now run a feature that did not fit at install time
- **THEN** the add screen points it out as new for this machine

### Requirement: Removing touches only what was installed, and only after confirmation

Removing or uninstalling SHALL show what goes and how much it frees, ask for confirmation, remove only what the record lists, keep a file that changed since it was recorded and say so, keep what another installed feature still needs, stop the server of the install first, and never leave the install folder. Projects, the database, keys, settings and files of `models/` that are not in the record SHALL be kept unless the person chooses to remove them, and that choice SHALL be unchecked by default.

#### Scenario: Uninstalling with the defaults
- **WHEN** everything is uninstalled and the data choice is left as it came
- **THEN** the projects, the database, the keys and the person's own models are still there

#### Scenario: A shared program
- **WHEN** one of two features that use the same program is removed
- **THEN** the program stays
