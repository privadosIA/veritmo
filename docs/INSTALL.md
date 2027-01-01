# Installation

[← Back to the README](../README.md)

### The desktop app (Windows, macOS and Linux)

On a desktop the easiest way is the **app**: one window, no terminal and no browser tab. From the [releases page](https://github.com/privadosIA/veritmo/releases) take the installer of your system (they are made by `.github/workflows/release-desktop.yml`, next to the archives; they are not signed yet):

| System | Installer | Uninstall |
|---|---|---|
| Windows 10/11 | `Veritmo-<version>-windows-x64-setup.exe` (per user, no administrator; it brings WebView2 if your machine lacks it) | *Settings › Apps › Veritmo*. If Veritmo is open it asks to close it (the app stops what it started in an orderly way and asks you first if something is running), then asks whether to delete your data too |
| macOS (Apple Silicon) | `Veritmo-<version>-macos-arm64.dmg`: drag the app to Applications (*Open Anyway* in *System Settings › Privacy & Security* the first time, as it is not signed) | the app's menu *Veritmo › Uninstall Veritmo…* (dragging the app to the Bin runs no code and leaves the install), and at the end it offers to move itself to the Bin |
| Linux (x86_64) | `veritmo_<version>_amd64.deb`, or `Veritmo-<version>-linux-x64.AppImage` | `sudo apt remove veritmo` takes away what each user installed (their data stays); the AppImage has the app's own *Uninstall Veritmo…* |

The installers hold the app, the `veritmo` program, the dashboard and `components.lock`, **not the engines**: the first time the app opens it shows the same page as `veritmo setup` (it tells you what your machine is, and nothing is downloaded until you confirm), and downloads what you choose from the components release, checking every SHA-256. When it ends, *Open Veritmo* shows the dashboard in that same window. Afterwards the app opens on the dashboard; *Veritmo › Manage installation…* goes back to the page that adds features, removes one or uninstalls.

Closing the window ends everything it started; if a render or an install is running it asks first. A second launch brings the open window to the front. Links to other sites open in your browser, and choosing a folder or saving a report uses your system's dialogs.

The app makes its own icon and entry in your list of apps and **never** the ones of `veritmo setup` (`--for-app`); if the folder holds an install made by an archive, it removes the icons and the entry that one left, so there is one Veritmo, not two. The archive below stays for servers (Proxmox, Docker, SSH), for building the engines yourself and for whoever prefers the terminal; the browser way is the same page.

### Getting the program

`veritmo` is one program, and the repository holds its source, not the program. A person who only wants to use Veritmo needs no Go, no Node and no compiler: from the [releases page](https://github.com/privadosIA/veritmo/releases) take **the archive of their system**, unpack it and, from that folder, run `./veritmo setup` (`.\veritmo.exe setup` in PowerShell). There are two per system:

| Archive | What it is | What it needs |
|---|---|---|
| `veritmo-<version>-windows-x64.zip`, `…-macos-arm64.tar.gz`, `…-linux-x64.tar.gz` | The normal one: the program, the dashboard and **the ready-made engines** (folder `components/`). `veritmo setup` installs the ones you choose from there, with no download of programs. | Nothing. |
| the same with `-build` before the extension | For **building the engines yourself**: the program, the dashboard and the scripts (`scripts/`) that build them, no engines. | A compiler and more: see below. |

Each has a `.sha256` (and the release a `SHA256SUMS`) to check what you downloaded. The archives of Linux and macOS write root as the owner of every file (uid and gid 0, no name): to unpack one by hand, and above all as root, use `tar -xzf <archive> --no-same-owner`, so the files are yours and not a number of somebody else's machine. What `setup` installs is checked too: the manifest that comes in the archive is the one `components.lock` names (it checks its SHA-256), and every engine is checked against the SHA-256 and the size that manifest gives before it is unpacked; one that does not match is not installed. The programs of other projects (ffmpeg, Piper, Chrome for Testing…) are downloaded from their own project, also with their SHA-256 checked. The program is not signed yet, so Windows SmartScreen and macOS Gatekeeper warn the first time (Windows: *More info*, *Run anyway*; macOS 15 and later: try to open it once, then *System Settings › Privacy & Security › Open Anyway*; or `xattr -dr com.apple.quarantine <folder>` if it came over a network. Right click › *Open* no longer works since macOS 15).

#### On a Mac, in one line

On Apple Silicon with macOS 14 or later, in Terminal:

```bash
curl -fsSL https://raw.githubusercontent.com/privadosIA/veritmo/main/scripts/install-macos.sh | sh
```

[The script](../scripts/install-macos.sh) takes the last release, checks its SHA-256, unpacks it into `~/veritmo-program` and opens `veritmo setup`. The program, its icons and its service run from that folder, so it stays; what you make and the models are in the folder setup installs into (`~/Veritmo`). Running it again updates, and the version that was there is kept in `~/veritmo-program.previous`. `VERITMO_DIR` chooses another folder and `VERITMO_VERSION` another release; what follows `sh -s --` goes to `veritmo setup`. HeartMuLa, DiffRhythm2, the sound classifier and 3D need macOS 15. To remove everything, uninstall from setup and then delete the two program folders.

**If you choose to build them yourself**, the page of `veritmo setup` shows a checklist of what that needs on your system (with the official download of each, and what is already on your machine marked) and a *Check again* button to press as you install them. It is the table of [COMPONENTS.md](COMPONENTS.md#build-it-yourself): on Windows [Git for Windows](https://git-scm.com/download/win) (its Git Bash runs the scripts), [CMake](https://cmake.org/download/) and the [Visual Studio Build Tools](https://visualstudio.microsoft.com/downloads/) with the C++ workload; on macOS the Xcode command-line tools (`xcode-select --install`), [CMake](https://cmake.org/download/) and, for demucs, [Homebrew](https://brew.sh)'s `libomp`; on Linux `git`, `cmake` and a C++17 compiler from your distribution; and, for an NVIDIA card, the [CUDA toolkit](https://developer.nvidia.com/cuda-downloads) 12.8 or newer, or the [Vulkan SDK](https://vulkan.lunarg.com/sdk/home) for Vulkan. The same list is in the `LEEME.txt` of the `-build` archive. The page also lists the commands that build what you chose, already adapted to your machine: the `BACKEND` of your card (the scripts build for CUDA when it is not set), and on Windows a note that they run in **Git Bash**, not in PowerShell, with the Vulkan ones going through `scripts/with-msvc.sh`.

**To build the program yourself** (a development version, or a system with no archive) it needs [Go](https://go.dev/dl/) (the version `go.mod` names) and works the same on every system: `go build -o veritmo ./cmd/veritmo` (`veritmo.exe` on Windows), plus a `web/dashboard-full/` next to it if you want the dashboard (`bash scripts/build-dashboard.sh --out dist/bundle` builds it and needs Node; [web/README.md](../web/README.md)). Whoever makes the releases does it with `.github/workflows/release-binaries.yml`.

**The shortest way is `veritmo setup`.** From an unpacked release, run it: it opens a page in your browser that first tells you what your machine is (its
tier, what works and what does not, the memory, the card and the free disk) and **installs nothing until you confirm**. Then you choose native or Docker,
ready-made programs or building them yourself, and which features to install (with their disk size and the licences with conditions), and it downloads
what you chose checking every SHA-256, and ends with `dashboard-full` open in the browser. `veritmo setup --no-browser` prints the address instead (for a
machine reached through SSH, with a tunnel); `--lang es|en` and `--dir <folder>` set the language and the install folder. It needs the components release that
`components.lock` names (a program built from the source without that file shows your machine and the plan but cannot install).

**Models you already have.** On the screen where you choose what to install, *Models you already have on this machine* takes a folder of your own (the files by the names of the catalog, directly in it): what matches the plan by name, size and SHA-256 is not downloaded, it is linked into the install (no extra space on the same disk) or copied, and the page says how much it saves. That folder is only read; tick *Also keep there what is downloaded* if you want the new models added to it (a file of yours is never replaced). Every model of the catalog carries its SHA-256, and a file that does not match it is not taken: that model is downloaded. From the terminal it is still `--models-dir`.

**The essentials first.** Downloading every model takes hours, so the page chooses at first only the essentials (SD 1.5 pictures, the people detector of the age check, the small AnimateDiff video, ACE-Step music and Whisper lyrics, whichever run on your machine). The rest is optional, in closed groups, with its weight and how long it takes at two speeds; add it later whenever you like from the management screen of `veritmo setup` (*Add features*).

**Uninstalling from the system.** On Windows, Veritmo shows in Settings > Apps (an entry in your own user's list, no administrator rights): its *Uninstall* button runs `veritmo setup --uninstall --dir <folder>`, which opens the page on what would be removed (without leaving a console window open) and removes nothing until you confirm; an install made before this existed gets the entry the next time you open `veritmo setup` on its folder, and the entry goes with an uninstall of everything, as do the icons: also the ones an older version made that the install no longer lists (the known names in the known places that open this folder); one you changed or the system would not let go stays and the page lists it. The `veritmo.exe` it points to is the one that made the install: if you delete the folder you unpacked it from, the button stops working (run `veritmo setup` from another copy). On Linux the icon of the applications menu has a right-click action *Uninstall Veritmo*. On macOS the system has no such button: dragging `Veritmo.app` to the Bin removes only the app and leaves the server and the install, so the setup also leaves *Desinstalar Veritmo.app* in your Applications (not on the desktop), which opens the same removal; an install made before that gets it the next time you open `veritmo setup` on its folder.

**Uninstalling from the dashboard.** The server has the API for it (`GET /api/install`, `POST /api/install/uninstall/plan` and `POST /api/install/uninstall`, see `docs/http-api.md`): what is installed in programs and libraries, models and your data; a plan that says what would go, what frees and what stays; and the removal in three ways: everything, only the models (programs, libraries and your data stay) or a chosen set. Your data is never removed unless you remove everything, tick it and type the word. A removal that touches programs stops the server and a helper finishes it; what it did is in `last-uninstall.json` in the `veritmo` folder of your configuration folder.

### When your machine changes

**You do not have to install again.** Your models and your projects stay as they are. What can change is which programs Veritmo uses. Find your case:

1. **Another NVIDIA card, on a machine that already had one.** Veritmo sees it by itself the next time it starts, as long as the NVIDIA driver knows the card (`nvidia-smi` lists it). Every job goes to the card with the most free memory, and a project with several videos shares them between the cards. Restart Veritmo, or the computer. Read from the code; the two-card runs were made on a machine with two cards, but plugging one into a machine with Veritmo already installed was not tried.
2. **The first card on a machine that ran on the CPU, or a card of another brand.** Veritmo sees the card, but it does not change the programs you have: they are the CPU ones. Do this:
   - Open the page of the install (`veritmo setup --dir <the install folder>`, or `http://<address>:4666/setup/` on a running server). Under *Now fits, and did not before* it lists the features that fit now and are not installed. Tick them and install.
   - The engines that were already installed (`sd`, the music engine) keep their CPU build, and the page shows the device as locked. Press *Remove* next to each one and add the features again: the page then picks the card's build. If you had chosen *CPU only*, choose *Automatic* when it asks.
   - A card of another brand on Linux (AMD, Intel) is not supported and not tried: see [Cards that are not NVIDIA](#cards-that-are-not-nvidia).
   - Read from the code; not tried on a real machine.
3. **Proxmox.** The container only sees the cards it was given. On the host: `bash veritmo-lxc.sh --update-gpu --id N --gpu all` gives it every card it can have, and restarts it. If the card belongs to a virtual machine, use `--share-gpu-with-vm VMID` instead. Details in [Proxmox](PROXMOX.md#the-graphics-cards). The script was tried on a simulated Proxmox; the card by turns was tried on a real one.
4. **Docker.** In `compose.yaml` the server asks for every NVIDIA card (`count: all`): there is nothing to change for it. The music containers (HeartMuLa, DiffRhythm2) and the 3D one each take **one** card, by its number (`HEARTMULA_GPU`, `DIFFRHYTHM2_GPU`, `MODEL3D_GPU` in `.env`, 0 by default). With two cards you can give each its own. The numbers are the ones of `nvidia-smi`, and a new card can change them. Recreate the containers so they see the new card: `docker compose up -d --force-recreate`. Only NVIDIA, with the NVIDIA container toolkit. Not tried: changing cards with the stack in place.
5. **A card is removed**, above all the one you chose when you installed.
   - If you had two, Veritmo goes on with the other one. You do nothing.
   - If it was the only one, Veritmo starts as a machine without a card, and says so in the environment. The programs built for that card (the CUDA ones, and the PyTorch music services, which have no CPU path) need it and will not work without it. Put the card back, or open the page of the install, remove those programs and add them again: it picks the CPU builds.
   - If you had chosen *CPU only*, nothing changes. If you had chosen *Vulkan on that card*, it is the same as above.
   - Proxmox: `bash veritmo-lxc.sh --update-gpu --id N` takes the cards that are not there any more out of the container, and says so. The container starts even if a device is missing.
   - Docker: a container tied to a number that no longer exists may not start. Change `HEARTMULA_GPU` (and the others) to a number that exists.
   - Read from the code; what the CUDA programs show without their card was not tried.
6. **Two cards working at once** need about 20 GB of free RAM. With less, the videos go one at a time. The exact figure depends on the video model: the run says in its warning how much RAM would be needed. In a Proxmox container: `pct set N --memory 20480`.
7. **The list *Now fits, and did not before*** is on the management screen. The install keeps what each feature was worth on your machine at that moment (yes, tight, no…). Every time the screen opens it evaluates the machine again and lists what fits now, was not available then and is not installed. The screen to add features marks each one as *installed* or *new for your machine*. An install made before this was kept has nothing to compare with and lists nothing.

**Leaving the page.** Every screen has **Exit** at the top: it ends `veritmo setup` (the terminal gets its prompt back, and a console window that Windows opened for it goes with it) and the page says you can close the tab. Closing the tab ends it as well, about a minute later, unless an install or the tests are running; with `--no-browser` and no page opened yet it waits five minutes. While an install runs, Exit asks first (see below).

**Seeing and cancelling an install.** An install can be cancelled from any screen of the page (the install screen has **Cancel install**, and every other screen shows a banner while one runs). It opens a dialog with two ways to stop: **Stop and keep what was downloaded** (installing again goes on from there) or **Stop and remove what this install added** (only what this run put in place goes: what an earlier install left and your data stay). Either way the setup ends. From a terminal `veritmo setup --cancel` stops the install and leaves the page open. A page opened while an install runs (another tab, a reload) opens on it. A running install leaves a note in your configuration folder, so from a terminal `veritmo setup --status` lists the installs that run (with `--dir <folder>`, only that one), `veritmo setup --cancel` stops them, and `veritmo setup` on a folder where one runs prints its page instead of starting another. Only one install runs at a time in each folder.

**Where it goes.** The screen where you choose the features also asks **where to install**: the disks of your machine with their free space, a box for the folder and, when your system has a dialog for it, **Pick a folder…**. The folder is checked as you type, without writing anything: it tells you if it does not fit (and how much is missing), if you cannot write there, if it is your home folder or one of your everyday folders (Documents, Desktop…), a system folder, a folder synced with a cloud, or one that already holds other things. If you pick a folder that holds things, Veritmo goes in a `Veritmo` folder inside it. `--dir <folder>` still sets the folder the page starts with.

**How to open it afterwards: the icon.** A native install leaves a **Veritmo icon** (with the Veritmo logo) on the desktop and in the applications: `Veritmo.app` on
macOS (on the desktop and in `~/Applications`), a `Veritmo` shortcut on Windows (desktop and Start menu) and a `veritmo.desktop` on Linux (desktop and applications
menu). One click opens Veritmo in the browser, starting the server first when it is not running; it is `veritmo open --dir <install folder>` underneath
(`--no-browser` prints the address). If you installed before the icon existed, the management screen of `veritmo setup` (run it again with the same `--dir`)
makes it with *Open Veritmo* or *Make the icon*. **Uninstalling removes it**; one you replaced with your own file stays. It is made without administrator rights.

**Only the server.** On the page, *Server only* installs the program, the engines and the models you tick and leaves the dashboard out: the server of that install does not serve one (it starts with `serve --no-web`, even if the release has a dashboard next to the program) and the install ends on the address of the server and its management page (`/setup/`), which is also what `veritmo open` and the icons open. A release that carries no dashboard offers it already ticked and says why. The management screen says the install is server only and, when the release has a dashboard, offers *Add the dashboard*. `GET /api/environment` says it in `install.server_only`. Docker installs are not affected.

**On a server with no screen.** The page is not required: `veritmo setup --unattended` installs the essential package (or `--features all`, or the ids you list, with `--backend` and `--dir`, and `--server-only` to leave the dashboard out and finish on the API address, `/api/openapi.json` and the management page), refuses before downloading anything that does not fit or whose licence you did not accept (`--accept-licence stability-community`), prints the tier and what it installed and exits 0 when done, 1 when it stopped (run it again and it goes on from there) and 2 when it cannot be done as asked. `veritmo service install` then runs the server at boot as a systemd service, with its address and token in a file only the service reads (`--addr 0.0.0.0:4666 --generate-token` for a machine you reach from another one; off loopback it refuses to start without a token). **On Proxmox**, `scripts/proxmox/veritmo-lxc.sh` does all of this in a container with one command: [PROXMOX.md](PROXMOX.md).

**Light installs, heavy things outside.** The models are most of the weight, and what Veritmo generates (videos, music, pictures) grows with use: on a machine with a small disk, or a container, keep both in folders that are not the install's. `--share-models DIR` makes `models/` of the install a link to `DIR` before anything is downloaded (the room for the models is measured there, and only the programs in the install folder), so nothing is copied and several installs can use the same models; an uninstall leaves them where they are, because others may need them. `veritmo service install --media-dir DIR --models-dir DIR2` keeps what is generated in `DIR` and the models in `DIR2`: the server, when it starts, makes the folders of the install that are still empty (`models/`, `voices/`, the kits, the 3D models, the motion blocks, the cloned voices and the reference libraries) links into them. Both folders must be writable by the user that runs Veritmo: they are mounts you arranged.

**The page stays available**: `veritmo serve` also serves it at `http://<host>:4666/setup/`, behind the same access token (open it as `/setup/?t=<token>`), so that an install made this way is managed from another computer: add features, see the tier, run the tests of speed. `veritmo serve` prints that address ready to open (with the token, and with the address of the machine on the network when it listens on every interface, or the first `--allowed-host`). Removing the install that serves the page stops the server: the page says so before you confirm, waits for the helper that removes it and shows *Done* when it ends (taking out only models does not stop it). Exit on this page closes the tab; the server goes on.

If you install into a folder that already has things in it, what was there before stays yours: the setup writes down those names at the first install, and uninstalling (even "with my data") never offers them for deletion. Only what Veritmo made is removed. A link in the folder (a `media` that points to another disk) is unlinked, never emptied.

If you prefer the terminal, or the machine is a Linux one the page does not suit: this guide takes a Linux machine from nothing to a working `veritmo serve`. The installer is `scripts/install.sh`, `scripts/install.sh`: it looks at what the machine has, tells you what is missing and, only if you say so, installs it. The rest of the page explains every piece it deals with, so you can also do it by hand, on a distribution it does not know, or understand what it asks.

## Choosing where the engines run (optional)

`veritmo setup` does what it always did unless you choose: the engines of the first graphic card with its own backend (NVIDIA CUDA, AMD and Intel Vulkan, Apple Metal), or the CPU when the machine has no card. Above the list of features the page has a **choice of device**, made from your machine. It is not a choice of card: the engines pick their own when they run and nothing can send them to another, so with several cards you leave one out by not giving it to Veritmo (which cards a container gets, say). The options:

- **Automatic**: that, and the default.
- **Vulkan on that card**: offered when the card is not Apple's, Vulkan is not already its own backend and the machine has a Vulkan loader (marked *experimental*: no card has measured it yet).
- **CPU only**: the view of a machine without a card, even if you have one. It is what to choose when the card is shared with other programs (a model in Ollama, say) or you prefer to leave it free.

Next to each option the page says what the programs of that option weigh for the features you ticked (the CUDA archives of `sd` and of the music engine are about 600 MB each, the CPU and Vulkan ones a few tens of MB), and the feature lines say which backend they use and why when it is not the one you chose. An engine that has no build for the choice **falls back** to the card's own backend and says so (the PyTorch music services keep CUDA when you choose Vulkan), and with *CPU only* a feature whose engine has no CPU build is shown as not available and is not ticked; the ones that are impractical on the CPU keep the warning they have on any machine without a card. The same verdicts are `veritmo machine --device cpu`. The choice is also what the commands of *Build them myself* use (`BACKEND=…`).

Things to know:

- **macOS has no CPU archive of `sd` or of the music engine** (the components release builds them with Metal only), so *CPU only* on a Mac says there is no archive; build them with `BACKEND=cpu` if you want them.
- **The choice is recorded** in the install (`install-record.json`), shown in the management screen and used by `veritmo machine` and `GET /api/machine` when you do not ask for a device, so the dashboard does not announce CUDA verdicts for a CPU install.
- **It cannot be changed once engines are installed**: the variants of an engine unpack to the same files. The management screen shows the device locked; to use another one, remove the engines and add them again.
- **What `veritmo serve` does with it**: `sd` and the music engine run where the installed program runs; on a machine with one card the server does not pin a card or check its memory; the PyTorch services (HeartMuLa, DiffRhythm2, LION-CLAP) always need a card with free memory and have no CPU path.

Under the features the page also lists **every program and library it will download**, apart from the models: its weight, whether it is Veritmo's own build or another project's program, the host it comes from and the start of the SHA-256 it is checked against, with what comes in the archive of the release marked as such and counted as no download.

## Where to keep the models and what you make

`/setup/` (and `veritmo setup --unattended`) has one section, *Where to keep things*: the folder of the models and the one of what Veritmo makes, with the free space of each disk and the same checks the panel makes (absolute, not the root or a system folder, writable, with room, a network folder that is off is not taken for an empty one). It also holds *Models I already have*: use that folder as it is (`--share-models`), or copy from it. `--media-dir DIR` sets the projects; `--accept-folder-warning CODE` accepts a warning. What you choose is the install's choice from then on (next to the database): it beats flags, `/etc/veritmo/env` and the Proxmox script, which can still give the first value (`service install --models-dir/--media-dir` writes it). To change it later: the Settings card, or `veritmo folders` ([CLI](CLI.md#where-the-models-and-what-you-make-are-kept)). In a container only the folders it sees count: the check gives the `pct set N -mpX …` line or the compose volume that makes one visible.

## Installing the models without downloading them again (optional)

The models are about 45 GB, and downloading them on every machine (or on every test install) is slow. `veritmo setup` can take them from your own network
instead, and falls back to the original address for anything that is not there. Two independent options, which work well together:

- **A server of yours** (`--models-mirror`): any web server that has the model files at `<address>/<file name>` (a NAS, a Gitea package registry, `python3 -m
  http.server`…). Each file is asked there first; if the server does not have it, does not answer, or has a file of another size, it is downloaded from its own address.
- **A folder on this machine** (`--models-dir`): the files by name. What is in it is linked into the install (no copy and no extra space on the same disk;
  a copy on another disk) and what the setup downloads is kept in it for the next install.

Both check the size of a file (and its SHA-256 when the catalog has one) before using it. The same can be set with environment variables, which is better for
the token (a command line can be seen by other programs). Replace the placeholders with your own values; if your server needs a token to read, give it as
`VERITMO_MODELS_MIRROR_TOKEN`: it is sent to that server and to no other address, and it is never written anywhere.

**macOS and Linux** (Terminal):

```bash
export VERITMO_MODELS_MIRROR="http://<your-server>/<path-to-the-models>"      # optional
export VERITMO_MODELS_MIRROR_TOKEN="<read-only token>"                        # only if the server asks for one
export VERITMO_MODELS_DIR="$HOME/veritmo-models"                              # optional: a local folder that keeps them
./veritmo setup
```

**Windows, PowerShell:**

```powershell
$env:VERITMO_MODELS_MIRROR = "http://<your-server>/<path-to-the-models>"
$env:VERITMO_MODELS_MIRROR_TOKEN = "<read-only token>"
$env:VERITMO_MODELS_DIR = "$env:USERPROFILE\veritmo-models"
.\veritmo.exe setup
```

**Windows, Command Prompt (`cmd`):**

```bat
set VERITMO_MODELS_MIRROR=http://<your-server>/<path-to-the-models>
set VERITMO_MODELS_MIRROR_TOKEN=<read-only token>
set VERITMO_MODELS_DIR=%USERPROFILE%\veritmo-models
veritmo.exe setup
```

Notes: the variables last for that terminal window only. The two flags are `--models-mirror`, `--models-mirror-token` and `--models-dir` if you prefer them. On
Windows the link needs the folder and the install on the same NTFS disk; on another disk it copies. A mirror on another machine of your network needs that
machine to be reachable (and, on Windows, the firewall not to block the connection). The page of `veritmo setup` does not mention any of this: it is for
people who install more than once. To put the files in a Gitea package registry: `curl -H "Authorization: token <token>" -T <file>
http://<gitea>/api/packages/<owner>/generic/models/1/<file>` for each one (Gitea's proxy may cut uploads that take over a minute: upload to Gitea's own port).

## What you need

- **Linux on x86_64**, the system this guide is tested on. The Go program also builds for Windows 10/11 x64 and macOS on Apple Silicon (see [Other platforms](#other-platforms-windows-and-macos) for what is checked on each). The development machine runs CachyOS (Arch family); the installer is tested against Arch, Debian 12, Ubuntu 24.04 and Fedora 41 containers.
- **An NVIDIA GPU with recent drivers** for rendering images and video and for the music engine. Without one the pipeline's other parts work, but `sd` can only be built for the CPU, which is very slow (see [NVIDIA driver and CUDA](#nvidia-driver-and-cuda)).
- **Enough memory and disk.** The development machine has 30 GB of RAM, which is comfortable for the large models: a model is copied to RAM as well as to VRAM while it loads, and the large video set needs about 21 GB. `./serve.sh` caps the server and everything it launches at 85% of the RAM (`MEM_MAX`; see [Machines with 32 GB of RAM](#machines-with-32-gb-of-ram)). Count about 3 GB of disk for the tools, plus the models you choose (see [Models](#models)): from 4 GB for a single Stable Diffusion checkpoint up to 50 GB or more for the large video and music sets. The projects themselves (scenes, sources, cache and results) can live on another, bigger disk: `MEDIA_DIR=/big/disk/media ./serve.sh` keeps them there (or write the path once in `~/.config/veritmo/media-dir`), and `MEDIA_DIR=off` keeps them in `projects/` (see [SERVER.md](SERVER.md)). The models can be moved the same way with `MODELS_DIR` and `veritmo models migrate` (see [SERVER.md](SERVER.md)).
- **Network access** to GitHub, Hugging Face and your distribution's package mirrors while installing. Nothing is downloaded at run time except the models you ask for.

## What runs with how much video memory

Pick your card's column. The figures are the peak video memory of each engine: the `vram_mb` of its entry in the model catalog (which the planner uses to
decide what fits) and the runs recorded in the guides, on a 12 GB RTX 4070 and a 16 GB RTX 5060 Ti. A desktop session takes about 0.4 GB of the card.

- **yes**: the figure is under the card's memory. **tight**: it fits, with less than 1 GB to spare (close other programs that use the card).
- **no**: the figure is above the card's memory. **at low resolution**: it does not fit at the normal size but does at the lower resolution the planner picks. **not measured**: nobody has run it, and there is no figure.
- The columns **8 GB** to **24 GB** are NVIDIA cards (CUDA). **Vulkan** columns are AMD or Intel cards; **Apple** columns are Apple Silicon (the GPU takes 75 % of the unified memory, an estimate); **CPU** is a machine with no card. Where an engine has no backend for the card, the cell says what it does on the CPU (**CPU: slow** ends in tens of minutes or more, **CPU: impractical** takes hours per result) or **no** when the engine cannot run there at all.
- Vulkan and Metal are **experimental** until a card has run them: the table lists a backend only when this repository builds or runs the engine with it (see `internal/capability/table.json`; `sd` and the music engine have CUDA, Vulkan, Metal and CPU builds, which the components release publishes, and the Vulkan ones are `not-measured` until a card has run them). The CPU classes are estimates.
- The **24 GB** column is worked out from the figures: no 24 GB card has run these engines. The 12 and 16 GB columns are measured. The **8 GB** column is measured for two rows only, on an RTX 5060 with 8 GB: Stable Diffusion 1.5 (4685 MB of video memory, 2897 MB in the low-memory mode) and ACE-Step with its 8 GB package (5488 MB); the other rows of that column are still worked out ([the reports](DEVELOPMENT.md#the-benchmark-of-veritmo-setup-small-on-the-install-that-is-there) are in `benchmarks/`).
- This table is generated from `internal/capability/table.json` (`veritmo machine --table-markdown`); `bash scripts/check-capability-table.sh` fails when it differs. To see what **your** machine can do, run `veritmo machine`.
- RAM matters too: a model is copied to RAM as well as to VRAM while it loads. The RAM column says what the heavy ones need (32 GB is enough for everything here, with the
  memory cap described under [Troubleshooting](#troubleshooting)).

<!-- capability-table:begin -->
| What | Peak VRAM | 8 GB | 12 GB | 16 GB | 24 GB | Vulkan 8 GB | Vulkan 16 GB | Apple 16 GB | Apple 24 GB | CPU | Needs RAM |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Pictures: Stable Diffusion 1.5 | 4.6 GB; 2.8 GB in the low-memory mode (both measured on an RTX 5060 8 GB) | yes | yes | yes | yes | experimental | experimental | yes | yes | CPU: slow |  |
| Pictures: SD-Turbo | not measured | not measured | not measured | not measured | not measured | not measured | not measured | not measured | not measured | CPU: slow |  |
| Pictures: SDXL, Juggernaut XL, Pony | 10 GB | no | yes | yes | yes | no | experimental | yes | yes | CPU: slow |  |
| Pictures: Krea 2 Turbo (Q4) | 14 GB | no | no | yes | yes | no | experimental | no | yes | CPU: slow |  |
| Age check of what you upload: people detector | no video memory | yes | yes | yes | yes | yes | yes | yes | yes | yes |  |
| Retouch: FLUX.1 Kontext (Q4) | 8 GB | no | yes | yes | yes | no | experimental | yes | yes | CPU: slow | 16 GB |
| Retouch: Qwen-Image-Edit (Q4) | 11.5 GB | no | tight | yes | yes | no | experimental | no | yes | CPU: slow | 24 GB |
| Retouch: Ideogram 4.6 (Q4, several references) | 12 GB; measured peak of 10 GB; 12 GB is asked for: the peak leaves a smaller card no headroom, so it is not offered below that | no | no | yes | yes | no | no | no | no | no | 8 GB |
| Retouch: Ideogram 4.6 (Q8, several references) | 12 GB; 14.1 GB on the RTX 5060 Ti | no | no | yes | yes | no | no | no | no | no | 12 GB |
| Video: Wan 2.2 5B (Q4) | 6 GB | yes | yes | yes | yes | experimental | experimental | yes | yes | CPU: impractical |  |
| Video: Wan 2.2 5B (Q8) | not measured | not measured | not measured | not measured | not measured | not measured | not measured | not measured | not measured | CPU: impractical |  |
| Video: Wan 2.2 A14B (Q4) | 11 GB | no | tight | yes | yes | no | experimental | no | yes | CPU: impractical | 21 GB |
| Video: MiniMax H3 (Q4) | 14 GB; 11.2 GB at 768x416 | no | at low resolution | yes | yes | no | experimental | at low resolution | yes | CPU: impractical | 24 GB |
| Video: LTX 2.3 (Q4, with sound) | 11.5 GB; 11.1 GB measured | no | tight | yes | yes | no | experimental | no | yes | CPU: impractical | 24 GB |
| Video: AnimateDiff v3 | 6 GB; 5.6 GB measured | yes | yes | yes | yes | experimental | experimental | yes | yes | CPU: impractical |  |
| Video: motion control (Wan VACE-Fun 14B) | 11.25 GB; 5 s on 16 GB (14.5 GB measured); 2 s on 12 GB | no | tight | yes | yes | no | no | no | no | no | 24 GB |
| Video: motion control on small cards (Wan VACE 1.3B, comes out worse) | 6 GB | yes | yes | yes | yes | experimental | experimental | yes | yes | CPU: impractical |  |
| Video: upscale and frame rate (Real-ESRGAN, RIFE) | not measured | not measured | not measured | not measured | not measured | not measured | not measured | no | no | no |  |
| Video: narration (Piper) | no video memory | yes | yes | yes | yes | yes | yes | yes | yes | yes |  |
| Music: ACE-Step 1.5 | 9 GB; 8.4 GB measured | no | yes | yes | yes | no | experimental | yes | yes | not measured |  |
| Music: ACE Music V1 Flash | 8.1 GB; 8.3 GB measured (Q8, a 90 s song) | no | yes | yes | yes | no | experimental | yes | yes | not measured | 2.2 GB |
| Music: YuE2-3B | 4.9 GB; 5.0 GB measured (Q8, with score) | yes | yes | yes | yes | experimental | experimental | yes | yes | not measured | 1.8 GB |
| Music and sounds: Stable Audio 3 small | 1.7 GB; 1.7 GB measured (Q8, 30 s) | yes | yes | yes | yes | experimental | experimental | yes | yes | not measured | 0.9 GB |
| Music: HeartMuLa 3B | 8 GB | no | yes | yes | yes | not measured | not measured | not measured | not measured | not measured |  |
| Music: DiffRhythm2 | 5.6 GB | yes | yes | yes | yes | not measured | not measured | not measured | not measured | not measured |  |
| 3D models: TripoSR | 6 GB | yes | yes | yes | yes | not measured | not measured | not measured | not measured | not measured |  |
| 3D models: Stable Fast 3D | 7.5 GB | tight | yes | yes | yes | not measured | not measured | not measured | not measured | not measured | 4 GB |
| 3D scenes (Blender) | not measured | not measured | not measured | not measured | not measured | CPU: slow | CPU: slow | CPU: slow | CPU: slow | CPU: slow |  |
| Motion graphics (Chrome) | no video memory | yes | yes | yes | yes | yes | yes | yes | yes | yes |  |
| Written gestures of the figure (Kimodo) | 4.8 GB; 4.7 GB measured (Q8 encoder a few layers at a time); with the encoder on the processor, 1.2 GB and slower | yes | yes | yes | yes | yes | yes | not measured | not measured | not measured | 0.5 GB |
| Lyrics: Whisper, song recognition | on the CPU by default | yes | yes | yes | yes | yes | yes | yes | yes | yes |  |
| Lyrics: voice separation (demucs) | no video memory | yes | yes | yes | yes | yes | yes | yes | yes | yes |  |
| Bring in a video or a song from an address (yt-dlp) | no video memory | yes | yes | yes | yes | yes | yes | yes | yes | yes |  |
<!-- capability-table:end -->

On a 12 GB card the planner picks the settings that fit (a lower resolution for H3, the 5B set rather than the A14B for video), and the easy mode limits every
level to what the card holds; with several cards each engine uses the one a run gives it. If Ollama is on the same card it keeps a model resident for a while (see
[the note below](#requirements-reference)) and takes memory from the render.

## Other platforms (Windows and macOS)

The Go program (no CGO) is ported to three systems: Linux x86_64, Windows 10/11 x64 and macOS on Apple Silicon. What has been run on each:

| Where | State |
|---|---|
| Linux x86_64 with an NVIDIA GPU | Supported and tested; the rest of this guide |
| macOS on Apple Silicon | `go test ./...` passes on a Mac (tests that need Blender, Stable Diffusion or ffmpeg's `drawtext` are skipped there). The engines are built with Metal by the [components release](COMPONENTS.md). Run end to end by the owner (2026-12-07): `veritmo setup`, `veritmo serve`, a picture and a render |
| Windows 10/11 x64 with an NVIDIA GPU | `go test ./...` passes on a Windows 11 machine (3642 passed, 0 failed; 645 skipped, mostly because that machine has no ffmpeg or Chrome, and the tests that write a shell script as a fake program). The engines are built with CUDA by the [components release](COMPONENTS.md) (trial 9/9). Run end to end by the owner (2026-12-07): `veritmo setup`, `veritmo serve`, a picture and a render |
| Windows or macOS with Docker | The [Compose stack](#with-docker-compose) is the same as on Linux; Docker Desktop with the NVIDIA Container Toolkit is untested |
| macOS on Intel | Not supported (no Metal build in practice) |
| Linux with an AMD or Intel card | Not supported and not tried: `sd` and `acestep` would use Vulkan (`sd` also ROCm), HeartMuLa and DiffRhythm2 the ROCm wheel of PyTorch in the Docker containers, and the .NET services have no ROCm build. See [Cards that are not NVIDIA](#cards-that-are-not-nvidia) |
| Any system, only the dashboard | Works today: open the dashboard (or the phone app) in a browser against a server running elsewhere |

Without an NVIDIA GPU everything that does not render still works (the editor, the import, narration and the recognition services on the CPU); see [NVIDIA driver and CUDA](#nvidia-driver-and-cuda).

If you try one of these, please report what worked and what did not (the installer's `--check` output helps).

### `veritmo setup` on each system: what has been run

| Piece | macOS (Apple Silicon) | Windows 10/11 | Linux |
|---|---|---|---|
| Plan, install, resume, uninstall | Run end to end on an M4 (7 models, about 46 GB, then uninstall) | Run end to end (2026-12-07) | Run end to end (2026-12-07) |
| Choose where to install (disks, live check) | Run; the disks come from `/Volumes` | Run (drive letters) | Run (disks from `/proc/mounts`) |
| "Pick a folder…" dialog | Run (`osascript`) | Run (`FolderBrowserDialog`) | Run (`zenity` or `kdialog`; without one the box is typed by hand) |
| The icon and its removal on uninstall | The `Veritmo.app` is made and removed, and *Desinstalar Veritmo.app* opens the removal | Run: the `.lnk` on the desktop and in the Start menu, and *Veritmo* in Settings > Apps with its Uninstall button | Run: the `veritmo.desktop` and its *Uninstall Veritmo* action |
| Models from a mirror or a local folder | Tested (unit tests, hard links) | **To try**: links need the same NTFS disk | **To try** |
| The benchmark of the page (picture, clip, song; engine per test, run and cancel per test, export) | Run on an M4 with Stable Diffusion 1.5; the reference report is in `benchmarks/` | **To try** | Run on three NVIDIA cards (RTX 5060 8 GB, RTX 4070 12 GB, RTX 5060 Ti 16 GB), with the little-video-memory picture too; the reports are in `benchmarks/` |
| Comparing machines | The report is one JSON file per run (`reports/veritmo-benchmark-<system>-<arch>-<date>.json` in the install folder, no paths or user name in it). It stays there: nothing is uploaded. If you want your machine in the comparison, attach that file to an issue of the project (it is plain JSON, read it first). A maintainer adds the reports to `benchmarks/` of the repository and a line to the table in [DEVELOPMENT.md](DEVELOPMENT.md#benchmark-comparing-machines) | Same | Same |
| Manage an existing install (open, add features, remove one item, uninstall all) | Run on the M4 | Run | Run |
| The time estimate in the plan and the "where is everything" panel | Written and tested in a browser (headless); **to see** with your own eyes | **To try** | **To try** |
| Uninstall never deletes what was in the folder before, nor follows a link out of it | Tested on the Mac | Tested by running an uninstall (the link test needs permission on Windows and skips without it) | Tested by running an uninstall |
| Chrome does not ask for a password | The flag is in place (`--use-mock-keychain`); **to confirm** when a clip is rendered | Not applicable | Not applicable |

"To try" means the code is written and compiled for that system but nobody has run it there. Installing, resuming, choosing the folder, the icon and uninstalling were run by hand on the three systems on 2026-12-07. If something does not work, the installer's log (`veritmo.log` in the install folder) and the page's *Where is everything* panel are the first places to look.

### macOS on Apple Silicon: what was tried

Tried on 2026-11-20 on a Mac mini M4 with 16 GB of unified memory, building by hand in a scratch folder (nothing installed, no change to this repository):

| Step | Result |
|---|---|
| `go build ./cmd/veritmo` (Go 1.27, darwin/arm64) | Builds unchanged, 4 s |
| `sd` at the pinned commit (`SD_REF`, `7867f6d`) with `cmake -B build -DSD_METAL=ON -DCMAKE_BUILD_TYPE=Release` | Builds first time, 40 s. Needs only `git`, `cmake` and a compiler |
| One 512x512 image with SD-Turbo (`sd-cli -m sd_turbo.safetensors --steps 4 --cfg-scale 1.0`) | Correct picture in 8.7 s on the GPU (Metal). The checkpoint file is 5.2 GB (fp32) |

**Not tried:** `veritmo serve` with that `sd` plugged in, SDXL at normal size, the video models (Wan, MiniMax H3, LTX 2.3), `acestep`, the music services, Blender and Real-ESRGAN/RIFE. The video set needs about 21 GB of RAM (see above) and the Apple GPU shares its memory with the system, so 16 GB is tight for it; a Mac with more memory removes that limit but not the others (a slower GPU than an NVIDIA card, engines measured only with CUDA). A sensible split is the Mac for the server, the dashboard and the image mode, and the heavy video and music work on a Linux machine with an NVIDIA card.

### Cards that are not NVIDIA

There are two families of engines, and they do not share a backend:

- **ggml engines** (`sd`, `acestep`): besides CUDA and Metal, ggml has a Vulkan backend (`-DSD_VULKAN=ON` for `sd`; the `acestep.cpp` README lists Vulkan too), and `sd` also has ROCm and SYCL ones. `scripts/build-sd.sh` builds only with CUDA and needs `nvcc`, so another backend means changing that flag. Not tried here. Real-ESRGAN and RIFE already run on Vulkan (see [Video upscalers](#video-upscalers-real-esrgan-and-rife)).
- **PyTorch engines** (HeartMuLa and DiffRhythm2, as the Docker containers of `docker/` and as the .NET services, which use TorchSharp, that is libtorch): PyTorch has no useful Vulkan backend for these models. The containers install the `cu128` wheels and need the NVIDIA container runtime; with an AMD card they would need the ROCm wheel of PyTorch and `/dev/kfd` and `/dev/dri` passed to the container (not tried). The .NET services have `TorchBackend` `cpu`, `cuda-windows` or `cuda-linux` and no ROCm option: TorchSharp has no ROCm package, and its issue [#1125](https://github.com/dotnet/TorchSharp/issues/1125) was closed as not planned. It would mean building LibTorchSharp against a ROCm libtorch of the same version as TorchSharp 0.107; nobody has done it here.

## The installer

```bash
bash scripts/install.sh --check     # report only: what is ok, old or missing. Exits 1 if a required piece is missing
bash scripts/install.sh --dry-run   # the report and the plan (every command it would run); runs nothing
bash scripts/install.sh             # asks about each missing piece: [y/N/a(ll)/q]
bash scripts/install.sh --yes       # installs everything it can without asking
bash scripts/install.sh --yes --only piper,ytdlp   # only these components
bash scripts/install.sh --yes --no-models          # leave the large model downloads for later
bash scripts/install.sh --yes --cpu-sd             # on a machine without an NVIDIA GPU: build sd for the CPU
```

The report starts with **What this machine can do**: when `bin/veritmo` is built, the installer shows what `veritmo machine` says (your RAM, CPU and cards, and `yes`, `tight`, `no`, `experimental` or a CPU verdict for every feature, as in the table [above](#what-runs-with-how-much-video-memory)). It only informs: nothing is refused or left out because of a `no`, and the exit status of `--check` depends only on the required components. When there is no usable card, or some features fall back to the CPU, it adds a line in Spanish and English: almost everything can run on the CPU if you have plenty of time, and diffusion video takes hours per clip. `--cpu-sd` works as before.

| Option | Meaning |
|---|---|
| `--check` | Prints the report and exits `0` when every required component is `ok`, `1` otherwise. Changes nothing. |
| `--dry-run` | Prints the report and the plan. Runs nothing. |
| `--yes`, `-y` | Installs every installable missing component, printing each command before it runs. |
| `--only a,b` | Acts only on the named components: `git cmake cc make curl ffmpeg go cuda sd piper voice acestep ytdlp gsap hflibs hfblocks node hfruntime upscalers model veritmo ollama`, or the groups `server` (`git cmake cc make curl ffmpeg go veritmo`: the program alone, no engine, service, model, browser or Node), `system` and `models`. In a terminal, with no `--only` and no `--yes`, the first question of the installer offers *server* too. |
| `--no-models` | Skips the image model download and lists it as pending. (`piper` brings its default voice, a few MB, with it.) |
| `--cpu-sd` | Builds `sd` without CUDA when there is no NVIDIA GPU. Without it, `--yes` does not build `sd` on such a machine. |

How it behaves:

1. **It reports first.** The distribution and package manager, the architecture, memory and free disk, each NVIDIA GPU with its compute capability, the `nvcc` version, and every component as `[ok]` (with its version), `[old]`, `[missing]` or `[n/a]`, marked required or optional, with the section of this guide that explains it. Nothing is changed before the report.
2. **It asks, unless you tell it not to.** For each missing piece it shows the exact command and waits for `y` (yes), `n` (no, the default), `a` (yes to the rest) or `q` (quit). Without a terminal and without `--yes`, `--check` or `--dry-run` it refuses instead of guessing.
3. **System packages go through your package manager** (`pacman`, `apt` or `dnf`), with `sudo` unless you run it as root. The command is printed first. If `sudo` would need a password and there is no terminal, it stops and prints the command for you to run.
4. **The project's own pieces use the scripts in `scripts/`**, the same ones you would run by hand: `build-sd.sh`, `build-acestep.sh`, `get-piper.sh`, `get-ytdlp.sh` and `get-models.sh`; it also builds `bin/veritmo`.
5. **Go and CUDA are checked before they are installed.** A distribution package whose version is too old for the project is not installed: the installer says what version it would get and where to download a proper one.
6. **It is safe to re-run.** Every check looks at the real thing (the binary runs, the file exists), so after an interruption the next run just sees what is still missing. Commands and their output are appended to `~/.cache/veritmo/install.log`. It writes only inside the project directory, that log directory and what your package manager manages, and never removes anything outside the repository.

When it finishes, create the database with `bin/veritmo data migrate` (the server keeps its state in one, and refuses to start while migrations are pending; see [DATA_STORE.md](DATA_STORE.md#who-migrates-the-deployment-workflow-never-the-server)) and start the server with `./serve.sh` (see [SERVER.md](SERVER.md)).

## Components

| Component | | Needed for | Version | Section |
|---|---|---|---|---|
| git, cmake, a C/C++ compiler, make, curl | required | building `sd` and the music engine, downloading | cmake >= 3.18 | [System tools](#system-tools) |
| ffmpeg + ffprobe | required | timing and assembling the video; the music export | with `libx264` | [ffmpeg](#ffmpeg) |
| Go | required | building `veritmo` | >= 1.22 | [Go](#go) |
| CUDA toolkit (`nvcc`) | required with an NVIDIA GPU | building `sd` and the music engine | >= 12.8 | [NVIDIA driver and CUDA](#nvidia-driver-and-cuda) |
| `bin/sd` | required | images and video | built here | [stable-diffusion.cpp](#stable-diffusioncpp-sd) |
| `bin/sd-ideogram` | optional | Ideogram 4.6, the default Retouch engine once its model is installed and its licence accepted | built here (NVIDIA GPU) | [stable-diffusion.cpp](#stable-diffusioncpp-sd) |
| `bin/piper` + a voice | required (video mode) | narration | latest release | [Piper and a voice](#piper-and-a-voice) |
| an image model | required | rendering | at least one checkpoint | [Models](#models) |
| `bin/veritmo` | required | everything | built here | [The veritmo binary](#the-veritmo-binary) |
| `bin/ace-lm`, `bin/ace-synth` | optional | music mode | pinned commit | [Music engine](#music-engine-acestepcpp) |
| `bin/audiocpp_cli`, `bin/audiocpp_server` | optional, never in the default install | ACE Music V1 Flash, YuE2 and Stable Audio 3 | built here from a pinned commit | [Music engines (audio.cpp)](#music-engines-audiocpp) |
| `bin/services/*` (HeartMuLa, DiffRhythm2, LAION-CLAP, video-vision) | optional | the song generators of the music mode, the sound recognition of "Take it from a video or audio" and the person mask and depth of the video-edit tools | built here with the .NET SDK | [Music services](#music-services-net) |
| `bin/yt-dlp` | optional | adding a source from a YouTube address | latest release | [yt-dlp](#yt-dlp) |
| `bin/realesrgan`, `bin/rife` | optional | the better engines of scaling and raising the frame rate of a video (video-edit tools) | fixed releases, SHA-256 checked | [Video upscalers](#video-upscalers-real-esrgan-and-rife) |
| `bin/kmd-generate`, `bin/kmd-encode`, `bin/kimodo-embedded` + two models | optional | movements written for the figure of a drawn film | built here (Vulkan or CPU) from a pinned commit | [Kimodo](#kimodo-movements-written-for-the-figure) |
| `whisper-cli` + a Whisper model | optional | reading the lyrics of a song (music studio) | the package or built here; large-v3-turbo q5_0 | [Whisper](#whisper-lyrics-of-a-song) |
| `bin/demucs` + the htdemucs weights | optional | separating the voice of a song to time its words | built here from a pinned commit of demucs.cpp; weights checked by SHA-256 | [Voice separation](#voice-separation-for-the-timing-of-the-words) |
| `third_party/hyperframes-runtime/` | optional | the runtime of HyperFrames, built here, so that the components that mount sub-compositions are drawn | built from the pinned commit, SHA-256 checked | [HyperFrames runtime](#hyperframes-runtime) |
| `hyperframes/blocks/` | optional | the 210 HyperFrames blocks and 238 components, whole, with everything they need (the libraries below) | cloned at a pinned commit | [HyperFrames blocks](#hyperframes-blocks) |
| `third_party/hyperframes-libs/` | optional | the libraries (three, gsap, d3...) that the HyperFrames blocks load, kept here so a block is drawn without the network | pinned versions, SHA-256 checked | [HyperFrames libraries](#hyperframes-libraries) |
| `third_party/gsap/gsap.min.js` | optional | parts and scenes that animate with GSAP (timelines and clips) | pinned version, SHA-256 checked | [GSAP](#gsap-timelines-in-parts-and-scenes) |
| Chrome or Chromium | optional | motion-graphic scenes and overlays (animated titles) | any recent version | [Chrome or Chromium](#chrome-or-chromium) |
| Blender | optional | 3D scenes rendered from a `.blend` file (`blender` in `SCENES_YAML.md`) | 4.2 or newer | [Blender](#blender) |
| Ollama | optional | the prompt assistant | any recent | [Ollama](#ollama-prompt-assistant) |

## System tools

`git`, `cmake` (3.18 or newer), a C/C++ compiler with `make`, and `curl`. They build `stable-diffusion.cpp` and `acestep.cpp` and download the rest.

```bash
# Arch / CachyOS / Manjaro
sudo pacman -S --needed git cmake gcc make curl ffmpeg
# Debian / Ubuntu
sudo apt-get update && sudo apt-get install -y git cmake build-essential curl ffmpeg
# Fedora (ffmpeg needs RPM Fusion, see below)
sudo dnf install -y git cmake gcc gcc-c++ make curl
```

The compiler must be one that your `nvcc` accepts as a host compiler: a very new `gcc` can be newer than the CUDA toolkit supports (see [Troubleshooting](#troubleshooting)).

## ffmpeg

`ffmpeg` and `ffprobe` time the narration and assemble the clips, and the clip phase encodes with `libx264`, so a build **with `libx264`** is required: the installer checks it and reports `[old]` (no libx264 encoder) otherwise. Arch, Debian and Ubuntu ship a full ffmpeg. Fedora's own `ffmpeg-free` has no `libx264`: enable RPM Fusion and swap to the full build.

```bash
sudo dnf install https://mirrors.rpmfusion.org/free/fedora/rpmfusion-free-release-$(rpm -E %fedora).noarch.rpm
sudo dnf swap ffmpeg-free ffmpeg --allowerasing
ffmpeg -hide_banner -encoders | grep -E 'libx264|aac|libmp3lame'    # the three must appear
```

## Go

Go 1.22 or newer builds `veritmo`. Arch and recent Ubuntu or Fedora packages are new enough (`go`, `golang-go`, `golang`); Debian 12's is 1.19 and too old. In that case download a current release from <https://go.dev/dl/> and put it on `PATH`:

```bash
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.XX.Y.linux-amd64.tar.gz
export PATH=$PATH:/usr/local/go/bin
```

## NVIDIA driver and CUDA

Rendering (`sd`) and the music engine use CUDA.

- **Driver.** Install your distribution's NVIDIA driver and check that `nvidia-smi` lists the GPU. The installer does not install drivers.
- **CUDA toolkit 12.8 or newer.** `scripts/build-sd.sh` refuses older ones: 12.8 is the first with support for `sm_120` (Blackwell, RTX 50 series). Check with `nvcc --version`. Arch has a current `cuda` package (`sudo pacman -S cuda`; the installer does this itself when the repository version is at least 12.8). Debian, Ubuntu and Fedora repositories usually have older versions: install the toolkit from NVIDIA's page, <https://developer.nvidia.com/cuda-downloads>, choosing your distribution, and make sure `nvcc` is on `PATH` (usually `/usr/local/cuda/bin`).
- **Which cards the ready-made CUDA engines cover.** The archives that `veritmo setup` downloads are built for the compute capabilities 7.5, 8.0, 8.6, 8.9 and 12.0: the **RTX 20, 30, 40 and 50 series** (an RTX 3060 is 8.6) and the A100. A card **older than that is not in the build**: the GTX 10 and 9 series and the Titan V (Pascal, Maxwell, Volta) have no code in them and the engine would stop with "no kernel image is available". `veritmo machine` shows the capability of each card, and `veritmo setup` tells you before installing and gives two ways out: **Vulkan**, whose ready-made archive needs no build and runs on those cards (experimental, not measured), or **building the engines yourself**, which reads the card of the machine (`BACKEND=cuda bash scripts/build-sd.sh`, or with `CUDA_ARCHS` for a card that is not in this machine; see [COMPONENTS.md](COMPONENTS.md#build-it-yourself)). A card newer than the newest built (a DGX Spark, 12.1) should run through the code the driver adapts the first time, and is not tested.
- **Several GPUs.** Pin the work with `--gpu` (see [CLI.md](CLI.md#using-both-gpus)); the installer lists every GPU with its compute capability.
- **No NVIDIA GPU.** Everything that does not render still works (the import, the editor, narration). `sd` can be built for the CPU with `SD_CUDA=OFF bash scripts/build-sd.sh` (or `install.sh --cpu-sd`), but images then take many minutes each. The installer does not offer a CPU build of the music engine.

## stable-diffusion.cpp (`sd`)

```bash
bash scripts/build-sd.sh
```

Clones `leejet/stable-diffusion.cpp` into `third_party/`, pins it to the commit in `SD_REF` (master-949, `7867f6d`), builds it with CUDA and installs `bin/sd`. It takes several minutes and about 1 GB of disk. Idempotent: re-running fetches, checks out the pinned commit and rebuilds. `BACKEND=cuda|vulkan|metal|cpu bash scripts/build-sd.sh` builds it for another backend (`cuda` is the default; `vulkan` needs the Vulkan SDK and is experimental; `metal` is macOS only; `cpu` is what `--cpu-sd` asks for), and `scripts/build-acestep.sh` takes the same variable. The scripts also run on macOS and, from Git Bash with MSVC, on Windows: the components release builds them that way (see [COMPONENTS.md](COMPONENTS.md)).

**A second build for Ideogram 4.6.** `SD_VARIANT=ideogram bash scripts/build-sd.sh` builds a separate `bin/sd-ideogram` (master-1218, its own sources and build folder) next to `bin/sd`: Ideogram needs a newer `sd` and LTX 2.3 cannot move (below). `scripts/install.sh` does it as the optional component `sdideogram` on a machine with an NVIDIA GPU, and Environment lists it. Without it Ideogram is listed in the models as unavailable and the Retouch keeps FLUX.1 Kontext.

**Why it is pinned.** With `sd` master-1010 (`012c7f8`) the **LTX 2.3** engine writes an all-white clip: the run ends without an error, but the raw video that `sd` saves is already 255 in every frame (checked with ffmpeg's `signalstats`). SDXL, Krea 2, IntoRealism, Wan 5B, MiniMax H3 and the music engine are not affected. The same models, flags and compiler on master-949 give a normal clip. It is the `sd` version, not the machine: it was found on a laptop with an RTX 4080 (12 GB), CUDA 13.4 and GCC 15, and the two machines measured before (an RTX 4070 and an RTX 5060 Ti) used master-949 without noticing. To try another version, `SD_REF=<commit> bash scripts/build-sd.sh`, then render an LTX clip and look at it; see [the benchmark](DEVELOPMENT.md#benchmark-comparing-machines).

## Piper and a voice

```bash
bash scripts/get-piper.sh                       # Piper 2023.11.14-2 and the LJSpeech voice (public domain), checked against their checksums
VOICE_ID=en_US-amy-medium bash scripts/get-piper.sh
```

Downloads the Piper binary (with its libraries) into `bin/` and a voice into `voices/` (a few tens of MB). More voices are available from the dashboard's Models screen (Voice tab), including Spanish ones (Spain, Mexico and Argentina, men and women). Each scene can use its own voice, and the editor's **Listen** button lets you hear one before generating. The release of Piper, the revision of the voices repository and the lessac voice are pinned and checked against a SHA-256; another `PIPER_VERSION` or `VOICE_ID` needs its checksums in `PIPER_SHA256`, `VOICE_ONNX_SHA256` and `VOICE_JSON_SHA256` (or `ALLOW_UNVERIFIED=1`, at your own risk).

## Music engine (acestep.cpp)

```bash
bash scripts/build-acestep.sh
```

Builds `acestep.cpp` (pinned to the version this project was measured with) into `bin/ace-lm`, `bin/ace-synth` and `bin/ace-server`. It needs the same CUDA setup as `sd`. The models are downloaded separately, from the dashboard's Models screen (Music tab), 4 to 8 GB per set. See [MUSIC_MODE.md](MUSIC_MODE.md).


## Music engines (audio.cpp)

```bash
bash scripts/install.sh --only audiocpp     # or: bash scripts/build-audiocpp.sh
```

Builds [audio.cpp](https://github.com/0xShug0/audio.cpp) (Apache-2.0, pinned to the commit this project was measured with) with only the three music families Veritmo uses (ACE Music V1 Flash, YuE2 and Stable Audio 3), into `bin/audiocpp/` and the wrappers `bin/audiocpp_cli` and `bin/audiocpp_server`. It needs the same CUDA setup as `sd` and, on a machine with 20 cores, about four minutes. It is **optional and never part of the default install**: `install.sh` builds it only when `--only audiocpp` names it, and `veritmo setup` leaves its features unticked. The models are catalog entries, each with its licence to accept (ACE Music's Community License, YuE2's non-commercial one, Stability AI's). `BACKEND=cuda|vulkan|metal|cpu` and `CUDA_ARCHS` work as for the other engines; `AUDIOCPP_MODELS=ace_music,yue2,stable_audio` chooses the families. Measured on the 4070 and the 5060 Ti, every engine fits a 12 GB card (the most it takes is 8.3 GB, ACE Music with a 90-second song).

## Music services (.NET)

```bash
bash scripts/get-services.sh              # the three, with CUDA
bash scripts/get-services.sh --only lionclap
bash scripts/get-services.sh --only triposr,stable-fast-3d --accept-licence stability-community   # the 3D generator (TripoSR and Stable Fast 3D, whose licence you accept with the flag), see MODEL_GENERATION.md; not part of the install tiers
```

HeartMuLa, DiffRhythm2 and LAION-CLAP are .NET services (and the optional Chatbox voices, Chatterbox and Qwen3-TTS, a service of its own checkout that a plain `get-services.sh` skips: `VERITMO_CHATBOX_SRC=~/Proyectos/chatbox bash scripts/get-services.sh --only chatbox`, see [CHATBOX_VOICES.md](CHATBOX_VOICES.md)).  The services are built self-contained (each carries the .NET runtime, about 70 MB more, and starts through its own executable: the SDK builds them, nothing .NET is needed to run them; `--framework-dependent` builds them without it). `VERITMO_SERVICES_SRC` points the script at the checkouts of the four repositories (`heartmula`, `diffrhythm2`, `lion-clap`, `musicgen-core`). `bash scripts/install.sh` offers both pieces (`dotnet`, the SDK 10 or newer, and `services`) and builds the services with `--cpu` when there is no NVIDIA card. It asks which services to build, in four tiers: `none`; `recognition` (LAION-CLAP and video-vision, the only ones that make sense without an NVIDIA card: CLAP takes about a second per clip on the CPU, while a generator is about 17 times slower than real time there); `generator` (those and DiffRhythm2, which also brings the MuQ-MuLan recognition); and `all` (and HeartMuLa too). Enter takes the one that fits the machine: `all` when a card has 15 GB or more (HeartMuLa's model and its codec did not fit one 12 GB card in the service), `generator` with a smaller NVIDIA card and `recognition` without one. `--services TIER` chooses it without asking, `--yes` takes the recommended one, and `get-services.sh --only a,b` builds any list of the four by hand. The 3D services (one picture to a 3D model) have their own tiers, asked in the same step: `none`; `triposr` (TripoSR); and `all` (TripoSR and Stable Fast 3D). Enter (and `--yes`) takes `triposr` with an NVIDIA card of 8 GB or more and `none` otherwise: never `all`, because Stable Fast 3D needs its licence accepted on purpose. `--3d TIER` chooses it without asking; choosing `all` in the question shows the Stability AI Community License and asks you to type `accept` (anything else builds TripoSR only), and without a terminal or with `--yes` it needs `--accept-licence stability-community` (without it `--3d all` ends with exit status 2 naming the flag). The tiers add up: `--services recognition --3d all` builds `lionclap,videovision,triposr,stable-fast-3d`. Building Stable Fast 3D needs the Stability AI Community License accepted (`--accept-licence stability-community`, see above), and its weights need a second acceptance: two of its files are gated on Hugging Face, so the licence must be accepted there too and the Hugging Face key put in the Models screen before they can be downloaded; until then the service is built but its weights are not installed: the install of the engine (Environment screen) refuses with the reason, key missing or licence not accepted, and the engine stays unavailable. TripoSR works without any of it. The script publishes each into `bin/services/<name>` (about 5.8 GB each, nearly all of it the CUDA libraries; `--cpu` makes a build without them) and then keeps each library that is byte-identical in the three big services once, making the other copies hard links to it: the three take about 6.5 GB instead of 17 (measured: 12.3 of 18.8 GB of files of 1 MB or more were identical; a link needs one volume, and where it cannot be made the copies stay as they are). `--no-share` keeps separate copies and `--share-only` shares the services already installed without building anything; running them needs the **ASP.NET Core runtime** (the services are web applications), not only the base .NET runtime: `install.sh` checks for it and installs it with the SDK (on Arch `dotnet-sdk` and `aspnet-runtime`: the SDK package brings `dotnet-runtime` only, and a service started without the web runtime stops with `No frameworks were found` for `Microsoft.AspNetCore.App` in `.orchestrator/services/mo-<name>.log`; by hand, `sudo pacman -S aspnet-runtime`); on Debian, Ubuntu and Fedora the `dotnet-sdk-10.0` package already includes it. The weights are the ones in `models/music/` (DiffRhythm2's must be the converted ones: `dotnet run --project dotnet/diffrhythm2/src/DiffRhythm2.Cli -- install --model models/music/diffrhythm2 --accept-licenses`, or the equivalent in its README). The Environment screen starts and stops them. The script also publishes the `diffrhythm2` executable next to the DiffRhythm2 service: it is what "MuQ-MuLan" in "Take it from a video or audio" runs (`classify`, on the CPU), and it needs the audio weights converted once with `diffrhythm2 convert --model models/music/diffrhythm2 --audio` (1.3 GB, nothing more is downloaded; CC-BY-NC, non-commercial use only). The fourth service, **video-vision** (`bash scripts/get-services.sh --only videovision`, about 250 MB), runs the person mask and the depth estimator of the video-edit tools (`remove-background`, `depth`, `motion-control`) on the CPU with ONNX Runtime, so it needs no CUDA libraries and no Python; its two model files, `depth-anything-v2-small.onnx` (99 MB) and `u2net_human_seg.onnx` (176 MB), go in `models/video/` (the tools say which one is missing); the catalog has them as one entry, **Vision for editing video** (kind `vision`, 275 MB, from Hugging Face and the rembg releases), that the Models screen installs with one button. The Environment screen starts and stops it like the others, and the tools that need it are listed unavailable while it is stopped. Without the service the tools that need it are listed unavailable, with the reason.

## Music generators in Docker (Python), optional

HeartMuLa and DiffRhythm2 can also run as the Python containers of `docker/` instead of the .NET services above. It is an alternative, not a requirement. The server can run them itself: the setting `heartmula_backend` / `diffrhythm2_backend` (`dotnet` or `docker`, see [http-api.md](http-api.md)) says which way each generator runs on this machine, `/api/music/engines/{engine}/start` and `/stop` start and stop the container like the service (loopback only, the weights read-only, one card, it does not restart by itself), `GET /api/music/engines` says per backend what is missing (`backends`), and `POST /api/music/engines/{engine}/install` plans and runs the download of what is missing (the image, about 14 GB each; the weights; or the .NET service). The script below does the same by hand, and a container started with it is reached by its address, as an external service.

```bash
bash scripts/music-containers.sh build diffrhythm2   # Python and PyTorch: several GB of image
bash scripts/music-containers.sh weights diffrhythm2 # ~9.5 GB (HeartMuLa's weights: docker/heartmula/README.md)
bash scripts/music-containers.sh up diffrhythm2 1    # card 1; it prints the address to save in Settings
```

Needs Docker with the NVIDIA container toolkit. Tried on 2026-11-17 with DiffRhythm2 on the RTX 5060 Ti: the image built, `up` gave `ready: true` on `/health`, a 10 s song came out as 48 kHz stereo, the idle container held no video memory, and the server (with `diffrhythm2_host` set to `http://127.0.0.1:8788`) listed the engine as `available`, `mode: external`, not remote. HeartMuLa the same day on the same card: `ready: true`, a song from two lines of lyrics (`max_ms` 15000) came out as 6.2 s of 48 kHz stereo in 70 s (most of it loading the model), the card was left with 223 MiB, and the server listed it as `available`, `mode: external`. The Environment screen cannot start or stop these containers (it does for the .NET services): use `up` and `down`. See `docker/heartmula/README.md` and `docker/diffrhythm2/README.md`.

## yt-dlp

```bash
bash scripts/get-ytdlp.sh
```

Installs the standalone `yt-dlp` into `bin/` (no Python), checking its SHA-256 against the release. It is used only to add the audio of a YouTube address as a source. Run it again to update it when YouTube changes. `veritmo setup` installs it with the optional feature *Bring in a video or a song from an address (yt-dlp)*, which is not ticked unless you tick it (*everything* does).

## Video upscalers (Real-ESRGAN and RIFE)

```bash
bash scripts/get-upscalers.sh                    # both (about 35 MB; RIFE's download is 430 MB, only what is used is kept)
bash scripts/get-upscalers.sh --only realesrgan  # one of them
```

Installs the authors' own Linux builds of [Real-ESRGAN](https://github.com/xinntao/Real-ESRGAN-ncnn-vulkan) (with the video model `realesr-animevideov3`, which beat the photo and anime models on frames of generated video) and [RIFE](https://github.com/nihui/rife-ncnn-vulkan) (network `rife-v4.6`) into `bin/realesrgan/` and `bin/rife/`, checking each download against the SHA-256 recorded in the script. They run on any graphics card with **Vulkan** (NVIDIA, AMD or Intel; not CUDA) and need no Python. They are used by the video-edit tools `scale` with `engine: quality` and `interpolate`; without them those tools still work, with the lanczos filter and `minterpolate`, and the result says so (the options list says it too, with this command). Measured on an RTX 5060 Ti: enlarging 5.3 s of 480x866 video takes 17 s (lanczos, 0.8 s), and making 2 s of 16 fps into 30 takes 2.8 s (`minterpolate`, 4.0 s). The enlarged frames go through the disk (about 1.5 bytes a pixel): a video that would not fit is made with the filter.

## Whisper (lyrics of a song)

```bash
bash scripts/get-whisper.sh           # the model (574 MB) into models/whisper/; checks for whisper-cli
bash scripts/get-whisper.sh --build   # also builds whisper-cli (CPU) into bin/ when there is none, from a pinned commit of whisper.cpp
```

Optional: only **Take it from a video or audio** (the music studio) needs it, to read the lyrics. It runs on the CPU, so the GPUs stay free; a song of 3 minutes takes about 45 seconds with 8 threads. `whisper-cli` is looked for in `bin/` first and then in the `PATH` (Arch has it in the `whisper.cpp` package). The model, Whisper large-v3-turbo quantised (`ggml-large-v3-turbo-q5_0.bin`), can also be installed from **Models** (Music tab); the script checks its size. Run it again to repair a download that was cut.

## Kimodo (movements written for the figure)

```bash
bash scripts/build-kimodo.sh               # Vulkan; BACKEND=cpu builds for the processor (not measured)
```

Optional, Linux only: a person [writes what the figure of a drawn film does](MUSIC_MODE_MOTION.md#movements-written-by-you). It builds [kimodo.cpp](https://github.com/localai-org/kimodo.cpp) (Apache-2.0, pinned to one commit) into `bin/` (`kmd-generate`, `kmd-encode` and this repository's `kimodo-embedded`); it needs git, cmake 3.25 or newer, a C++23 compiler and, for Vulkan, `glslc` and the Vulkan and SPIR-V headers. `veritmo setup` can build it too, and **Environment** says whether it is there. The weights are not part of it: install the motion model (1.1 GB) and the text encoder (8.1 GB) from **Models**, each with its licence to accept (NVIDIA Open Model License; Meta Llama 3, **Built with Meta Llama 3**).

## GSAP (timelines in parts and scenes)

```bash
bash scripts/get-gsap.sh   # gsap.min.js 3.13.0 into third_party/gsap/, checked against its SHA-256 (the file is not committed)
```

With the archive you downloaded (it has no `scripts/`), `veritmo setup` installs it: it comes with **Motion graphics (Chrome)**, the same feature that brings the browser, from where GSAP publishes it, pinned to the version and the SHA-256 above (nothing of GSAP travels in an archive of this project).

Optional: only the parts and the scenes that animate with a GSAP timeline (`window.__timelines`, see `docs/MUSIC_MODE_MOTION.md`) need it; everything that moves with `window.__partSeek` works without it. The page writes the file inline, so nothing is loaded from the network. Run it again to repair a file that was changed. The licence (GSAP's "no charge" licence, which is not an open-source one) is read in `THIRD_PARTY.md`. `bash scripts/install.sh` offers it as the optional component `gsap` (`--only gsap`). It is a file, not a service: nothing is started or stopped, the page that needs it carries it. The blocks of HyperFrames are not installed by the installer: they are converted from a folder you bring (`veritmo parts import-hyperframes`, see `docs/MUSIC_MODE_MOTION.md`).

## HyperFrames libraries

```bash
bash scripts/get-hyperframes-libs.sh   # 132 files (~12 MB) into third_party/hyperframes-libs/, each checked against its SHA-256 (not committed)
```

`veritmo setup` installs them too, with **Motion graphics (Chrome)**: each file from its owner's address, with the SHA-256 of the list. The list pins every address to a version; Inter, which the blocks ask for as `inter@latest`, is downloaded from version 5.2.8 and kept under the name the pages ask for.

Optional: only the HyperFrames blocks need them. The list, with the hash of every file, is `internal/music/hyperframes/libs.txt`. While a block is drawn the page can only get these files, served from here, and nothing from the network.

## HyperFrames blocks

```bash
bash scripts/get-hyperframes-blocks.sh   # the libraries (above) + the 210 blocks, cloned at a pinned commit and imported whole
HF_CHECK=1 bash scripts/get-hyperframes-blocks.sh   # the same, running the minimum checks on each block (needs Chrome; a few minutes)
```

Optional, and it needs `bin/veritmo` (the installer builds it first). The blocks go to `hyperframes/blocks/` (or `$HYPERFRAMES_DIR`); the clone is kept in `~/.cache/veritmo/hyperframes` and reused. Run the checks later with `bin/veritmo blocks check`. See [HYPERFRAMES.md](HYPERFRAMES.md).

## HyperFrames runtime

```bash
bash scripts/get-hyperframes-runtime.sh   # builds the runtime of HyperFrames from its source at the pinned commit
```

Optional, and it needs Node 20 or newer, npm, git and the network, only for this step (the server does not need them). The installer has a component for Node (`node`: `nodejs` and `npm` from the package manager, refusing a package older than 20) that this one depends on. It clones HyperFrames at the commit the blocks come from, installs esbuild and four npm packages with pinned versions in a temporary folder and bundles `packages/core/src/runtime/entry.ts` into `third_party/hyperframes-runtime/hyperframe.runtime.iife.js` (about 690 kB; the build gives the same file every time and its SHA-256 is checked). With it, blocks and components that mount sub-compositions (`data-composition-src`) are drawn by HyperFrames' own runtime; without it the server draws the blocks with its own small runtime and the components that need mounting are not usable.

## Voice separation for the timing of the words

```bash
bash scripts/get-demucs.sh           # the htdemucs weights (80 MB) into models/demucs/, checked by size and SHA-256
bash scripts/get-demucs.sh --build   # also builds the multi-threaded CLI (CPU) into bin/demucs, from a pinned commit of demucs.cpp
```

Optional: when a song's words are heard (`transcribe`), the voice can be separated from the mix first, which gives Whisper a track without drums and synths and tells the server where the voice is, so that a word Whisper invents over the drums is left out. Without it the words are heard from the whole mix. It runs on the CPU, like Whisper, so the GPUs stay free. The build needs `git`, `cmake` and a C++17 compiler with OpenMP (Arch: `sudo pacman -S base-devel cmake git`; Debian and Ubuntu: `sudo apt-get install build-essential cmake git`) and fetches the sources of its submodules (about 340 MB of sources, a minute of build); with OpenBLAS installed (`openblas`, `libopenblas-openmp-dev`) `DEMUCS_OPENBLAS=1 bash scripts/get-demucs.sh --build` builds against it. A song takes about 0.8 times its length with 4 threads and about 6 GB of memory (measured on a 20-thread machine: 50 s for 60 s of audio); the server separates only when no run is queued or active and that memory is free.

## Blender

Optional: only the scenes made from a `.blend` file (`blender:` in `docs/SCENES_YAML.md`) need it. The installer reports it (`bash scripts/install.sh --only blender` offers your package manager's `blender`); it counts as present when `blender` is in the `PATH` and is version 4.2 or newer. Without it nothing else changes: the Environment screen lists it as unavailable with the reason, and a project that has such a scene is refused before anything runs. The renders use the Cycles engine with OptiX on **one** NVIDIA card (the one the run gives the scene; the others stay free for `sd`), or the CPU when the run lists no card. The Intel integrated GPU is not used (it is not exposed to Cycles). Nothing is downloaded by the server. `veritmo setup` (feature **3D scenes (Blender)**) downloads Blender 5.3.0 from the Blender Foundation into `bin/blender/`, and the server finds it there when it is not on the `PATH`.

**On a Linux without a desktop** (a server, a container, the Ubuntu 24.04 template of Proxmox) the Blender that `veritmo setup` downloads needs one library the system does not bring, `libsm6` (it pulls in `libice6`): `sudo apt install libsm6`. Without it Blender does not start (`error while loading shared libraries: libSM.so.6`). Measured on a clean Ubuntu 24.04 with the packages of `veritmo-lxc.sh` and a Cycles render of a frame on the CPU: with `libsm6` it renders; the libraries a window would need (`libxi6`, `libxxf86vm1`, `libgl1`, `libegl1`) are not needed to render without one. A render on an NVIDIA card also needs the card's driver libraries inside the container, which `veritmo-lxc.sh` installs.

## Chrome or Chromium

Optional: only the motion-graphic scenes and the overlays (animated titles and lower thirds) need it, to draw the pages the model writes. The installer offers it (`bash scripts/install.sh --only browser`) with your package manager's `chromium`; it counts as present when any of the names below is in the `PATH`. The orchestrator finds `google-chrome-stable`, `google-chrome`, `chromium` or `chromium-browser` in the `PATH`; install one with your system package manager (`sudo pacman -S chromium`, `sudo apt install chromium`, …) or point to another with the **Browser** card of Settings. The Environment screen shows which one is used. Nothing is downloaded at run time and no Node.js or Playwright is needed. If you would rather have Google's Chrome for Testing than your package manager's browser (the Compose stack does), `bash scripts/get-chrome.sh` downloads the pinned version from Google into `bin/chrome-for-testing/` with a launcher at `bin/chromium`, checked against a SHA-256; it is Google software under its own terms (`chrome://terms`), which is why no image or archive of this project carries it. `veritmo setup` (feature **Motion graphics (Chrome)**) does the same download, into `bin/chrome-for-testing/`, and the server finds it there on every system when no browser is on the `PATH`. On a Linux without a desktop that Chrome needs these packages (Ubuntu 24.04): `sudo apt install libnss3 libatk-bridge2.0-0 libcups2 libdrm2 libxkbcommon0 libxcomposite1 libxdamage1 libxfixes3 libxrandr2 libgbm1 libpango-1.0-0 libcairo2 libasound2t64 fonts-liberation fonts-noto-color-emoji`; `veritmo-lxc.sh` and the ProxMenux image install them.

## Models

An image model is needed to render. The simplest start:

```bash
bash scripts/get-models.sh        # Stable Diffusion 1.5 (4.3 GB) into models/, pinned to a revision and checked against its SHA-256 (another MODEL_URL needs MODEL_SHA256)
```

MiniMax H3 is under a licence that does not cover use in the European Union, the United Kingdom, South Korea or the United States (people there can ask MiniMax for one [here](https://platform.minimax.io/h3-license)), so it is installed only after you accept that licence (the setup page asks you to type `minimax-h3-community`; `veritmo setup --unattended` needs `--accept-licence minimax-h3-community`; a download through the API needs `accept_licence`) and nothing picks it for you: see [the licence](MODEL_LICENCES.md#minimax-h3-and-its-anime2realism-lora).

Krea 2, FLUX.1 Kontext and Ideogram 4.6 also come with a licence you accept first (`krea2-community`, `flux-dev-non-commercial`, `ideogram-non-commercial`: the setup page, `--accept-licence` or `accept_licence`); until you do, the next picture model is used and the Retouch uses Qwen-Image-Edit. See [the licences](MODEL_LICENCES.md).

Everything else is installed from the dashboard's **Models** screen, whose catalog downloads each set in the background (see [SERVER.md](SERVER.md#models-voices-and-loras)):

| Set | Size | Notes |
|---|---|---|
| Stable Diffusion 1.5 | 4.3 GB | the small default; also the base of AnimateDiff |
| SDXL base / Juggernaut XL / Pony | about 7 GB each | 10 GB of VRAM |
| Krea 2 Turbo (Q4) | 10.2 GB | photorealistic; about 14 GB of VRAM |
| Wan 2.2 5B (Q4 / Q8), A14B (Q4) | 8.0 / 12.9 / 21.2 GB | animation; the A14B needs about 21 GB of RAM |
| AnimateDiff v3 | 0.8 GB | light animation on SD 1.5 |
| ACE-Step 1.5 sets | 4.4 to 8.4 GB | music |
| Piper voices | about 0.1 GB each | narration |

Some downloads need an account key (Hugging Face for gated models); the Models screen explains and stores it.

## The veritmo binary

```bash
go build -o bin/veritmo ./cmd/veritmo
```

This repository is the server only: the binary has no front end inside and needs no Node.js to build. A dashboard is a separate project (`dashboards-labs`) that you build there and hand to the server as a folder with `--web-dir` (see [SERVER.md](SERVER.md)). `./serve.sh` builds its own server binary (`bin/veritmo-api`) and starts it.

### Updating

After every update run `bin/veritmo data migrate` before starting the server. A version that adds a table or a column refuses to start until it is run, and it does nothing when there is nothing to do. With Docker Compose the `migrate` service does it (see [COMPOSE.md](COMPOSE.md)).

```bash
git pull
go build -o bin/veritmo ./cmd/veritmo
bin/veritmo data migrate
```

### Updating from mediaOrquestator (the former name)

The program was called mediaOrquestator before it was called Veritmo. Updating a machine that ran it under the old name moves four things, all on their own except the last two:

- **The directories.** `~/.config/mediaorquestator/` (the token, the settings, the keys, `models-dir`, `media-dir`, `web-dir`, the pid files) becomes `~/.config/veritmo/`, and `~/.cache/mediaorquestator/` becomes `~/.cache/veritmo/`. The first thing that starts (the server, any command, `scripts/serve.sh` or the installer) renames the old directory and says so in one line; nothing is copied and nothing is deleted. If both directories exist the new one is used and a warning says the old one is ignored and may be deleted. A cron or a script of yours that reads `~/.config/mediaorquestator/token` has to be pointed at the new path.
- **The binary.** `bin/orchestrator` and `bin/orchestrator-api` are now `bin/veritmo` and `bin/veritmo-api` (`./serve.sh` builds the new one and still recognises a server started under the old name, so `./serve.sh --stop` stops it). The old binaries can be deleted. `VERITMO_TOKEN` and `VERITMO_WEB_DIR` keep their names.
- **The environment variables.** `MO_DB_*`, `MO_DOCKER`, `MO_BROWSER_GPU` and the rest of the `MO_*` are now `VERITMO_*`. The eight variables that began with `ORCHESTRATOR_` (`TOKEN`, `TOKEN_FILE`, `WEB_DIR`, `MIN_FREE_GB`, `STORE_MB`, `ASSIST_MODEL`, `VISION_MODEL`, `DESCRIBE_CPU`) are `VERITMO_*` too. The server and the commands still read the old names (`MO_*` and `ORCHESTRATOR_*`) for one release and log `MO_X is obsolete, use VERITMO_X` (or `ORCHESTRATOR_X ...`); the compose files read only the new ones, so rename them in your `.env`. The default database of the compose stack is now called `veritmo` (user `veritmo`): a stack whose volume was created with the old defaults keeps working with `VERITMO_DB_NAME=mediaorquestator` and `VERITMO_DB_USER=mo` in its `.env`.
- **Docker.** The images are `veritmo/<component>`, the compose project is `veritmo` and the music and 3D containers are `vt-<engine>` (they were `mo-<engine>`). Stop the old services first (the Environment screen, or `docker rm -f mo-heartmula mo-diffrhythm2 mo-clap mo-videovision mo-model3d`), then rebuild (`docker compose build`) and, once the new ones run, remove what is left of the old name: `docker rmi $(docker images 'mediaorquestator/*' -q)`.

The Prometheus families are now `veritmo_*` (`veritmo_info`, `veritmo_runs`, ...): the history of the old series stays under the old names, and the Grafana dashboards of [`docs/grafana/`](grafana/README.md) are the renamed ones, to import again.

## Ollama (prompt assistant)

Optional. The prompt assistant runs a local model on the CPU through [Ollama](https://ollama.com). Install it from <https://ollama.com/download> (Arch also has an `ollama` package; the installer never pipes a downloaded script into a shell), start it, and pull the default model:

```bash
ollama pull qwen3:8b       # about 5 GB
```

To use **Describe a reference** (upload a picture or a clip and get its prompt) pull a vision model too, for example `ollama pull gemma4:26b` (about 17 GB). Nothing is downloaded by itself, and the dashboard's **Settings** screen shows and tests the Ollama address (it can be another machine) and can register other providers; see [SERVER.md](SERVER.md#settings-where-ollama-is). Other models and the details are in [ASSISTANT.md](ASSISTANT.md).

## With Docker Compose

The other way to install everything is the Compose stack (`compose.yaml`): the server and what it works with start from one file, and the programs the installer builds are built **inside an image** and written into folders of this machine. It needs Docker with Compose v2 and the NVIDIA Container Toolkit (it does not need Go, CMake, CUDA or Node on the host). [COMPOSE.md](COMPOSE.md) has the whole story; the installation itself is:

```bash
bash scripts/compose-init.sh                              # checks Docker and the NVIDIA runtime, makes .env with generated secrets and the folders
docker compose --profile install run --rm installer check # what is installed and what is missing; changes nothing
docker compose --profile install run --rm installer       # installs what is missing (the first time builds sd with CUDA: it takes a while)
docker compose up -d                                      # the server and its pieces
```

**From `veritmo setup`.** Choosing Docker on the page does the same from the release archive: the archive carries `compose.yaml`, `.env.example` and `deploy/compose/mysql/users.sh`, and the setup copies them into the install folder (a file that is already there is replaced by the release's, except your `.env`, which is never touched, and an `.env.example` that is there is kept). An archive made without them, or an install folder that is not a clone of the repository and has none, stops with a message that says so instead of a missing-file error later. The `veritmo-server` and `veritmo-tools` images are pulled from the GitHub Container Registry ([IMAGES.md](IMAGES.md)), so the machine needs to reach it; the archive does not carry the `Dockerfile`. It was written and tested in pieces, but **no machine has run it from the archive end to end yet**.

What the step installs is the same as the native installer and with the same pins, by the same scripts (`build-sd.sh`, `get-piper.sh`, `get-ytdlp.sh`, `get-gsap.sh`, `get-hyperframes-libs.sh`, `get-hyperframes-runtime.sh`, `build-acestep.sh`; optionally `whisper`, `demucs`, `upscalers`, `hfblocks` and `models` with `INSTALL_COMPONENTS` in `.env`). The difference is **where**: the programs go to `INSTALL_PATH/bin` and `INSTALL_PATH/third_party`, the models to `MODELS_PATH`, the voices to `VOICES_PATH` and the HyperFrames blocks to `HYPERFRAMES_PATH`, all folders of this machine given in `.env`, and the server of the stack mounts them. Running the step again builds nothing that is installed and says so. A native install and the stack can share the folders of the models, the voices and the blocks; do not share `bin/` between them: the programs of each are built against the libraries of the system that runs them.

## Manual installation

The installer does only this, in this order:

1. Install the [system tools](#system-tools) and [ffmpeg](#ffmpeg), [Go](#go) and, with a GPU, the [NVIDIA driver and CUDA 12.8+](#nvidia-driver-and-cuda).
2. `bash scripts/build-sd.sh`, `bash scripts/get-piper.sh`, `bash scripts/get-models.sh`; optionally `bash scripts/build-acestep.sh` and `bash scripts/get-ytdlp.sh`.
3. `go build -o bin/veritmo ./cmd/veritmo`
4. `bin/veritmo data migrate`: creates the database of the server (SQLite in `.orchestrator/orchestrator.db` unless another is saved in Settings), and brings it up to date after an update.
5. `./serve.sh --local`; the server answers on <http://127.0.0.1:4666>.

On a distribution the installer does not know, it lists the tools to install by hand and the rest works unchanged.

## Troubleshooting

- **Asking for help: which log to paste.** Paste the end of the log of the server, and nothing else of it: `journalctl -u veritmo -n 200 --no-pager` when it runs as a service (add `--user` for a service of your own account), `veritmo.log` in the install folder when it runs from the icon or from `veritmo setup`, and `docker logs --tail 200 <container>` with Docker. For the Proxmox script, `/var/log/veritmo-lxc.log`. **The access key is not in any of them**: the server writes its address without the key unless its output is a terminal (a service, a container and a file are not), and the script keeps no key and no password in its log. If you ran an older version, those logs may hold the key: change it with `veritmo service token --new` (it makes a new one, restarts the service and shows it once) before pasting. Never paste the file `/etc/veritmo/env`, a link that ends in `?t=…` or the line `Access key`.
- **`nvcc` not found, or too old.** See [NVIDIA driver and CUDA](#nvidia-driver-and-cuda). After installing the toolkit, open a new shell so `PATH` is updated.
- **The `sd` or music build fails with a compiler error.** A host compiler newer than the CUDA toolkit supports is the usual cause. Install an older `gcc` (for example `gcc-13` or `gcc-14`) next to the current one and tell the build to use it: `NVCC_CCBIN=g++-13 bash scripts/build-acestep.sh` for the music engine (that script also tries to pick a compatible one by itself), and `CUDAHOSTCXX=g++-13 bash scripts/build-sd.sh` for `sd` (CMake reads `CUDAHOSTCXX`). Delete `third_party/<project>/build` first if CMake already configured with the other compiler.
- **An LTX 2.3 clip comes out all white (and small, a few KB).** `sd` newer than master-949 breaks LTX; see [stable-diffusion.cpp](#stable-diffusioncpp-sd). Rebuild with `bash scripts/build-sd.sh` (it checks out the pinned commit) and run the clip again: the cache is keyed on the inputs, so use `--force` or change the scene.
- **The music build says GCC is too new for `nvcc`.** On Arch the current `gcc` (16 at the time of writing) is newer than CUDA 13.4 accepts for `acestep.cpp`: `sudo pacman -S gcc15` and `NVCC_CCBIN=g++-15 bash scripts/build-acestep.sh`. `sd` built with the default compiler on that same machine.
- **The model does not fit or the machine runs out of memory.** A model is copied to RAM as well as to VRAM. Close other heavy programs, use a smaller or more quantized set, and keep `MEM_MAX` (85% of the RAM by default in `./serve.sh`) below your RAM; on a 32 GB machine see [the next section](#machines-with-32-gb-of-ram).

### Machines with 32 GB of RAM

A model is copied to RAM as well as to VRAM while it loads, and `sd` makes a pinned copy of it besides: a 13 GB checkpoint with its text model reached about 17 GB resident, and with the page cache and the desktop on top, the 30 GB development machine froze (swap thrashing) and had to be restarted. What keeps it from happening is a **hard cap with no swap**: the process that goes over is killed, not the machine.

- **The server** (`./serve.sh`): `MEM_MAX` is 85% of the installed RAM by default, about 26 GB on 32 GB. With a desktop and a browser open, **`MEM_MAX=24G ./serve.sh`** is the safer value, the one the development machine runs with (the rest is for the system, the cache and the services that run beside it: Ollama, the music and 3D containers). It uses `systemd-run --user --scope -p MemoryMax=… -p MemorySwapMax=0`; without `systemd-run` it starts with no cap and says so.
- **A program by hand** (`sd`, a model conversion, a test of a big model): `CUDA_VISIBLE_DEVICES=<card> timeout <seconds> systemd-run --user --scope -q -p MemoryMax=24G -p MemorySwapMax=0 bin/sd …`. Give `timeout` the time the job needs plus a margin: one that was too short cut a slow but healthy run with no error to say why.
- **Starting the server by hand**: `systemd-run --user --scope -p MemoryMax=24G -p MemorySwapMax=0 bin/veritmo serve …`.
- With 32 GB, the 12.9 GB Wan 2.2 5B (Q8) and the Krea 2 and SDXL checkpoints fit; the A14B video set (about 21 GB of RAM) and a checkpoint of 14 GB or more next to an LLM leave no room: use the lighter set or a smaller quantization. The memory the containers (music, 3D) take is not capped by this: the 3D one was only measured on the card (VRAM: TripoSR 3.4 GB in the container and up to 5.8 GB as a .NET service at `high` detail, Stable Fast 3D 8 GB), not in RAM.
- **Ollama starves the render GPU of VRAM.** See the note under [Requirements (reference)](#requirements-reference).
- **`ffmpeg` has no `libx264`.** See [ffmpeg](#ffmpeg).
- **The root of the server shows a plain-text note instead of a dashboard.** That is expected: the server has no front end of its own. Build a dashboard in `dashboards-labs` and start the server with `--web-dir <folder>` (see [SERVER.md](SERVER.md)).
- **A step fails halfway.** Read `~/.cache/veritmo/install.log`, fix the cause and run the installer again; it continues from what is still missing.

## Requirements (reference)

- **Go >= 1.22** (see `go.mod`).
- **Native binaries on `PATH`** (or resolvable from the project root): `piper`, `sd` (stable-diffusion.cpp), `ffmpeg`, `ffprobe`. Music mode instead needs `ace-synth` (and `ace-lm` for tracks the language model composes), built by `scripts/build-acestep.sh`, plus the GGUF models in `models/music/`. Optionally `nvidia-smi`, used only for the advisory `--gpu` free-VRAM warning.
- **Shell**: developed against CachyOS with `fish` as the interactive shell. The setup scripts under `scripts/` are plain POSIX-ish `bash` (`#!/usr/bin/env bash`), so run them with `bash scripts/<name>.sh` rather than sourcing them from `fish` directly; `fish` cannot source `bash` scripts, but invoking `bash <script>` works from any shell.
- **Two-GPU setup**: this pipeline is designed around a machine with two NVIDIA GPUs — one (e.g. an RTX 4070) driving the display and everything else running locally, and a second (e.g. an RTX 5060 Ti) reserved for `sd`'s CUDA render work. Pass `--gpu <index>` to pin the render phase to the second GPU via `CUDA_VISIBLE_DEVICES`; Piper, ffmpeg, and ffprobe don't need CUDA and are unaffected by this flag. Use `nvidia-smi -L` to confirm which index corresponds to which card.
- **Ollama VRAM retention caveat**: if you also run [Ollama](https://ollama.com) on this machine, note that it keeps a model resident in VRAM for a while after last use (`OLLAMA_KEEP_ALIVE`, 5 minutes by default) before unloading it. If Ollama happens to share the GPU you pass to `--gpu`, that retained model can starve `sd`'s VRAM budget even though Ollama "isn't doing anything" at the moment. Keep Ollama pinned to the *display* GPU (e.g. via `OLLAMA_CUDA_VISIBLE_DEVICES` or by running it when the display GPU is otherwise idle), or lower `OLLAMA_KEEP_ALIVE`, so it never contends with the GPU `veritmo` uses for rendering.


## Setup scripts (reference)

None of the following scripts run automatically — the pipeline never builds or downloads anything for you. Run each manually, once, before first use. All three are idempotent (safe to re-run; they skip work that's already done).

```bash
bash scripts/build-sd.sh    # clones + builds stable-diffusion.cpp with CUDA (-DSD_CUDA=ON) into bin/sd
bash scripts/get-piper.sh   # downloads the Piper binary into bin/piper and a default voice into voices/
bash scripts/get-ytdlp.sh   # optional: yt-dlp into bin/, to add a source from a YouTube address
bash scripts/get-whisper.sh # optional: the Whisper model (and whisper-cli) to read the lyrics of a song
bash scripts/get-models.sh  # downloads a stable-diffusion.cpp-compatible checkpoint into models/
```

- `scripts/build-sd.sh` requires `nvcc >= 12.8` on `PATH` (needed for `sm_120` / Blackwell-class GPUs) and will refuse to build otherwise.
- `scripts/get-piper.sh` accepts `PIPER_VERSION` and `VOICE_ID` environment overrides (defaults: `latest` and `en_US-ljspeech-medium`) if you want a different Piper release or voice.
- `scripts/get-models.sh` accepts `MODEL_URL` and `MODEL_NAME` overrides if you want a different checkpoint than the small default.

Once these have run, `bin/`, `voices/`, and `models/` hold what `scenes.yaml` (see [SCENES_YAML.md](SCENES_YAML.md)) references.
