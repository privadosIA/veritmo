# folder-choice Specification

## Purpose
Lets the person choose where Veritmo keeps the models and where it keeps what it makes (the projects), at install time and later from the panel or the console, and changes it without losing anything: the new folder is checked before anything is touched, a copy is made in the background and verified, the choice is kept next to the database and the links are made again at every start, and the old folder is never deleted by the change itself.

## Requirements

### Requirement: The person's choice of folders wins and is kept next to the database

The server SHALL keep the folder chosen for the models and the one chosen for the projects in a file next to the database, read before the database is opened. For each folder it SHALL take, in this order: the choice file; `--models-dir` / `--media-dir`; `MODELS_DIR` / `MEDIA_DIR` (including `/etc/veritmo/env`); the user file `models-dir`; the install folder. With `VERITMO_FOLDERS_LOCK=1` or `--lock-folders` the choice file SHALL be ignored and the order SHALL be the one without it. Every answer about a folder SHALL say where it comes from (`choice`, `flag`, `env`, `user-file`, `install`, `default`) and whether it is locked and by what.

#### Scenario: What the installer left does not win
- **WHEN** `/etc/veritmo/env` says `MODELS_DIR=/srv/a` and the person chose `/srv/b` in the panel
- **THEN** after the restart the models folder is `/srv/b`, and the answer says `source: "choice"`

#### Scenario: Locked from outside
- **WHEN** the server starts with `--lock-folders` and a choice file exists
- **THEN** the folders are those of the flags and the environment, the answer says `locked: true` and by what, and the change is refused with that reason

#### Scenario: No choice
- **WHEN** there is no choice file
- **THEN** the folders are resolved as before and the answer says which of flag, environment, user file or install they come from

### Requirement: A new folder is checked, without changing anything, and refused with a reason

Checking a folder SHALL change nothing and SHALL answer with the problems, each with a stable code, the warnings, the free space of the disk of that folder, the space the change needs, whether it is a network folder and whether the models and the projects share a disk. It SHALL refuse: a path that is not absolute (on Windows one with a drive and no separator, or with a separator and no drive), the root of a disk, a system folder, a folder inside the other one or around it (links resolved, case-blind where the system is), the folders of the program (the install, the executable, the database and the settings), a folder that cannot be written, a folder that does not have the room, and a folder that was a mounted disk and is not now. It SHALL warn, and ask to accept, when the folder has files that belong to neither Veritmo nor the kind of thing kept there. A folder with spaces in its path, a Windows drive letter and a network path SHALL be accepted when they pass the rest.

#### Scenario: Not absolute
- **WHEN** the path is `models` or `C:` or `\data`
- **THEN** it is refused with `not_absolute` and nothing is touched

#### Scenario: Inside the other
- **WHEN** the projects folder is chosen inside the models folder
- **THEN** it is refused with `nested` naming both

#### Scenario: Network folder not mounted
- **WHEN** the folder is an empty directory at the mount point of a network folder that is not mounted
- **THEN** it is refused with `not_mounted`, and it is not taken for an empty folder to use

#### Scenario: No room, two folders on one disk
- **WHEN** the models and the projects are on the same disk and together need more than it has free
- **THEN** the check says how much is needed and how much is free on that disk

#### Scenario: Other files
- **WHEN** the folder holds files that are neither model files nor projects
- **THEN** the check warns with `foreign_files`, names a few of them, and the change needs that code in `accept`

#### Scenario: The old folder of the same folder is still there
- **WHEN** a folder is checked or changed while the old folder that the last change of THAT SAME folder left has not been deleted (and the change does not go back to it)
- **THEN** the check warns with `old_stays`, naming that old folder, whose it is and what it holds, saying that it stays where it is and has to be deleted by hand, and the change needs `old_stays` in `accept`

### Requirement: Inside a container only the paths seen from inside count

In a container (`LXC`, `Docker`) a folder that does not exist inside it SHALL be refused as not mounted, and the answer SHALL give the way to mount it: for Proxmox `pct set <CTID> -mp0 <host folder>,mp=<this path>`, for Docker the `volumes:` line of the compose file and the `-v` form. A folder that is on the container's own disk SHALL be accepted with the warning that it goes with the container.

#### Scenario: Not mounted
- **WHEN** a folder that is not inside the container is chosen
- **THEN** the answer says it is not mounted and gives the command for the kind of container it runs in

### Requirement: A folder can be changed by using what is there or by copying what is kept

Changing a folder SHALL have two modes: `use`, which keeps what is in the new folder and copies nothing, and `copy`, which copies what the current folder holds. `copy` SHALL run in the background and report the files and bytes done, the rate and the file in hand; SHALL write each file under a temporary name and rename it when it is whole; SHALL skip what is already there with the same size and time; SHALL be cut at the person's request and continued by asking again, also after the server was restarted; and SHALL be checked: for projects the size, the modification time and the SHA-256 of every file; for models the size and the time, and the SHA-256 where the catalog gives one. The choice SHALL be written only when the copy is complete and checked. When anything fails, the choice, the links and the current folder SHALL stay as they were.

#### Scenario: Cut and continued
- **WHEN** the copy is cut half way and the same change is asked again
- **THEN** the files already copied are not copied again and the copy ends and is checked

#### Scenario: The disk fills
- **WHEN** the destination runs out of space during the copy
- **THEN** the change fails saying so, the folder in use is the same as before and the choice file is unchanged

#### Scenario: The destination goes away
- **WHEN** the destination is unmounted during the copy
- **THEN** the change fails and nothing was switched

#### Scenario: Use what is there
- **WHEN** a folder with models in it is chosen with `use`
- **THEN** nothing is copied, the models in it are those the server has after the restart, and a project the database knows that is not in it is listed

