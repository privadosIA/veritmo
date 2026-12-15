# Veritmo in a Proxmox container

[← Back to the README](../README.md) · [Versión en español](PROXMOX.es.md)

Many people who run Proxmox prefer an LXC container to a virtual machine or to Docker: it starts at once, shares the host's memory and disk, is backed up and
snapshotted like any other guest, and, unlike a VM with the card passed through, **several containers can use the same NVIDIA card** (Veritmo, Ollama, a media
server). `scripts/proxmox/veritmo-lxc.sh` makes one, and it is written for someone who knows nothing about GPUs, drivers or LVM: it **looks at your machine,
tells you what it found, proposes, and asks before it changes anything**.

It makes a **light** container: the system, the program and the engines, a few GB. The heavy things live in **folders of the host** that are mounted into it: the
models (most of the weight) and what Veritmo generates (videos, music, pictures, which grow with use). They are not copied into the container, they survive it
and several containers can use the same models.

## The command

Run it on the Proxmox host, as root, in a terminal. Read it first (it is a shell script that creates guests and, if you let it, installs a driver):

```bash
curl -fsSLO https://raw.githubusercontent.com/privadosIA/veritmo/main/scripts/proxmox/veritmo-lxc.sh
bash veritmo-lxc.sh --dry-run        # looks at the machine and prints everything it would do; does none of it
bash veritmo-lxc.sh                  # the same, guided: it asks, and acts only when you say yes
```

It speaks Spanish or English according to the system (`--lang es|en` to choose). In a terminal it shows what it found and asks the few things that matter:

```
# the NVIDIA cards of this machine
  0000:02:00.0  GeForce RTX 4070 — belongs to virtual machine 100: left alone
  0000:81:00.0  GeForce RTX 5060 Ti — free: nobody uses it
# this is what I will do on the host
  - install NVIDIA driver 580.126.09 on the host (open modules, DKMS), block nouveau and load the module at boot
  - create container 101 (16 GB disk, 4 cores, 8192 MB) and start it with the host
  - give it the card GeForce RTX 5060 Ti (that one only)
  ...
Go ahead? [y/N]
```

Nothing is changed before that question. **Without a terminal and without `--yes` it refuses to change anything**, so a script cannot surprise you. `--yes` takes
the defaults, but the two heaviest changes still have to be asked for by name: `--install-host-driver` and `--make-share-volume`.

When it ends it prints the address of Veritmo, the **access token** (shown only then; it stays in `/etc/veritmo/env` inside the container), the address of the
page that manages the install, and **how to undo each thing it did**:

```
Veritmo is running in the container 101.
  Address:    http://192.168.1.77:4666/
  Manage it:  http://192.168.1.77:4666/setup/?t=<the token>
```

It needs a published release of Veritmo that has the Linux archive (`veritmo-<version>-linux-x64.tar.gz` with its `.sha256`; `--release vX.Y.Z` chooses one) or the
address of one that you keep (`--archive-url`, for a mirror or a fork). The archive is checked against its SHA-256 before it is unpacked.

## What it will and will not change on your host

| It always | Only if you say yes |
|---|---|
| Creates one container, and adds the lines of its card and its mounts to that container's own file in `/etc/pve/lxc/` | Installs the NVIDIA driver on the host (and blocks `nouveau`) |
| Writes a log of everything it did (`/var/log/veritmo-lxc.log`) | Makes an LVM-thin volume for the models and what is generated, formats it and adds it to `/etc/fstab` |
| Copies every file it edits before editing it (`<file>.veritmo-bak-<date>`) | Changes the owner of a shared folder (`--fix-permissions`: the folder only, never what is in it) |

It **never** touches a card that belongs to a virtual machine, never changes an existing container or VM, never deletes anything, and never creates a shared folder you
named (they are mounts you arranged: it checks them and says if they cannot work).

## The NVIDIA card

It lists the NVIDIA cards and says whose each one is: *free*, *used by the host's driver*, *reserved for passthrough (vfio)*, or *belongs to virtual machine N*. A card
of a virtual machine is never given to the container; with two cards, one can stay in the VM and the other go to the container, and the script finds the free one.

If the free card has no driver on the host, it offers to install one. This is the most invasive thing it does, so it tells you what it involves (a kernel module
compiled on your host, a few minutes) and waits for a yes. Before it installs anything it checks, in this order:

- **Secure Boot.** If it is on, the kernel loads only signed modules and the one that gets compiled is not, so it would not work: it says so and stops, having changed
  nothing (or goes on with no card, if you did not ask for one).
- **That the driver supports your card.** A driver can compile and install perfectly and still refuse the card when it starts. The script reads NVIDIA's list of
  supported cards for each candidate version, looks for your card's PCI id (an RTX 5060 Ti is `10de:2d04`), and installs nothing if none supports it.
- **That the version builds with your kernel.** It starts from the oldest branch that does (580 for kernel 6.17 and every 7.x), so a new Proxmox kernel does not
  get a driver that cannot compile. `--nvidia-driver VER` chooses another.
- **That the system's package sources are consistent**, if it has to install build tools: sources that name another Debian than the one you run would mix two
  versions, and it stops before that.

The driver is NVIDIA's own installer, **with the open kernel modules** (the only ones that support Blackwell cards such as the RTX 50 series) and DKMS, so it is
rebuilt on its own when the kernel changes. The module is loaded straight away: no reboot, and a card that a virtual machine has is not affected (the driver
leaves cards that vfio has already claimed alone, and the script asks the system to let vfio go first).

Then the container gets that card **by its device number**, not by the order `nvidia-smi` lists them (the two do not always agree), and **inside the container the NVIDIA
userland of exactly the same version**, with no kernel module. A different version stops CUDA with `Failed to initialize NVML: Driver/library version mismatch`, so
**after you upgrade the driver of the host**, bring the container to the same version:

```bash
bash veritmo-lxc.sh --update-gpu --id 101
```

The card is shared, not divided: its memory is the same for every container that uses it, so Veritmo, Ollama and the rest compete for it.

## Secure Boot

If the card is to go to the container, **Secure Boot has to be off, or the driver's module has to be signed**. It is the most likely thing to stop a card from working on Proxmox, so the
script looks for it before it touches anything and, if it finds it, prints these steps.

**What it is.** Secure Boot is a setting of the **physical machine's** firmware (the BIOS/UEFI menu of the motherboard, which you reach by pressing a key at power-on). With it on, the
kernel is *locked down* and loads only modules signed with a key it trusts. Proxmox's own kernel is signed, but the NVIDIA module is built on your host, so it is not, and the kernel
refuses it. It is **not** the option called "BIOS" that Proxmox shows for each virtual machine (OVMF or SeaBIOS): that is the virtual machine's own firmware, with its own Secure Boot keys
(`efidisk0 ... pre-enrolled-keys=1`), and nothing you do to the host's changes it.

**How to know whether you have it.** Any of these says so:

```bash
mokutil --sb-state                      # SecureBoot enabled / SecureBoot disabled
dmesg | grep -i "secure boot"           # "secureboot: Secure boot enabled" and "Kernel is locked down from EFI Secure Boot mode"
```

**A. Turn it off (the simplest, and what most Proxmox GPU guides do).**

1. Reboot the host and enter the BIOS/UEFI (usually `Del` or `F2` as it starts).
2. Find *Secure Boot* (under *Security* or *Boot*) and set it to *Disabled*. On some boards you must first change its mode to *Custom*.
3. Save, boot Proxmox again and check `mokutil --sb-state`: it must say `SecureBoot disabled`.
4. Run the script again.

Rebooting stops every virtual machine and container that is running. **The setting belongs to the machine, not to an operating system**: if you have more than one installed, turning it off for
one turns it off for all. If you turned it off before and it is on again, something put it back: a BIOS update or a reset of its settings (the factory value is often *enabled*), restoring the
factory Secure Boot keys, or an option like *OS Type* / *Windows OS Configuration* set to *Windows UEFI Mode* (on MSI boards it forces Secure Boot on; *Other OS* turns it off). Look at those
as well as the Secure Boot switch, and check `mokutil --sb-state` after the next reboot. What you give up: the protection that Secure Boot and the kernel lockdown give against unsigned code at boot. It does
not change the settings of your virtual machines.

