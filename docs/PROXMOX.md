# Veritmo in a Proxmox container

[← Back to the README](../README.md) · [Versión en español](PROXMOX.es.md)

Many people who run Proxmox prefer an LXC container to a virtual machine or to Docker: it starts at once, shares the host's memory and disk, is backed up and
snapshotted like any other guest, and, unlike a VM with the card passed through, **several containers can use the same NVIDIA card** (Veritmo, Ollama, a media
server). `scripts/proxmox/veritmo-lxc.sh` makes one, and it is written for someone who knows nothing about GPUs, drivers or LVM: it **looks at your machine,
tells you what it found, proposes, and asks before it changes anything**.

It makes a **light** container: the system and the program. It starts it and **gives you the address of its `/setup/` page and a key**: what to install, the licences and
the downloads are chosen there, on port 4666, and when it ends that same port serves the dashboard (`--features essential` installs from the script instead). The
container keeps the program, the engines and the database. The heavy things live in **folders outside it**, mounted into it: the models (most of the weight) and what
Veritmo generates (videos, music, pictures, which grow with use). They are not copied into the container, they survive it and several containers can use the same models.

## The command

Run it on the Proxmox host, as root, in a terminal. Read it first (it is a shell script that creates guests and, if you let it, installs a driver):

```bash
curl -fsSLO https://raw.githubusercontent.com/privadosIA/veritmo/main/scripts/proxmox/veritmo-lxc.sh
bash veritmo-lxc.sh --dry-run        # looks at the machine and prints everything it would do; does none of it
bash veritmo-lxc.sh                  # the same, guided: it asks, and acts only when you say yes
```

It speaks Spanish or English according to the system (`--lang es|en` to choose). In a terminal it shows what it found and asks the few things that matter:

```
# the graphics cards of this machine
  0000:00:02.0  Intel Graphics — free: Proxmox goes on using it for its screen and the container shares it · integrated: it uses the machine's memory
  0000:02:00.0  GeForce RTX 4070 — belongs to virtual machine 100: left alone · memory unknown
  0000:81:00.0  GeForce RTX 5060 Ti — free: nobody uses it · memory unknown
  (what virtual machine 100 would lose, and the steps to free the card)
# this is what I will do on the host
  - install NVIDIA driver 580.126.09 on the host (open modules, DKMS), block nouveau and load the module at boot
  - use the folder /mnt/pve/nas/veritmo-models (made when it is not there; nothing else is touched)
  - create container 101 (16 GB disk, 4 cores, 12288 MB) and start it with the host
  - give it the card GeForce RTX 5060 Ti (that one only)
  ...
  - put only the program inside, as a service: the rest is installed on its /setup/ page
Go ahead? [y/N]
```

Nothing is changed before that question. **Without a terminal and without `--yes` it refuses to change anything**, so a script cannot surprise you. `--yes` takes
the defaults, but the two heaviest changes still have to be asked for by name: `--install-host-driver` and `--make-share-volume`.

When it ends it checks that the server answers and prints the address of the `/setup/` page, the **key** (the access token; it stays in `/etc/veritmo/env` inside the
container) and **how to undo each thing it did**:

```
Done! The program is running in the container 101. The rest (choosing, accepting licences, downloading) is done on its page:
  Install and manage:   http://192.168.1.77:4666/setup/
  Veritmo (the app, once done): http://192.168.1.77:4666/

  ACCESS KEY (do not share it: it gives full access to Veritmo; the page asks for it the first time):
      <the key>
```

The addresses carry no key (an address with the key in it ends up pasted into chats and tickets): the key is printed once, apart, with the warning not to share it.

It needs a published release of Veritmo that has the Linux archive (`veritmo-<version>-linux-x64.tar.gz` with its `.sha256`; `--release vX.Y.Z` chooses one) or the
address of one that you keep (`--archive-url`, for a mirror or a fork). The archive is checked against its SHA-256 before it is unpacked.

## What it will and will not change on your host