### Requirement: Nothing is changed while something works, and the engines are stopped first

A change SHALL be refused, naming them, while a run is going or queued, a download is going or a generation is going. While the projects are copied no run SHALL start, and while the models are copied no download SHALL start. Engines that have models open SHALL be stopped before the switch.

#### Scenario: A run is going
- **WHEN** a change is asked with a run going
- **THEN** it is refused with the project and the run, and nothing is started

#### Scenario: Runs during the copy of the projects
- **WHEN** the projects are being copied and a run is launched
- **THEN** it is refused saying the projects are being moved

### Requirement: Applying the change may need a restart, and the server says how

After the switch the server SHALL refuse runs and downloads until it is restarted and SHALL say so in its answers. When it runs as a service it SHALL restart by itself; otherwise the answer and `veritmo folders` SHALL say, in plain words and with the command when it is known, that it has to be stopped and started again and that nothing changes until then.

#### Scenario: A service
- **WHEN** the change is switched on a server that runs as a service
- **THEN** the server restarts by itself and the new folders are the ones in use

#### Scenario: Not a service
- **WHEN** the change is switched on a server started by hand
- **THEN** the answer says to stop and start it again, and the old folders are still in use until then

### Requirement: The old folder is never deleted by the change

The change SHALL leave the old folder as it was and say how much it holds. Deleting it SHALL be a separate action that asks for the old path to be typed, SHALL be allowed only when the copy was checked and the folder is not the one in use, SHALL re-check the copy of each file before removing it, and SHALL remove only the files that were copied, leaving and naming anything else that is there.

#### Scenario: After the change
- **WHEN** the change is done
- **THEN** the old folder is whole and the answer says how much it takes

#### Scenario: Without a checked copy
- **WHEN** deleting the old folder is asked and the copy was not checked, or the change was `use`
- **THEN** it is refused and nothing is removed

#### Scenario: Other files in it
- **WHEN** the old folder holds files of the person's that were not copied
- **THEN** they stay, and the answer names them

### Requirement: Going back is a change to the previous folder

The previous folders SHALL be kept in the choice file, and going back SHALL be offered as a change to them. A server that starts and finds the chosen folder missing SHALL start, say it, refuse runs and downloads, and NOT use the previous folder by itself.

#### Scenario: Back
- **WHEN** the person asks to go back to the previous models folder, which is still whole
- **THEN** it is done as a change with `use` and no copy

### Requirement: Systems without links, and Windows paths

The check SHALL find out by trying whether the system can make symbolic links, and when it cannot SHALL use a directory junction for the models folder where the system has them for a local volume, and the whole-projects layout for the projects folder. A drive letter, a path with spaces and a network path SHALL be accepted when they pass the rest.

#### Scenario: No links
- **WHEN** a models folder is chosen on Windows without the right to make symbolic links
- **THEN** `models/` is a junction to it

### Requirement: While the projects are copied, and until the restart, nothing writes in them

From the moment a change of the projects folder is accepted until the server has restarted with the new folder, every request that writes in a project (edit, upload, delete, rename, import, duplicate, clean) and every background job that writes SHALL be refused or held, saying why; reading SHALL keep working.

#### Scenario: An edit during the copy
- **WHEN** a scene is saved while the projects are being copied
- **THEN** the save is refused with `folders_busy` and the copy is not disturbed

### Requirement: The links are made again at every start from the choice

At every start the server SHALL make the links and folders the choice asks for, and making them again SHALL change nothing, so that a cut between saving the choice and changing the links is healed by the next start.

#### Scenario: Cut between the choice and the links
- **WHEN** the choice names the new folder and the links still lead to the old one
- **THEN** the next start leads them to the new one

### Requirement: Paths that name the old folder are looked for and reported

Before the switch the server SHALL look for the old folder as an absolute path in the files of the projects, in the settings folders and in the database, and SHALL report where; the switch SHALL need that to be accepted and the old folder SHALL NOT be deleted while one remains.

#### Scenario: A manifest names the old folder
- **WHEN** a manifest of a project holds a path into the old folder
- **THEN** the report names the file and the switch needs the references to be accepted

### Requirement: A folder says who uses it

The mark of a folder SHALL list the installs that use it. Deleting a folder that another install uses, or whose list cannot be read or written, SHALL need to be accepted after saying so; two installs that choose the same projects folder SHALL be refused unless accepted, because both would write.

#### Scenario: A models folder shared on a NAS
- **WHEN** the old models folder lists another install
- **THEN** deleting it says that install uses it and does nothing until it is accepted

### Requirement: A command given by hand is a choice

`veritmo service install --models-dir/--media-dir` and the Proxmox script SHALL write the choice, so that the last folder said, by command or by the panel, is the one in use.

#### Scenario: Command after the panel
- **WHEN** the panel chose `/a` and then `service install --models-dir /b` is run
- **THEN** the models folder is `/b`

### Requirement: Going back warns of what was created since

Going back to the previous folder SHALL list what was created after the change and is not in it, and SHALL need that to be accepted.

#### Scenario: A project made after the change
- **WHEN** a project was made after the change and the person goes back
- **THEN** the project is listed as not being in the previous folder before anything is done

### Requirement: Where links cannot be made the projects folder moves whole

When links cannot be made, the projects folder SHALL be changed by moving the projects, whole and as they are, to the new folder, which the server then takes as its projects directory; what the library keeps outside the projects stays where it is, and the answer says which.

#### Scenario: Windows without links
- **WHEN** a projects folder is chosen on a system that cannot make links
- **THEN** the projects are copied whole to it and the server uses it as its projects directory
