# install-location Specification

## Purpose
Lets the person choose the disk and folder where Veritmo is installed. It covers showing free space, checking a folder without writing to it, and avoiding mixing the installation with other files.

## Requirements

### Requirement: The person chooses where Veritmo is installed

The page SHALL let the person choose the disk or the folder: the disks with their free space, a box to write the folder and, when the machine has a dialog, a button to pick it, before anything is installed.

#### Scenario: Another disk
- **WHEN** the person clicks the external disk
- **THEN** the folder proposed on it is taken and the plan is recalculated with the space of that disk

### Requirement: The folder is checked before the install, without writing

The page SHALL say what is wrong with the folder as it is typed (it does not fit, it cannot be written, it is the home folder or a system folder, it is synced with a cloud, it holds other things) and SHALL NOT allow the install while there is an error. The check SHALL NOT create the folder or write any file.

#### Scenario: Not enough room
- **WHEN** the plan needs 48 GB and the disk has 30 GB free
- **THEN** the page says how much is needed and how much is free, and the install button is off

#### Scenario: Nothing written
- **WHEN** the person types a folder that does not exist
- **THEN** it is not created by looking at it

### Requirement: A folder with other things is not mixed with Veritmo silently

When the person picks a folder that already holds things, the page SHALL propose a `Veritmo` folder inside it and say so; a folder that is empty or new SHALL be used as it is.

#### Scenario: Documents of the person
- **WHEN** the person picks a folder with their files
- **THEN** the install goes in `<folder>/Veritmo` and the page says why