While it works, each step of the real run says where it is ("Step 3 of 8"), what it downloads (the NVIDIA driver is about 350 MB, the build tools about 250 MB) and
how long it takes; the long and noisy output of NVIDIA's installer goes to the log (`/var/log/veritmo-lxc.log`), and only a failure shows its last lines.

| It always | Only if you say yes |
|---|---|
| Creates one container, and adds the lines of its card and its mounts to that container's own file in `/etc/pve/lxc/` | Installs the NVIDIA driver on the host (and blocks `nouveau`) |
| Writes a log of everything it did (`/var/log/veritmo-lxc.log`) | Makes an LVM-thin volume for the models and what is generated, formats it and adds it to `/etc/fstab` |
| Copies every file it edits before editing it (`<file>.veritmo-bak-<date>`) | Changes the owner of a shared folder (`--fix-permissions`: the folder only, never what is in it) |

It **never** touches a card that belongs to a virtual machine, never changes a VM, never deletes anything, and never creates a shared folder you named with
`--share-models`/`--share-media` (they are mounts you arranged: it checks them and says if they cannot work). Inside a network folder it only makes its own two
folders, and it never runs `chown` or `chmod` there. It changes an existing container only when you ask (`--update-gpu`, `--update-banner`).

## The graphics cards

It lists every card (NVIDIA, Intel, AMD) with its memory and whose it is: *free*, *used by the host's driver*, *reserved for passthrough (vfio)*, or *belongs to virtual
machine N* (also when the VM names it through a resource mapping of Proxmox). In a terminal you tick one, several or none; the free NVIDIA ones come ticked.
Without windows: `--gpu auto` (the free NVIDIA ones; the integrated one only when the machine has no NVIDIA card), `--gpu all` (every free card), `--gpu nvidia`,
`--gpu none`, or `--gpu-device ADDRESS`, repeated for several. The memory of an NVIDIA card is only known once the host has its driver.