**B. Keep Secure Boot and sign the module.** [Proxmox documents this](https://pve.proxmox.com/wiki/Secure_Boot_Setup) for DKMS modules. It takes:

1. A signing key (a *MOK*, machine owner key): DKMS makes a pair in `/var/lib/dkms/mok.key` and `mok.pub`.
2. NVIDIA's DKMS to sign with it, which it [does not do by default](https://forums.developer.nvidia.com/t/unexpected-driver-behavior-secure-boot-blocks-drivers-or-primary-display-freezes/334350)
   (the key is named in `/etc/dkms/framework.conf`, or given to NVIDIA's installer), and every module the driver loads has to be signed.
3. Enrolling the public key in the firmware: `mokutil --import /var/lib/dkms/mok.pub`, which asks for a one-time password.
4. A reboot **with the console in front** (monitor and keyboard, or IPMI/KVM): a blue screen (MokManager) appears for a few seconds and you choose *Enroll MOK*, *Continue*, *Yes* and type
   the password. If the time runs out the key is not enrolled and nothing breaks, but you start again from step 3.

What it costs: the private key lives on the host's disk (anybody with root could sign a module, which is still better than having Secure Boot off); a BIOS update or a reset of its
settings [can wipe the enrolled keys](https://gist.github.com/lijikun/22be09ec9b178e745758a29c7a147cc9), and the driver stops loading until you enroll again (the host still boots);
there are [reports of signed modules still being refused](https://forums.almalinux.org/t/nvidia-smi-failed-unable-to-communicate-with-the-nvidia-driver-on-almalinux-10-1-rtx-4000-blackwell/7204)
on some systems; and the kernel stays locked down. It makes sense when a policy requires Secure Boot. **The script does not do this yet**, and it has not been tried with a Blackwell
card on a 7.x kernel.

**C. Go without the card for now.** `bash veritmo-lxc.sh --gpu none` makes the container on the CPU: everything else (the shared folders, the service, the page that manages it) works the
same. When Secure Boot is off, run the script again with `--install-host-driver` (it makes another container: delete the first with `pct destroy <id>`).

## Shared folders

`--share-models /tank/veritmo/models` makes `models/` of the install a link to that folder before anything is downloaded, so the models are written there and never
copied; the room for them is measured there and the room for the programs in the container. `--share-media /tank/veritmo/media` keeps the projects (what is
generated) there. Both are mounted with `backup=0`, so a Proxmox backup of the container does not copy hundreds of GB: back those folders up as you back up the
rest of your storage.

**If you have no folders**, in a terminal it offers to make a volume for them in your LVM-thin pool: a size (up to 400 GB, and never more than 70 % of what is free),
formatted as ext4, mounted at `/mnt/veritmo`, with an entry in `fstab` that does not stop the boot if it fails. `--make-share-volume 400G` asks for it without a
terminal. A thin volume takes only what is written, but a pool that fills up takes the other things on it down: that is why the size is a cap and `fstrim` is
scheduled to give back what you delete. Without a pool, the container keeps the models inside, and needs a bigger `--disk`.

**Who may write in a folder you named.** This is the part that most often goes wrong. In an **unprivileged** container (the default) the root of the container is not
the root of the host: it is a high user id, `100000` unless your `/etc/subuid` says otherwise. A folder of the host that belongs to another user cannot be written
from inside. The script looks at it before it creates the container, tells you, with the exact command, and changes nothing:

```
chown 100000:100000 /tank/veritmo/models
```

`--fix-permissions` runs that for you, **on the folder only**, never on what is inside it, and only for a folder that is not a network share. Three other ways out:

- **A network share (NFS, CIFS).** The server decides who may write, not the host, so a `chown` on the host does nothing. Map it on the server: for NFS, export with
  `all_squash,anonuid=100000,anongid=100000`. The script recognises these folders and says so.
- **`--privileged`.** The root of the container is the root of the host: no ownership to change, and less isolation. It is the way out when the ids cannot be made to agree.
- **A folder everybody can write.** It works, and it is the least careful.

**Several containers can use the same models folder.** Install them one after the other: two installs downloading the same model at the same time do not coordinate.
**Uninstalling one never deletes the shared models** (the install records that they are shared, and its uninstall plan says that they stay): another container may
need them. To free the space, delete them from the folder yourself.

## The windows, the password and the network

In a terminal, if `whiptail` is there (Proxmox has it), the script asks in coloured windows; without it, or with `--plain`, the same questions in plain text. Nothing is changed
until you have seen the whole plan in a window and said yes; cancelling any window changes nothing.

- **The password of root** (typed twice, or left empty and the script makes one and says it once at the end). It is put in with a file that only root can read, never in a command line,
  and never in the log. `--root-password-file FILE` (or `VERITMO_ROOT_PASSWORD`) gives it without questions.
- **SSH**, in a window of its own: with a user with sudo and a password (recommended), with a public key (safer: you paste it, and it goes to root and to the user), with root and a password (less safe; Ubuntu blocks it by default), or none (only the Proxmox console). `--ssh`, `--no-ssh`, `--ssh-key-file FILE` and `--ssh-root-password` for scripts. The banner and the summary show the `ssh` command to use.
- **A user with sudo**, if you want one (`--user NAME`, `--user-password-file FILE`). It matters for SSH: root cannot log in by SSH with a password (Ubuntu's default), a user can.
  Without one, you get in with `pct enter <id>` or the console of Proxmox.
- **The storage** for the container's disk, when the host has more than one that holds containers (`--storage NAME` to give it): the window shows each with its free room.
- **The address**: automatic (DHCP) or a fixed one with its gateway (`--ip`, `--gw`). *Custom* mode also asks the name, cores, memory, disk, bridge, DNS and the isolation:
  *unprivileged* (the root of the container is not the root of the host, so someone escaping the container does not rule the server: recommended) or *privileged*.
- **Starting with the host**: asked in a window (`--no-onboot` for scripts). It is the normal thing for a service; if you switch the machine on for other things (games, other virtual machines) say no and start it yourself with `pct start <id>`. It can be changed later with `pct set <id> --onboot 0|1`.
- **The card**: a window lists the free cards and *None*; the ones a virtual machine owns are named and cannot be chosen, even when you have only one free.
- **Where the models and what is generated go**, each by itself: a new volume of this Proxmox, **a folder of this host** (a disk, a mount, a NAS you already mounted), **a NAS over NFS**
  or **a Samba/SMB network folder** that the script mounts for you (`--mount-models nfs:SERVER:/export` or `smb://SERVER/share`, `--smb-credentials FILE`; an `/etc/fstab` line with
  a copy first), or inside the container. For SMB the files are given to the container's root; for NFS the server decides who may write (see the shared folders).

The first link, **Veritmo (the app)**, is `http://<ip>:4666/?t=<token>`: the server itself saves the token in the browser and takes you to the app, already connected, with no connection window (the token is 24 characters long, so the link is short enough to click). (Typing the plain address `http://<ip>:4666/` in another browser makes the app ask for the token, and leave the address empty.)

When you log in to the container (console or SSH) a banner shows **both pages**: `http://<ip>:4666/` (Veritmo) and `http://<ip>:4666/setup/?t=<token>` (install and manage), whether the
service is running, the card, the OS, the name and the IP. The script prints the same at the end. The usual Ubuntu texts are moved to `/etc/update-motd.d.disabled` (move them back to get them again). To put the banner in a container made earlier: `bash veritmo-lxc.sh --update-banner --id <id>`.

## The options

`bash veritmo-lxc.sh --help` has them all. The ones people change:

| Option | What | Default |
|---|---|---|
| `--id`, `--hostname`, `--storage` | The container and where its disk is | next free id, `veritmo`, the first storage that holds containers |
| `--disk`, `--cores`, `--memory` | Size | 16 GB, 4 cores, 8192 MB |
| `--bridge`, `--vlan`, `--ip`, `--gw`, `--dns` | Network | `vmbr0`, DHCP |
| `--gpu auto\|nvidia\|none`, `--gpu-device 0000:81:00.0` | The card | `auto`: a free one if there is one |
| `--install-host-driver`, `--nvidia-driver VER` | Allow the driver on the host; choose its version | not allowed; one that supports your card and kernel |
| `--share-models`, `--share-media` | Folders of the host | a volume offered, or inside the container |
| `--make-share-volume SIZE`, `--share-mount` | Make the volume | not made, mounted at `/mnt/veritmo` |
| `--features` | What to install: `essential`, `all`, or ids | `essential` |
| `--release`, `--archive-url` | Which Veritmo | the latest release |
| `--privileged`, `--fix-permissions` | See the shared folders | unprivileged, nothing changed |
| `--root-password-file`, `--user`, `--user-password-file`, `--plain` | The root password, an extra user with sudo, plain text instead of windows | asked in a window |
| `--mount-models`, `--mount-media`, `--smb-credentials` | Network folders (NFS, SMB) mounted for you | none |
| `--yes`, `--dry-run`, `--lang` | No questions; print only; language | ask; do it; the system's |

**How much memory and disk.** The container's memory limit is the RAM Veritmo works with: `veritmo machine` inside reports it, and the server does not add a second limit of
its own. Give it what the models you will use need (see [the table of what runs with how much memory](INSTALL.md#what-runs-with-how-much-video-memory)): a model is copied to RAM
as well as to the card while it loads.

## Managing it

The page that manages the install is served by Veritmo itself at `http://<address>:4666/setup/?t=<token>`: what is installed and what it takes, the tier of the machine,
adding features, the speed tests. It asks for the same token as the API. It **cannot remove the install that serves it** (that would switch the page off): uninstall from
the dashboard or from the container's terminal.

From the host:

```bash
pct exec 101 -- /opt/veritmo-program/veritmo service status      # how it is doing
pct exec 101 -- systemctl restart veritmo                         # restart it
```

Veritmo starts with the container and restarts itself if it fails. The program is in `/opt/veritmo-program` and the install (its database, `bin/`, the `models` link) in
`/opt/veritmo`. **Updating Veritmo** is not automated: unpack a newer release's archive over `/opt/veritmo-program` and restart the service (it brings its database up to date
on start); `veritmo setup --unattended --dir /opt/veritmo` again adds what the new version offers.

## Backups

A backup or a snapshot of the container holds the system, the program and the database of the install: small, as the container is light. The shared folders are **not** in it
(that is on purpose): they are yours to back up. The access token is in the container (`/etc/veritmo/env`).

## Undoing it

The script ends by printing how to undo what it did, and the log (`/var/log/veritmo-lxc.log`) lists it:

- **The container:** `pct stop <id> && pct destroy <id>`. The shared folders are not deleted.
- **The volume it made:** unmount it, delete its line in `/etc/fstab` and `lvremove` it.
- **The driver on the host:** `nvidia-installer --uninstall`, delete the three files `veritmo-nvidia.*` it wrote in `/etc/modprobe.d`, `/etc/modules-load.d` and `/etc/udev/rules.d`, and
  `update-initramfs -u -k all`. A copy of any file it replaced is next to it as `.veritmo-bak-<date>`.

## If something goes wrong

| What you see | Why, and what to do |
|---|---|
| `Secure Boot is on` | The driver's module would be refused. Turn it off in the physical machine's BIOS/UEFI, or sign the module, or use `--gpu none`: see [Secure Boot](#secure-boot). Nothing was changed. |
| `no NVIDIA version … supports your card` | No driver of the branch your kernel needs lists your card: try `--nvidia-driver VER`, or `--gpu none`. Nothing was installed. |
| `the apt sources name another Debian` | Your `/etc/apt` mixes releases (a leftover `bookworm` on a Debian 13 system): fix it first. |
| `the container cannot write in /mnt/…` | The folder of the host belongs to another user than the container's root. See [who may write](#shared-folders). |
| `Driver/library version mismatch` | The host's driver changed after the container was made: `--update-gpu`. |
| The container has no network | The bridge, the gateway or the DNS: `--bridge`, `--ip` with `--gw`, `--dns`. |
| `the container N already exists` | Choose another `--id`; it never touches an existing one. |
| The server asks for a token on `/setup/` | That is by design: open it as `/setup/?t=<token>`. |

## What has and has not been tried

The pieces were tried on their own, on Linux: the installation without a screen, the service with systemd (restart after a kill, token kept), the page at `/setup/` behind
the token (with a real browser), the shared folders (models and what is generated) and the memory limit of a cgroup. The script was tried with `--dry-run` and against a
**simulated Proxmox** that reproduces a machine with a free card next to a card that a virtual machine owns, a vfio-bound card, Secure Boot on, a driver that does not
support the card, apt sources of another Debian, folders with the wrong owner and a pool with and without room.

**It has been run on a real Proxmox host**, the one of the person who wrote it: Proxmox VE 9.2, kernel 7.0.6, an RTX 5060 Ti (Blackwell) next to an RTX 4070 that a virtual machine owns, Secure Boot turned off in the board's firmware. The driver (580.196.11, open modules and DKMS) compiled, the card reached the container and `nvidia-smi` inside showed it, the shared volume, the service, the login banner and the short link to the app worked. **Still to confirm on real hardware:** a privileged container, network folders (NFS and SMB), SSH with a key, keeping Secure Boot with a signed module (option B above), and a card that is not Blackwell. A report of what happened on yours is welcome.

It was written with the NVIDIA documentation and with what other Proxmox tools do as reference, ProxMenux above all: see [the thanks](THANKS.md).