**A card of a virtual machine** is shown, cannot be ticked and is never touched. The script says which machine has it, what that machine loses without it, and how to
free it: shut the VM down, `qm set <vm> --delete hostpci0`, give the card back to Proxmox (in [ProxMenux](https://github.com/MacRimi/ProxMenux), command `menu`:
*Hardware: GPUs and Coral-TPU* > *Switch GPU Mode (VM <-> LXC)*; or by hand, take its ids out of `options vfio-pci ids=` and run `update-initramfs -u -k all`),
**reboot Proxmox**, and run the script again or `--update-gpu --id <container> --gpu all`.

**The integrated card** (or an Intel or AMD one) goes in through `/dev/dri`: only its render node, with the group it has on the host. The host keeps its driver and its
screen. It is slow for this work and, when integrated, it uses the machine's memory. The container gets the Vulkan loader and Mesa's drivers. With an NVIDIA card too,
the engines use the NVIDIA one and the integrated one does no work: `/setup/` does not offer to pick a card, because nothing would make the engines obey.

If the free card has no driver on the host, it offers to install one. This is the most invasive thing it does, so it tells you what it involves (a kernel module
compiled on your host, a few minutes) and waits for a yes. Before it installs anything it checks, in this order:

- **Secure Boot.** If it is on, the kernel loads only signed modules and the one that gets compiled is not, so it would not work: it says so and stops, having changed
  nothing (or goes on with no NVIDIA card, if you did not ask for one).
- **That the driver supports your cards.** A driver can compile and install perfectly and still refuse the card when it starts. The script reads NVIDIA's list of
  supported cards for each candidate version, looks for the PCI id of each chosen card (an RTX 5060 Ti is `10de:2d04`), and installs nothing if none supports them all.
- **That the version builds with your kernel.** It starts from the oldest branch that does (580 for kernel 6.17 and every 7.x), so a new Proxmox kernel does not
  get a driver that cannot compile. `--nvidia-driver VER` chooses another.
- **That the system's package sources are consistent**, if it has to install build tools: sources that name another Debian than the one you run would mix two
  versions, and it stops before that.

The driver is NVIDIA's own installer, **with the open kernel modules** (the only ones that support Blackwell cards such as the RTX 50 series) and DKMS, so it is
rebuilt on its own when the kernel changes. The module is loaded straight away: no reboot. A card that vfio has claimed is left alone by the driver (the script asks
the system to let vfio go first). A card of a virtual machine that vfio does **not** hold from the boot would be taken by the new driver until the VM starts: the
script says so in the plan.

Then the container gets each card **by its device number**, not by the order `nvidia-smi` lists them (the two do not always agree), and **inside the container the NVIDIA
userland of exactly the same version**, with no kernel module. A different version stops CUDA with `Failed to initialize NVML: Driver/library version mismatch`, so
**after you upgrade the driver of the host**, or after freeing a card (the numbers can change), bring the container up to date. For every case of a changed machine (a card added, a card taken out, Docker) see [When your machine changes](INSTALL.md#when-your-machine-changes):

```bash
bash veritmo-lxc.sh --update-gpu --id 101             # the same cards, with today's numbers and userland
bash veritmo-lxc.sh --update-gpu --id 101 --gpu all   # and every card that is free now
```

It knows which cards the container has from `/etc/veritmo-lxc/<id>.cards` on the host. A card that has gone back to a virtual machine is taken out of the container and
left as it is.

A card is shared, not divided: its memory is the same for every container that uses it, so Veritmo, Ollama and the rest compete for it.

## A card by turns with a virtual machine

A common case: the RTX of the machine you play on is idle most of the day. With `--share-gpu-with-vm VMID` Veritmo can use **that machine's card while the machine is off**, and
the machine keeps it as always (its `hostpci` line is not touched):

```bash
bash veritmo-lxc.sh --share-gpu-with-vm 100 --id 101        # a container that exists (made by this script or by ProxMenux)
bash veritmo-lxc.sh --share-gpu-with-vm 100                 # in the container this run makes
bash veritmo-lxc.sh --stop-sharing-gpu --id 101             # undo it all
```

- **Turning the machine on STOPS Veritmo.** A hook of the machine (its `pre-start`) stops the container, whatever it was generating is cut, and hands the card back to
  `vfio-pci`. If something still holds the card (a process, or `nvidia_drm` carrying Proxmox's screen) it is **not** let go and the machine does not start: it is never forced.
- **Veritmo takes the card when it starts** and the machine is off (a hook of the container). With the machine on it starts with the other cards, never fails for this.
- **In a new install, or with `--resume`**, if the machine is off the script restarts the container at the end so that it takes the card, checks with `nvidia-smi` inside that it sees it, and waits for Veritmo to answer again before it says it is done. If the machine is on it touches nothing and tells you how to take the card later (`pct stop <id> && pct start <id>`). In a container that already exists and is in use it never restarts it: it only says so.
- **Who starts with Proxmox** is asked (`--turn-boot vm|container|keep`): the machine (you start Veritmo), Veritmo (you start the machine), or leave it as it is, which is
  what `--yes` does. Both starting together is harmless: whoever comes second wins and the other is stopped.
- **Memory:** with two cards give the container about 20 GB so that they work at once (`pct set <id> --memory 20480`); the script says it when the container has less.
- Persistence mode is **not** turned on for this card (see below): with it on, the driver would not let go of it. If it had it, it is turned off at once and taken out of the boot unit, and `--stop-sharing-gpu` puts it back. The card is told by its PCI address, never by its number.
- The hooks (snippets of the `local` storage) and the script that hands the card over (`/usr/local/sbin/veritmo-turn`) are written on the host's own disk, never on a network
  folder: root runs them. Nothing in `/etc/modprobe.d` changes, so after Proxmox restarts the card is as the machine's settings say. `--stop-sharing-gpu` puts back the
  start with Proxmox of both, takes the hooks, the script and the device line out, and gives the card back to the machine. `veritmo-turn <conf> status` says who has it.

**When the machine has the only NVIDIA card** (the usual case) the container has no NVIDIA at all, and sharing is not just a device line: the script sets it up completely, with
the machine **off** (if it is on it says so, changes nothing and tells you to turn it off and run it again). It offers to install the driver on the host when there is none
(`--install-host-driver`), takes the card, writes the device files and permissions in the container, installs inside the userland of the host's driver version (not when the
container brings it already, as one made by ProxMenux may), and checks `nvidia-smi` inside. `nvidia` and `nvidia_uvm` are loaded when Proxmox starts, with the card in the
machine, so that `/dev/nvidia-uvm` exists. `--stop-sharing-gpu` removes only what was written for this (its lines in the container, the modules file); the userland inside and
the driver stay, and it says how to remove the one inside.

Its state is in `/etc/veritmo-lxc/turn-<container>.conf`. `--update-gpu` keeps the card by turns.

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

The script looks first at **what Proxmox already has mounted** (NFS and SMB: the mounts, `/etc/fstab`, the storages of `storage.cfg` and `/mnt/pve/*`) and shows, for
each, its server, path, free room, whether the container's user can write there and whether our models are already in it; the one with our models goes first. A NAS
that does not answer is shown as *does not answer* after a few seconds and does not hang the script; one that is not mounted is never written to (that would fill
Proxmox's own disk). After those come a disk of Proxmox (a new volume, or a disk under `/mnt/pve`), mounting another NAS, and inside the container.

In a place you choose it uses **folders of its own, `veritmo-models` and `veritmo-media`**, never the root of the NAS; both can be in the same place, and what is there
already, and its mount, are left as they are. `--folder /mnt/pve/nas` is the way to say it without windows. `--share-models` and `--share-media` still take an exact
folder (the root of a network folder gets the subfolder inside). All are mounted with `backup=0`: **a Proxmox backup of the container does not include them**, so back
them up as you back up the rest of your storage.

The folder for what is generated becomes `MEDIA_DIR` and the models folder `MODELS_DIR` in the service, and `models/` of the install is a link to it, so that what
`/setup/` downloads is written there.

**If you have no folders**, in a terminal it offers to make a volume for them in your LVM-thin pool: a size (up to 400 GB, and never more than 70 % of what is free),
formatted as ext4, mounted at `/mnt/veritmo`, with an entry in `fstab` that does not stop the boot if it fails. `--make-share-volume 400G` asks for it without a
terminal. A thin volume takes only what is written, but a pool that fills up takes the other things on it down: that is why the size is a cap and `fstrim` is
scheduled to give back what you delete. Without a pool, the container keeps the models inside, and needs a bigger `--disk` (or `pct resize <id> rootfs +100G`).

**An old volume and a network folder at the same time.** With `--dry-run` or `--yes` (no windows) nothing is asked, so if the volume `veritmo-share` of an earlier run is there *and*
Proxmox has network folders mounted, the script uses neither and says so: the models go inside the container. Ask for the old volume with `--reuse-share-volume`, or for a
network folder with `--share-models`/`--share-media` (or `--mount-models`/`--mount-media`). The windows with questions only appear without `--dry-run` and `--yes`, in a terminal.

**Who may write.** This is the part that most often goes wrong. In an **unprivileged** container (the default) the root of the container is not the root of the host: it
is a high user id, `100000` unless your `/etc/subuid` says otherwise.

- **A network folder (NFS, SMB).** The server decides who may write, so the script tries it: it writes and removes a small file as that user. If it cannot, it says so
  before making anything. Fix it on the NAS (NFS: export with `all_squash,anonuid=100000,anongid=100000`). An SMB storage that Proxmox mounted gives its files to the
  host's root: let the script mount the share itself (`--mount-models smb://... --mount-media smb://...`), which leaves Proxmox's mount alone.
- **A folder of a local disk.** The script's own subfolders are made and given to the container's root. An exact folder of yours that belongs to another user is not
  changed: it tells you the command (`chown 100000:100000 /tank/veritmo/models`), and `--fix-permissions` runs it, **on the folder only**.
- **`--privileged`.** The root of the container is the root of the host: no ownership to change, and less isolation.

**Several containers can use the same models folder.** Do not let two download the same model at the same time: they do not coordinate. **Uninstalling one never deletes
the shared models**: another container may need them. To free the space, delete them from the folder yourself.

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
- **The cards**: a window with a box for each card that can be given; the ones a virtual machine owns are explained in a window of their own and cannot be ticked.
- **What to install**: only the program (recommended: the rest in `/setup/`), or the essential package from the script.
- **Where the models and what is generated go**: the network folders Proxmox already has first, then a disk of this Proxmox, a folder you type, **a NAS over NFS** or
  **a Samba/SMB network folder** that the script mounts for you (`--mount-models nfs:SERVER:/export` or `smb://SERVER/share`, `--smb-credentials FILE`; an
  `/etc/fstab` line with a copy first), or inside the container. What is generated can go to the same place as the models, in its own folder.

The first link, **Veritmo (the app)**, is `http://<ip>:4666/`: the page asks for the key the first time (leave the address empty) and keeps it in the browser. (A link with the key in it, `http://<ip>:4666/?t=<token>`, still works: the server saves the token and takes you to the app already connected, but the script does not print it that way.)

When you log in to the container (console or SSH) a banner shows **both pages**: `http://<ip>:4666/` (Veritmo) and `http://<ip>:4666/setup/` (install and manage), the key once, apart and with the warning not to share it, whether the
service is running, the card, the OS, the name and the IP. The script prints the same at the end. The usual Ubuntu texts are moved to `/etc/update-motd.d.disabled` (move them back to get them again). To put the banner in a container made earlier: `bash veritmo-lxc.sh --update-banner --id <id>`.

## The options

`bash veritmo-lxc.sh --help` has them all. The ones people change:

| Option | What | Default |
|---|---|---|
| `--id`, `--hostname`, `--storage` | The container and where its disk is | next free id, `veritmo`, the first storage that holds containers |
| `--disk`, `--cores`, `--memory` | Size | 16 GB, 4 cores, memory by cards (below) |
| `--resume N`, `--discard N` | Go on with a container an earlier run left half made, or delete it | asks, if there is one |
| `--bridge`, `--vlan`, `--ip`, `--gw`, `--dns` | Network | `vmbr0`, DHCP |
| `--share-gpu-with-vm VMID`, `--turn-gpu`, `--turn-boot`, `--stop-sharing-gpu` | The card of a virtual machine, by turns (see [above](#a-card-by-turns-with-a-virtual-machine)); undo it | none |
| `--gpu auto\|nvidia\|all\|none`, `--gpu-device 0000:81:00.0` (repeatable) | The cards | `auto`: the free NVIDIA ones; the integrated one if there is no NVIDIA |
| `--install-host-driver`, `--nvidia-driver VER` | Allow the driver on the host; choose its version | not allowed; one that supports your card and kernel |
| `--folder`, `--share-models`, `--share-media` | A place for both (our subfolders), or exact folders of the host | a volume offered, or inside the container |
| `--make-share-volume SIZE`, `--share-mount` | Make the volume | not made, mounted at `/mnt/veritmo` |
| `--reuse-share-volume` | Use the volume `veritmo-share` of an earlier run (with no windows it is not used if Proxmox has network folders) | asked in a window, or used when there is no network folder |
| `--program-only`, `--features` | Only the program, or install `essential`, `all` or ids from here | only the program |
| `--release`, `--archive-url` | Which Veritmo | the latest release |
| `--privileged`, `--fix-permissions` | See the shared folders | unprivileged, nothing changed |
| `--root-password-file`, `--user`, `--user-password-file`, `--plain` | The root password, an extra user with sudo, plain text instead of windows | asked in a window |
| `--mount-models`, `--mount-media`, `--smb-credentials` | Network folders (NFS, SMB) mounted for you | none |
| `--yes`, `--dry-run`, `--lang` | No questions; print only; language | ask; do it; the system's |

**How much memory and disk.** With no `--memory` the script proposes 4 GB for the system, 8 GB for each NVIDIA card and 4 GB for an integrated one (20 GB with two NVIDIA
cards), and keeps a quarter of the server's RAM (4 GB at least) for Proxmox. With less than that the cards take turns instead of working at the same time: a four-scene
video took 2:51 with 8 GB and 1:35 with 20 GB, with two cards. The script says it when the server cannot give what the cards need. The container's memory limit is the RAM Veritmo works with: `veritmo machine` inside reports it, and the server does not add a second limit of
its own. Give it what the models you will use need (see [the table of what runs with how much memory](INSTALL.md#what-runs-with-how-much-video-memory)): a model is copied to RAM
as well as to the card while it loads.

**If it is cut.** Before it makes anything the script checks that the package answers (a few seconds; the host's network, or the machine that serves `--archive-url`),
and once the container has a network it checks again from inside, because the Proxmox firewall can cut only there (the Ubuntu template has no `curl`, so the script puts it in first, with the certificates; if that fails it says so, and it never blames the firewall for it). If a run is cut afterwards, the container stays, marked
with the tag `veritmo-incomplete`, and the script says where it stopped and how to go on (`--resume N`, with the same options) or to start again (`--discard N`; it only deletes
a container with that tag, and never the shared folders). A second run with no option finds it and asks. The tag goes away when the last step is done.

**If the page is slow.** Reading the machine (`/setup/`, the dashboard) asks `nvidia-smi` several times, and with the driver's persistence mode off each call starts the driver
again: seconds in a container. The script turns persistence mode on in the host for the cards it gives the container (and at every boot, with the unit
`veritmo-nvidia-pm.service`), and the server keeps what does not change (names, memory, versions) and asks the free memory only once for a while. To see where the time goes:
`VERITMO_TOKEN=<key> bash scripts/measure-environment.sh` (it needs `curl`), and start the server with `VERITMO_LOG_SMI=1` to have every real call of `nvidia-smi` and its
time in the log.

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
`/opt/veritmo`. **Updating Veritmo** is not automated: unpack a newer release's archive over `/opt/veritmo-program` (`tar -xz --no-same-owner --strip-components=1 -C /opt/veritmo-program -f veritmo-<version>-linux-x64.tar.gz`) and restart the service (it brings its database up to date
on start); what the new version offers is added from `/setup/`.

**The system libraries are not updated by themselves**: neither the Veritmo archive nor `/setup/` touches them, and a container created before they were needed does not have them (Blender lacked `libSM.so.6` and `libICE.so.6` until `libsm6` was installed). The Environment report says it as "it is there, but it does not start", with the library that is missing and the package that brings it, and `/setup/` warns when the install ends. The ones needed today, in one go (the ones already there are left alone), inside the container:

```bash
apt-get update && apt-get install -y --no-install-recommends libnss3 libatk-bridge2.0-0 libcups2 libdrm2 libxkbcommon0 libxcomposite1 libxdamage1 libxfixes3 libxrandr2 libgbm1 libpango-1.0-0 libcairo2 libasound2t64 libsm6
```

## Backups

A backup or a snapshot of the container holds the system, the program and the database of the install: small, as the container is light. The shared folders are **not** in it
(that is on purpose): they are yours to back up. The access token is in the container (`/etc/veritmo/env`).

## Undoing it

The script ends by printing how to undo what it did, and the log (`/var/log/veritmo-lxc.log`) lists it:

- **The container:** `pct stop <id> && pct destroy <id>`. The shared folders are not deleted.
- **The card by turns:** `bash veritmo-lxc.sh --stop-sharing-gpu --id <id>` (the card goes back to the machine; the hooks, the script and the device line go away).
- **The volume it made:** unmount it, delete its line in `/etc/fstab` and `lvremove` it.
- **The driver on the host:** `nvidia-installer --uninstall`, delete the three files `veritmo-nvidia.*` it wrote in `/etc/modprobe.d`, `/etc/modules-load.d` and `/etc/udev/rules.d`, and
  `update-initramfs -u -k all`. A copy of any file it replaced is next to it as `.veritmo-bak-<date>`.

## If something goes wrong

To ask for help, paste the end of `journalctl -u veritmo -n 200 --no-pager` (inside the container: `pct exec 101 -- journalctl -u veritmo -n 200 --no-pager`) and `/var/log/veritmo-lxc.log` of the host. The access key is not in either (the server leaves it out of its address unless its output is a terminal, and the script keeps no key or password in its log); if the container was made by an older version, change the key first: `pct exec 101 -- /opt/veritmo-program/veritmo service token --new`.

| What you see | Why, and what to do |
|---|---|
| `Secure Boot is on` | The driver's module would be refused. Turn it off in the physical machine's BIOS/UEFI, or sign the module, or use `--gpu none`: see [Secure Boot](#secure-boot). Nothing was changed. |
| `no NVIDIA version … supports your card` | No driver of the branch your kernel needs lists your card: try `--nvidia-driver VER`, or `--gpu none`. Nothing was installed. |
| `the apt sources name another Debian` | Your `/etc/apt` mixes releases (a leftover `bookworm` on a Debian 13 system): fix it first. |
| `cannot write in it` / `the container cannot write in /mnt/…` | The container's user may not write in that folder. See [who may write](#shared-folders). |
| `does not answer` | The NAS is off or unreachable: the script gives up after a few seconds instead of hanging. |
| `Driver/library version mismatch` | The host's driver changed after the container was made: `--update-gpu`. |
| The container has no network | The bridge, the gateway or the DNS: `--bridge`, `--ip` with `--gw`, `--dns`. |
| `the container N already exists` | Choose another `--id`; it never touches an existing one. |
| The server asks for a key on `/setup/` | That is by design: the addresses at the end of the script carry no key; the key is shown once, apart, and it stays in `/etc/veritmo/env` inside the container. Do not share it. |
| `another program is using apt` | The script waits (up to 5 minutes) for another `apt`, `dpkg` or the nightly updates to finish; if it stays busy it stops with nothing changed: run it again when it ends. |
| CUDA stops working after a reboot of Proxmox, with the card still seen | The number of `/dev/nvidia-uvm` changed. A unit of the host (`veritmo-lxc-majors.service`) renews it before the containers start; by hand: `/usr/local/sbin/veritmo-majors /etc/veritmo-lxc /etc/pve/lxc /proc/devices`, or `--update-gpu --id N`. |

## What has and has not been tried

The pieces were tried on their own, on Linux: the installation without a screen, the service with systemd (restart after a kill, token kept), the page at `/setup/` behind
the token (with a real browser), the shared folders (models and what is generated) and the memory limit of a cgroup. The script was tried with `--dry-run` and against a
**simulated Proxmox** that reproduces a machine with a free card next to a card that a virtual machine owns, a vfio-bound card, Secure Boot on, a driver that does not
support the card, apt sources of another Debian, folders with the wrong owner and a pool with and without room.

**The card by turns** comes from a script that was tried on the real host (the card of a virtual machine going to Veritmo and back to the machine, and a Proxmox restart). The general version (`--share-gpu-with-vm`) was tried on the real host too, with two NVIDIA cards, on 2026-12-30: the installation, `--resume`, the `/setup/` page, and the card going both ways (the machine starts, Veritmo lets go of the card, and later it takes it back). **Not tried for real:** a container made with ProxMenux, and a machine with a single NVIDIA card.

**An earlier version has been run on a real Proxmox host**, the one of the person who wrote it: Proxmox VE 9.2, kernel 7.0.6, an RTX 5060 Ti (Blackwell) next to an RTX 4070 that a virtual machine owns, Secure Boot turned off in the board's firmware. The driver (580.196.11, open modules and DKMS) compiled, the card reached the container and `nvidia-smi` inside showed it, the shared volume, the service, the login banner and the short link to the app worked. **Only tried against the simulated Proxmox, still to confirm on real hardware:** several cards, the integrated card through `/dev/dri`, the network folders (detection, NFS and SMB), installing only the program, `--update-gpu` changing cards, a privileged container, SSH with a key, keeping Secure Boot with a signed module (option B above), and a card that is not Blackwell. A report of what happened on yours is welcome.

It was written with the NVIDIA documentation and with what other Proxmox tools do as reference, ProxMenux above all: see [the thanks](THANKS.md).

**Folders.** `--models-dir` and `--media-dir` give the first folders; once the container runs, what is chosen in the panel or with `veritmo folders` is the choice and beats them. Only folders the container sees count: the check gives the `pct set N -mpX …` line that mounts one.
