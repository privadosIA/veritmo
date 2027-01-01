#!/usr/bin/env bash
# scripts/proxmox/veritmo-lxc.sh
#
# Veritmo in a Proxmox container, for someone who knows nothing about GPUs, drivers or LVM. Run it on the Proxmox VE host, as root, in a terminal:
#
#   bash veritmo-lxc.sh                 # guided, in coloured windows: looks at the machine, asks (password, network, card...), shows the plan, and only then changes anything
#   bash veritmo-lxc.sh --dry-run       # the same, and it only prints what it would do
#   bash veritmo-lxc.sh --yes           # no questions: the defaults, for scripts (it still never installs a host driver without --install-host-driver)
#
# It makes a light Ubuntu 24.04 container, puts the program in it, starts it and gives you the address of its /setup/ page and a key: what to install, the
# licences and the downloads are chosen there (--features installs from here instead). The container keeps the program, the engines and the database; the heavy things live
# outside it, in folders of the host mounted into the container: the models and what Veritmo generates. It offers first the network folders Proxmox already has
# mounted (NFS, SMB), and uses its own subfolders there, veritmo-models and veritmo-media. If you have none, it offers to make a volume for them.
# It shows every graphics card: the NVIDIA ones that no virtual machine uses go to the container (it offers to install the driver on the host), and an
# integrated one (Intel, AMD) can go too, through /dev/dri, without taking the screen away from Proxmox. A card of a virtual machine is never touched.
#
# Thanks to ProxMenux (https://github.com/MacRimi/ProxMenux), whose guided menus showed how this should feel, and to Jonatan Castro (https://www.jonatancastro.com/),
# who taught us to use it. No code was copied (it is GPL-3.0, this is Apache-2.0): see docs/THANKS.md.
#
# What it changes on the host is said before it does it, saved in a log (/var/log/veritmo-lxc.log), and every file it edits is copied first. At the end it
# says how to undo each thing.
#
# Options (everything has a default; --help shows them)
#   --lang es|en            language of what it says (default: the system's)
#   --yes                   do not ask: take the defaults
#   --dry-run               print what would be done, and do nothing
#   --id N / --hostname NAME / --storage NAME / --disk GB (16) / --cores N (4)
#   --memory MB             memory of the container (default: 4 GB for the system, 8 GB for each NVIDIA card and 4 GB for an integrated one, leaving the host a quarter of its RAM)
#   --bridge NAME / --vlan TAG / --ip CIDR|dhcp / --gw ADDRESS / --dns ADDRESS
#   --gpu auto|nvidia|all|none  (default auto: the free NVIDIA cards; with no NVIDIA in the machine, the integrated one; all: every free card)
#   --gpu-device PCI        a given card, like 0000:81:00.0; repeat it for several
#   --install-host-driver   allow installing the NVIDIA driver on the host when the free card has none
#   --nvidia-driver VER     the driver version to install on the host (default: one that supports your card and your kernel, checked first)
#   --folder DIR            a place of the host (a mounted NAS, a disk): the models go to DIR/veritmo-models and what is generated to DIR/veritmo-media
#   --share-models HOST[:CT]  / --share-media HOST[:CT]    folders of the host for the models and for what is generated (CT defaults to /mnt/veritmo-models, /mnt/veritmo-media);
#                           the root of a network folder is never used as it is: the subfolder goes inside
#   --mount-models SPEC / --mount-media SPEC   a network folder, mounted on the host for you: nfs:SERVER:/export  or  smb://SERVER/share[/sub]   (smb: --smb-credentials FILE, with username= and password= lines)
#   --make-share-volume SIZE  make an LVM-thin volume of SIZE (400G) for both, mounted at --share-mount (default /mnt/veritmo)
#   --reuse-share-volume      use the volume veritmo-share of an earlier run (with no windows it is not used if Proxmox has network folders mounted: you choose)
#   --root-password-file F  the file whose first line is the root password of the container (or VERITMO_ROOT_PASSWORD); with none, you are asked, and with --yes one is made
#   --user NAME             also make this user, with sudo (SSH with a password only works for such a user: root cannot log in by SSH with one)   --user-password-file F
#   --ssh                   turn on SSH in the container (a server you reach from another machine); --no-ssh does not
#   --ssh-key-file FILE     a public key (id_ed25519.pub) that may log in, as root and as the --user
#   --ssh-root-password     also let root log in by SSH with a password (less safe; Ubuntu blocks it by default)
#   --no-onboot             do not start the container when the host starts (--onboot, the default, does)
#   --plain                 no coloured windows: questions in plain text (it also falls back to that when whiptail is not there)
#   --fix-permissions       make the container's root own the shared folders (the folder itself, never what is in it)
#   --privileged            a privileged container: its root is the host's root (no ownership to fix; less isolation)
#   --release vX.Y.Z|latest / --archive-url URL
#   --program-only          install only the program and finish with the address of /setup/ and its key (the default, and what the guided mode proposes)
#   --features essential|all|ids   install those features now, with no page, instead
#   --addr HOST:PORT        where the server listens inside (default 0.0.0.0:4666)
#   --resume N              go on with the container N that an earlier run left half made (it carries the tag veritmo-incomplete until the run finishes)
#   --discard N             delete that half-made container (never one that is not marked as such)
#   --share-gpu-with-vm VMID  the NVIDIA card of that virtual machine works for Veritmo too, by turns: only while the machine is off. With --id N of a container that
#                           exists (made by this script or by ProxMenux) it is set up there; without it, in the container this run makes. Turning the machine on STOPS Veritmo
#   --turn-gpu PCI          which card, when the machine has several NVIDIA ones (like 0000:02:00.0)
#   --turn-boot vm|container|keep  who starts with Proxmox: the machine (Veritmo is started by you), Veritmo, or leave it as it is (default; the window asks)
#   --stop-sharing-gpu --id N  undo --share-gpu-with-vm: the card goes back to the machine, and the hooks, the script and the device line are removed
#   --update-banner --id N  put the login banner (the two pages, the card, the IP) in an existing container
#   --update-gpu --id N     after a driver upgrade of the host: bring the container's NVIDIA userland to the same version (and its device numbers to those of
#                           now). With --gpu all or --gpu-device it also changes which cards the container has
set -euo pipefail

# --- language ---------------------------------------------------------------------------------------------------------------------------------------------
UI=en
case "${VERITMO_LANG:-${LC_ALL:-${LANG:-}}}" in es*) UI=es ;; esac
for ((i = 1; i <= $#; i++)); do
    if [[ "${!i}" == --lang ]]; then j=$((i + 1)); UI="${!j:-en}"; fi
    if [[ "${!i}" == --lang=* ]]; then UI="${!i#--lang=}"; fi
done
[[ "$UI" == es || "$UI" == en ]] || { echo "veritmo-lxc: --lang is es or en" >&2; exit 2; }
m() { if [[ "$UI" == es ]]; then printf '%s' "$1"; else printf '%s' "$2"; fi; }
say() { printf '%s\n' "$(m "$1" "$2")"; }
# The steps of the doing part are numbered ("Step 3 of 8"): the total comes from running that part once as a dry run, only counting (see count_steps)
STEP_N=0; STEP_TOTAL=0
step() {
    if [[ "${COUNTING:-0}" == 1 ]]; then echo '@@STEP'; return 0; fi
    LAST_STEP="$(m "$1" "$2")"
    if (( STEP_TOTAL > 0 )); then
        STEP_N=$((STEP_N + 1)); (( STEP_N <= STEP_TOTAL )) || STEP_TOTAL=$STEP_N
        printf '# %s: %s\n' "$(m "Paso $STEP_N de $STEP_TOTAL" "Step $STEP_N of $STEP_TOTAL")" "$LAST_STEP"
    else printf '# %s\n' "$LAST_STEP"; fi
}
note() { printf '  %s\n' "$(m "$1" "$2")"; }
die() { printf 'veritmo-lxc: %s\n' "$(m "$1" "$2")" >&2; exit 1; }
usage_error() { printf 'veritmo-lxc: %s\n' "$(m "$1" "$2")" >&2; printf '%s\n' "$(m "mira: bash $0 --help" "see: bash $0 --help")" >&2; exit 2; }
usage() { sed -n '2,/^set -euo/p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//'; }

# --- the options ------------------------------------------------------------------------------------------------------------------------------------------
ID=""; CT_HOSTNAME=veritmo; STORAGE=""; TEMPLATE_STORAGE=local; TEMPLATE=""; DISK=16; CORES=4; MEMORY=8192; MEMORY_GIVEN=0
TURN_CARDS=""; TURN_VM=""; TURN_GPU=""; TURN_BOOT=""; TURN_ADDR=""; TURN_NAME=""; TURN_DRV=""; TURN_REC=""; TURN_VMNAME=""; STOP_SHARE=0; RESUME=0; RESUME_ID=""; DISCARD=""; CREATED=0; FINISHED=0; LAST_STEP=""; PKG_URL=""; WIZ_MODE=quick; HOST_RAM_MB=""
BRIDGE=vmbr0; VLAN=""; IP=dhcp; GW=""; DNS=""; GPU=auto; GPU_DEVICES=(); RELEASE=latest; ARCHIVE_URL=""; FEATURES=""; PROGRAM_ONLY=0; ADDR=0.0.0.0:4666
SHARE_MODELS=""; SHARE_MEDIA=""; FOLDER=""; MAKE_VOLUME=""; SHARE_MOUNT=/mnt/veritmo; FIX_PERMISSIONS=0; PRIVILEGED=0; UPDATE_GPU=0
INSTALL_HOST_DRIVER=0; NVIDIA_DRIVER=""; DRY=0; YES=0
ROOT_PW_FILE=""; SUDO_NAME=""; SUDO_PW_FILE=""; PLAIN=0; UPDATE_BANNER=0; ONBOOT=1; ONBOOT_GIVEN=0; SSH=0; SSH_GIVEN=0; SSH_KEY_FILE=""; SSH_KEY=""; ROOT_SSH_PW=0; ROOT_PASSWORD="${VERITMO_ROOT_PASSWORD:-}"; SUDO_PASSWORD="${VERITMO_USER_PASSWORD:-}"; GEN_ROOT=0; GEN_SUDO=0
NET_GIVEN=0; NAME_GIVEN=0
REUSE=0; WANT_REUSE=0; POOL_PICK=""; NET_MODELS=""; NET_MEDIA=""; SMB_CRED=""; SMB_USER=""; SMB_PASS=""; NAS_MOUNT="${VERITMO_NAS_MOUNT:-/mnt/veritmo-nas}"; WANT_VOLUME=0; SHARE_ASKED=0
MODELS_SUB=veritmo-models; MEDIA_SUB=veritmo-media # our own folders inside a place that is shared with other things
SM_SUB=0; SD_SUB=0; VOL_MODELS=1; VOL_MEDIA=1; VOL_DIRS=(); FOUND=""
BASE_URL="${VERITMO_RELEASES_URL:-https://github.com/privadosIA/veritmo/releases}"
NVIDIA_URL="${VERITMO_NVIDIA_URL:-https://download.nvidia.com/XFree86/Linux-x86_64}"
PROGRAM_DIR=/opt/veritmo-program; INSTALL_DIR=/opt/veritmo
# where the host keeps what this touches (variables, so that the tests use a folder of their own)
ETC="${VERITMO_ETC:-/etc}"; PVE_LXC_DIR="${VERITMO_PVE_LXC:-/etc/pve/lxc}"; QEMU_DIR="${VERITMO_QEMU_DIR:-/etc/pve/qemu-server}"
SYSFS_PCI="${VERITMO_SYSFS_PCI:-/sys/bus/pci/devices}"; PROC_NVIDIA="${VERITMO_PROC_NVIDIA:-/proc/driver/nvidia/gpus}"
EFIVAR_DIR="${VERITMO_EFIVAR_DIR:-/sys/firmware/efi/efivars}"; OS_RELEASE="${VERITMO_OS_RELEASE:-/etc/os-release}"; APT_DIR="${VERITMO_APT_DIR:-/etc/apt}"
PROC_MEMINFO="${VERITMO_PROC_MEMINFO:-/proc/meminfo}"; PKG_SECONDS="${VERITMO_PKG_SECONDS:-6}"; PROC_MOUNTS="${VERITMO_PROC_MOUNTS:-/proc/mounts}"; MNT_PVE="${VERITMO_MNT_PVE:-/mnt/pve}"; PROBE_SECONDS="${VERITMO_PROBE_SECONDS:-8}"
SYS_MODULE="${VERITMO_SYS_MODULE:-/sys/module}"; DEV="${VERITMO_DEV:-/dev}"; LOG_FILE="${VERITMO_LXC_LOG:-/var/log/veritmo-lxc.log}"; WORK="${VERITMO_WORKDIR:-/var/tmp/veritmo-nvidia}"; KERNEL="${VERITMO_KERNEL:-$(uname -r)}"

need() { [[ $# -ge 2 && -n "${2:-}" ]] || usage_error "$1 necesita un valor" "$1 needs a value"; }
ORIG_ARGS=("$@") # to say how to go on if it is cut
while [[ $# -gt 0 ]]; do
    case "$1" in
        -h|--help) usage; exit 0 ;;
        --dry-run) DRY=1 ;;
        --yes|-y) YES=1 ;;
        --update-gpu) UPDATE_GPU=1 ;;
        --fix-permissions) FIX_PERMISSIONS=1 ;;
        --privileged) PRIVILEGED=1 ;;
        --plain) PLAIN=1 ;;
        --no-onboot) ONBOOT=0; ONBOOT_GIVEN=1 ;;
        --ssh) SSH=1; SSH_GIVEN=1 ;;
        --no-ssh) SSH=0; SSH_GIVEN=1 ;;
        --ssh-root-password) ROOT_SSH_PW=1 ;;
        --ssh-key-file) need "$@"; SSH_KEY_FILE="$2"; shift ;;
        --onboot) ONBOOT=1; ONBOOT_GIVEN=1 ;;
        --update-banner) UPDATE_BANNER=1 ;;
        --install-host-driver) INSTALL_HOST_DRIVER=1 ;;
        --*=*) set -- "${1%%=*}" "${1#*=}" "${@:2}"; continue ;;
        --lang) need "$@"; shift ;;
        --id) need "$@"; ID="$2"; shift ;;
        --hostname) need "$@"; CT_HOSTNAME="$2"; NAME_GIVEN=1; shift ;;
        --root-password-file) need "$@"; ROOT_PW_FILE="$2"; shift ;;
        --user) need "$@"; SUDO_NAME="$2"; shift ;;
        --user-password-file) need "$@"; SUDO_PW_FILE="$2"; shift ;;
        --storage) need "$@"; STORAGE="$2"; shift ;;
        --template-storage) need "$@"; TEMPLATE_STORAGE="$2"; shift ;;
        --template) need "$@"; TEMPLATE="$2"; shift ;;
        --disk) need "$@"; DISK="$2"; shift ;;
        --cores) need "$@"; CORES="$2"; shift ;;
        --memory) need "$@"; MEMORY="$2"; MEMORY_GIVEN=1; shift ;;
        --share-gpu-with-vm) need "$@"; TURN_VM="$2"; shift ;;
        --turn-gpu) need "$@"; TURN_GPU="$2"; shift ;;
        --turn-boot) need "$@"; TURN_BOOT="$2"; shift ;;
        --stop-sharing-gpu) STOP_SHARE=1 ;;
        --resume) need "$@"; RESUME=1; RESUME_ID="$2"; shift ;;
        --discard) need "$@"; DISCARD="$2"; shift ;;
        --bridge) need "$@"; BRIDGE="$2"; shift ;;
        --vlan) need "$@"; VLAN="$2"; shift ;;
        --ip) need "$@"; IP="$2"; NET_GIVEN=1; shift ;;
        --gw) need "$@"; GW="$2"; shift ;;
        --dns) need "$@"; DNS="$2"; shift ;;
        --gpu) need "$@"; GPU="$2"; shift ;;
        --gpu-device) need "$@"; GPU_DEVICES+=("$2"); shift ;;
        --release) need "$@"; RELEASE="$2"; shift ;;
        --archive-url) need "$@"; ARCHIVE_URL="$2"; shift ;;
        --features) need "$@"; FEATURES="$2"; shift ;;
        --program-only) PROGRAM_ONLY=1 ;;
        --addr) need "$@"; ADDR="$2"; shift ;;
        --share-models) need "$@"; SHARE_MODELS="$2"; shift ;;
        --share-media) need "$@"; SHARE_MEDIA="$2"; shift ;;
        --folder) need "$@"; FOLDER="$2"; shift ;;
        --mount-models) need "$@"; NET_MODELS="$2"; shift ;;
        --mount-media) need "$@"; NET_MEDIA="$2"; shift ;;
        --smb-credentials) need "$@"; SMB_CRED="$2"; shift ;;
        --make-share-volume) need "$@"; MAKE_VOLUME="$2"; shift ;;
        --reuse-share-volume) WANT_REUSE=1 ;;
        --share-mount) need "$@"; SHARE_MOUNT="$2"; shift ;;
        --nvidia-driver) need "$@"; NVIDIA_DRIVER="$2"; shift ;;
        *) usage_error "opción desconocida $1" "unknown option $1" ;;
    esac
    shift
done

[[ "$GPU" == auto || "$GPU" == nvidia || "$GPU" == all || "$GPU" == none ]] || usage_error "--gpu es auto, nvidia, all o none, no '$GPU'" "--gpu is auto, nvidia, all or none, not '$GPU'"
[[ "$DISK" =~ ^[0-9]+$ && "$DISK" -ge 4 ]] || usage_error "--disk son GB, 4 o más" "--disk is a number of GB, 4 or more"
[[ "$CORES" =~ ^[0-9]+$ && "$CORES" -ge 1 ]] || usage_error "--cores es un número" "--cores is a number"
[[ "$MEMORY" =~ ^[0-9]+$ && "$MEMORY" -ge 1024 ]] || usage_error "--memory son MB, 1024 o más" "--memory is a number of MB, 1024 or more"
[[ "$RELEASE" == latest || "$RELEASE" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || usage_error "--release es latest o como v0.2.0" "--release is latest or like v0.2.0"
[[ -z "$ID" || "$ID" =~ ^[0-9]+$ ]] || usage_error "--id es un número" "--id is a number"
[[ -z "$RESUME_ID" || "$RESUME_ID" =~ ^[0-9]+$ ]] || usage_error "--resume es el número del contenedor" "--resume is the number of the container"
[[ -z "$DISCARD" || "$DISCARD" =~ ^[0-9]+$ ]] || usage_error "--discard es el número del contenedor" "--discard is the number of the container"
[[ "$RESUME" == 0 || -z "$DISCARD" ]] || usage_error "--resume y --discard se contradicen" "--resume and --discard contradict each other"
[[ "$RESUME" == 0 || -z "$ID" || "$ID" == "$RESUME_ID" ]] || usage_error "--resume $RESUME_ID y --id $ID son contenedores distintos" "--resume $RESUME_ID and --id $ID are different containers"
[[ "$RESUME" == 0 ]] || ID="$RESUME_ID"
[[ "$RESUME" == 0 || ( "$UPDATE_GPU" == 0 && "$UPDATE_BANNER" == 0 ) ]] || usage_error "--resume continúa una instalación: no se mezcla con --update-gpu ni --update-banner" "--resume continues an install: it does not mix with --update-gpu or --update-banner"
[[ "$PROGRAM_ONLY" == 0 || -z "$FEATURES" ]] || usage_error "--program-only y --features se contradicen: o se eligen en la página, o aquí" "--program-only and --features contradict each other: they are chosen on the page, or here"
[[ "$ADDR" =~ ^[^:]*:[0-9]+$ || "$ADDR" =~ ^\[.*\]:[0-9]+$ ]] || usage_error "--addr es HOST:PUERTO" "--addr is HOST:PORT"
[[ "$IP" == dhcp || "$IP" =~ ^[0-9a-fA-F:.]+/[0-9]+$ ]] || usage_error "--ip es dhcp o una dirección con su prefijo, como 192.168.1.50/24" "--ip is dhcp or an address with its prefix, like 192.168.1.50/24"
if [[ "$IP" != dhcp && -z "$GW" ]]; then usage_error "--ip fija necesita --gw" "--ip with a fixed address needs --gw"; fi
[[ "$PRIVILEGED" == 0 || "$FIX_PERMISSIONS" == 0 ]] || usage_error "--fix-permissions es para un contenedor sin privilegios" "--fix-permissions is for an unprivileged container: a privileged one needs no ownership change"
[[ -z "$TURN_VM" || "$TURN_VM" =~ ^[0-9]+$ ]] || usage_error "--share-gpu-with-vm es el número de la máquina virtual" "--share-gpu-with-vm is the number of the virtual machine"
[[ -z "$TURN_GPU" || "$TURN_GPU" =~ ^[0-9a-fA-F]{4}:[0-9a-fA-F]{2}:[0-9a-fA-F]{2}\.[0-7]$ ]] || usage_error "--turn-gpu es una dirección PCI como 0000:02:00.0" "--turn-gpu is a PCI address like 0000:02:00.0"
[[ -z "$TURN_BOOT" || "$TURN_BOOT" == vm || "$TURN_BOOT" == container || "$TURN_BOOT" == keep ]] || usage_error "--turn-boot es vm, container o keep" "--turn-boot is vm, container or keep"
[[ -z "$TURN_GPU$TURN_BOOT" || -n "$TURN_VM" ]] || usage_error "--turn-gpu y --turn-boot van con --share-gpu-with-vm" "--turn-gpu and --turn-boot go with --share-gpu-with-vm"
[[ "$STOP_SHARE" == 0 || -n "$ID" ]] || usage_error "--stop-sharing-gpu necesita --id: qué contenedor" "--stop-sharing-gpu needs --id: which container"
[[ "$STOP_SHARE" == 0 || -z "$TURN_VM" ]] || usage_error "--stop-sharing-gpu y --share-gpu-with-vm se contradicen" "--stop-sharing-gpu and --share-gpu-with-vm contradict each other"
[[ -z "$TURN_VM$STOP_SHARE" || "$TURN_VM$STOP_SHARE" == 0 || ( "$UPDATE_GPU" == 0 && "$UPDATE_BANNER" == 0 && -z "$DISCARD" ) ]] || usage_error "la tarjeta por turnos no se mezcla con --update-gpu, --update-banner ni --discard" "the card by turns does not mix with --update-gpu, --update-banner or --discard"
[[ "$UPDATE_BANNER" == 0 || -n "$ID" ]] || usage_error "--update-banner necesita --id: qué contenedor" "--update-banner needs --id: which container"
[[ "$UPDATE_GPU" == 0 || -n "$ID" ]] || usage_error "--update-gpu necesita --id: qué contenedor" "--update-gpu needs --id: which container"
[[ -z "$MAKE_VOLUME" || "$MAKE_VOLUME" =~ ^[0-9]+[GgTt]$ ]] || usage_error "--make-share-volume es un tamaño como 400G" "--make-share-volume is a size like 400G"
[[ -z "$MAKE_VOLUME" || ( -z "$SHARE_MODELS" && -z "$SHARE_MEDIA" ) ]] || usage_error "--make-share-volume ya decide las carpetas: no lo mezcles con --share-models/--share-media" "--make-share-volume already decides the folders: do not mix it with --share-models/--share-media"
[[ "$SHARE_MOUNT" == /* && "$SHARE_MOUNT" != *[,\ ]* ]] || usage_error "--share-mount es una ruta absoluta sin comas ni espacios" "--share-mount is an absolute path with no commas or spaces"
for d in "${GPU_DEVICES[@]}"; do [[ "$d" =~ ^[0-9a-fA-F]{4}:[0-9a-fA-F]{2}:[0-9a-fA-F]{2}\.[0-7]$ ]] || usage_error "--gpu-device es una dirección PCI como 0000:81:00.0" "--gpu-device is a PCI address like 0000:81:00.0"; done
[[ "$GPU" != none || ${#GPU_DEVICES[@]} == 0 ]] || usage_error "--gpu none y --gpu-device se contradicen" "--gpu none and --gpu-device contradict each other"
[[ "$GPU" != all || ${#GPU_DEVICES[@]} == 0 ]] || usage_error "--gpu all y --gpu-device se contradicen: o todas, o las que nombres" "--gpu all and --gpu-device contradict each other: all of them, or the ones you name"

[[ -z "$SSH_KEY_FILE" || -r "$SSH_KEY_FILE" ]] || usage_error "no puedo leer $SSH_KEY_FILE" "I cannot read $SSH_KEY_FILE"
[[ -z "$SSH_KEY_FILE" ]] || { SSH_KEY="$(grep -E '^(ssh-|ecdsa-|sk-)' "$SSH_KEY_FILE" | head -n1 || true)"; [[ -n "$SSH_KEY" ]] || usage_error "$SSH_KEY_FILE no tiene una clave pública SSH (ssh-ed25519 ...)" "$SSH_KEY_FILE has no SSH public key (ssh-ed25519 ...)"; SSH=1; SSH_GIVEN=1; }
[[ "$SSH" == 1 || "$ROOT_SSH_PW" == 0 ]] || SSH=1
[[ -z "$SUDO_NAME" || "$SUDO_NAME" =~ ^[a-z][a-z0-9_-]{0,30}$ ]] || usage_error "--user es un nombre en minúsculas, como ana" "--user is a lowercase name, like ana"
[[ "$SUDO_NAME" != root ]] || usage_error "--user: root ya existe; elige otro nombre" "--user: root exists already; pick another name"
for pwf in "$ROOT_PW_FILE" "$SUDO_PW_FILE"; do [[ -z "$pwf" || -r "$pwf" ]] || usage_error "no puedo leer $pwf" "I cannot read $pwf"; done
[[ -z "$ROOT_PW_FILE" ]] || ROOT_PASSWORD="$(head -n1 "$ROOT_PW_FILE")"
[[ -z "$SUDO_PW_FILE" ]] || SUDO_PASSWORD="$(head -n1 "$SUDO_PW_FILE")"

parse_share() { # what spec default-ct host-variable ct-variable
    local what="$1" spec="$2" def="$3" host ct
    host="${spec%%:*}"; ct="$def"
    if [[ "$spec" == *:* ]]; then ct="${spec#*:}"; fi
    [[ "$host" == /* && "$ct" == /* ]] || usage_error "$what: las dos carpetas son rutas absolutas (HOST o HOST:CT)" "$what: both folders are absolute paths (HOST or HOST:CT)"
    [[ "$host$ct" != *[,\ ]* ]] || usage_error "$what: sin comas ni espacios en las rutas" "$what: no commas or spaces in the paths"
    printf -v "$4" '%s' "$host"; printf -v "$5" '%s' "$ct"
}
SM_HOST=""; SM_CT=""; SD_HOST=""; SD_CT=""
net_spec_ok() { [[ "$1" =~ ^nfs:[^:/\ ,]+:/[^\ ,]*$ || "$1" =~ ^smb://[^/\ ,]+/[^\ ,]+$ ]]; }
[[ -z "$NET_MODELS" ]] || net_spec_ok "$NET_MODELS" || usage_error "--mount-models es nfs:SERVIDOR:/ruta o smb://SERVIDOR/recurso" "--mount-models is nfs:SERVER:/path or smb://SERVER/share"
[[ -z "$NET_MEDIA" ]] || net_spec_ok "$NET_MEDIA" || usage_error "--mount-media es nfs:SERVIDOR:/ruta o smb://SERVIDOR/recurso" "--mount-media is nfs:SERVER:/path or smb://SERVER/share"
[[ -z "$NET_MODELS" || -z "$SHARE_MODELS" ]] || usage_error "--mount-models y --share-models se contradicen" "--mount-models and --share-models contradict each other"
[[ -z "$NET_MEDIA" || -z "$SHARE_MEDIA" ]] || usage_error "--mount-media y --share-media se contradicen" "--mount-media and --share-media contradict each other"
[[ -z "$MAKE_VOLUME" || ( -z "$NET_MODELS" && -z "$NET_MEDIA" ) ]] || usage_error "--make-share-volume ya decide las carpetas: no lo mezcles con --mount-models/--mount-media" "--make-share-volume already decides the folders: do not mix it with --mount-models/--mount-media"
[[ -z "$SMB_CRED" || -r "$SMB_CRED" ]] || usage_error "no puedo leer $SMB_CRED" "I cannot read $SMB_CRED"
[[ -z "$FOLDER" || ( "$FOLDER" == /* && "$FOLDER" != *[,\ ]* ) ]] || usage_error "--folder es una ruta absoluta sin comas ni espacios" "--folder is an absolute path with no commas or spaces"
[[ -z "$FOLDER" || -z "$MAKE_VOLUME" ]] || usage_error "--folder y --make-share-volume se contradicen" "--folder and --make-share-volume contradict each other"
net_paths() { # where the network folders the script mounts end up: the same share for both is mounted once
    local d=media
    if [[ -n "$NET_MODELS" ]]; then SM_HOST="$NAS_MOUNT/models/$MODELS_SUB"; SM_CT=/mnt/veritmo-models; SM_SUB=1; fi
    if [[ -n "$NET_MEDIA" ]]; then [[ "$NET_MEDIA" != "$NET_MODELS" ]] || d=models; SD_HOST="$NAS_MOUNT/$d/$MEDIA_SUB"; SD_CT=/mnt/veritmo-media; SD_SUB=1; fi
}
net_paths
if [[ -n "$SHARE_MODELS" ]]; then parse_share --share-models "$SHARE_MODELS" /mnt/veritmo-models SM_HOST SM_CT; fi
if [[ -n "$SHARE_MEDIA" ]]; then parse_share --share-media "$SHARE_MEDIA" /mnt/veritmo-media SD_HOST SD_CT; fi
if [[ -n "$SM_HOST" && "$SM_HOST" == "$SD_HOST" ]]; then usage_error "los modelos y lo que se genera necesitan dos carpetas distintas" "the models and what is generated need two different folders"; fi
if [[ -n "$FOLDER" && -z "$SM_HOST" ]]; then SM_HOST="${FOLDER%/}/$MODELS_SUB"; SM_CT=/mnt/veritmo-models; SM_SUB=1; fi
if [[ -n "$FOLDER" && -z "$SD_HOST" ]]; then SD_HOST="${FOLDER%/}/$MEDIA_SUB"; SD_CT=/mnt/veritmo-media; SD_SUB=1; fi
if [[ -n "$SM_CT" && "$SM_CT" == "$SD_CT" ]]; then usage_error "las dos carpetas no pueden montarse en el mismo sitio del contenedor ($SM_CT)" "the two folders cannot be mounted at the same place in the container ($SM_CT)"; fi

# --- what is said, what is done, what is written down --------------------------------------------------------------------------------------------------
INTERACTIVE=0
if [[ "$DRY" == 0 && "$YES" == 0 && -t 0 && -t 1 ]]; then INTERACTIVE=1; fi
[[ "${VERITMO_FORCE_INTERACTIVE:-}" == 1 ]] && INTERACTIVE=1 # the tests, which have no terminal
# coloured windows when whiptail is there (Proxmox brings it): the same questions as plain text otherwise
HAVE_UI=0
if [[ "$INTERACTIVE" == 1 && "$PLAIN" == 0 ]] && command -v whiptail >/dev/null 2>&1; then
    HAVE_UI=1
    export NEWT_COLORS='root=white,blue window=black,lightgray border=blue,lightgray title=blue,lightgray button=white,blue actbutton=white,cyan compactbutton=black,lightgray checkbox=black,lightgray actcheckbox=white,blue entry=black,white label=black,lightgray listbox=black,lightgray actlistbox=white,blue sellistbox=white,blue actsellistbox=white,cyan textbox=black,lightgray acttextbox=black,lightgray roottext=white,blue'
fi
ui() { whiptail --backtitle "Veritmo · Proxmox" "$@" 3>&1 1>&2 2>&3; }
cancelled() { echo; say "No se ha cambiado nada." "Nothing was changed."; exit 0; }

q() { # a word as a shell would need it: as it is when plain, in single quotes when not
    if [[ "$1" =~ ^[A-Za-z0-9_@%+=:,./-]+$ ]]; then printf '%s' "$1"; else printf "'%s'" "${1//\'/\'\\\'\'}"; fi
}
journal() { # one line in the log of what was done (not in a dry run)
    [[ "$DRY" == 1 ]] && return 0
    mkdir -p "$(dirname "$LOG_FILE")" 2>/dev/null || return 0
    printf '%s %s\n' "$(date '+%F %T')" "$*" >>"$LOG_FILE" 2>/dev/null || true
}
run() {
    if [[ "$DRY" == 1 ]]; then local w line="+"; for w in "$@"; do line+=" $(q "$w")"; done; printf '%s\n' "$line"; return 0; fi
    journal "run: $*"
    "$@"
}
# apt on the host: another apt or dpkg may be running (the updates of the night, the Proxmox web page). It is waited for, with one clear line, and not
# "E: Could not get lock" in the middle of the install.
apt_holder() { command -v pgrep >/dev/null 2>&1 || return 0; pgrep -x -l 'apt|apt-get|aptitude|dpkg|unattended-upgr' 2>/dev/null | head -n1 || true; }
apt_host() {
    if [[ "$DRY" == 1 ]]; then run apt-get "$@"; return; fi
    local who waited=0 limit="${VERITMO_APT_WAIT:-300}"
    while who="$(apt_holder)"; [[ -n "$who" ]]; do
        if (( waited == 0 )); then note "otro programa está usando apt (${who#* }, proceso ${who%% *}): espero a que acabe, hasta $((limit / 60)) min. No hay que hacer nada" "another program is using apt (${who#* }, process ${who%% *}): I wait for it to finish, up to $((limit / 60)) min. Nothing to do"; fi
        (( waited < limit )) || die "apt sigue ocupado tras $((limit / 60)) min (${who#* }, proceso ${who%% *}). Cuando acabe, vuelve a ejecutar esto: no se ha cambiado nada" "apt is still busy after $((limit / 60)) min (${who#* }, process ${who%% *}). When it ends, run this again: nothing was changed"
        sleep 5; waited=$((waited + 5))
    done
    run apt-get -o DPkg::Lock::Timeout=300 "$@"
}
# a command whose output is long and mostly warnings that mean nothing (NVIDIA's installer, the initramfs): it goes to the log, and only a failure shows its end
run_logged() {
    if [[ "$DRY" == 1 ]]; then run "$@"; return; fi
    journal "run (its output goes to the log): $*"
    local out rc=0; out="$(mktemp)"
    "$@" >"$out" 2>&1 || rc=$?
    if [[ "$LOG_FILE" != /dev/null ]] && mkdir -p "$(dirname "$LOG_FILE")" 2>/dev/null; then cat "$out" >>"$LOG_FILE" 2>/dev/null || true; fi
    if (( rc != 0 )); then echo "$(m "falló (código $rc); el final de lo que dijo:" "it failed (code $rc); the end of what it said:")" >&2; tail -n 25 "$out" >&2; fi
    rm -f "$out"; return "$rc"
}
inside() { # a line of shell in the container
    if [[ "$DRY" == 1 ]]; then printf '+ pct exec %s -- bash -c %s\n' "$ID" "$(q "$1")"; return 0; fi
    journal "inside $ID: $1"
    pct exec "$ID" -- bash -c "$1"
}
write_file() { # path mode: the content comes on stdin. The file is copied first if it was there, and the log says so
    local path="$1" mode="${2:-644}"
    if [[ "$DRY" == 1 ]]; then echo "+ write $path"; sed 's/^/  | /'; return 0; fi
    mkdir -p "$(dirname "$path")"
    if [[ -e "$path" ]]; then cp -p "$path" "$path.veritmo-bak-$(date +%Y%m%d%H%M%S)"; journal "saved a copy of $path"; fi
    cat >"$path"; chmod "$mode" "$path"; journal "wrote $path"
}
ask_yes() { # question-es question-en default(y|n) → 0 for yes
    if [[ "$INTERACTIVE" == 0 && ( "$YES" == 1 || "$DRY" == 1 ) ]]; then [[ "$3" == y ]]; return; fi
    if [[ "$INTERACTIVE" == 0 ]]; then return 1; fi
    if [[ "$HAVE_UI" == 1 ]]; then
        local nodef=(); [[ "$3" == y ]] || nodef=(--defaultno)
        if [[ "$UI" == es ]]; then ui --title "Veritmo" "${nodef[@]}" --yes-button "Sí" --no-button "No" --yesno "$1" 14 74; else ui --title "Veritmo" "${nodef[@]}" --yesno "$2" 14 74; fi
        return
    fi
    local ans def="[y/N]"; [[ "$3" == y ]] && def="[Y/n]"
    if [[ "$UI" == es ]]; then def="[s/N]"; [[ "$3" == y ]] && def="[S/n]"; fi
    read -r -p "$(m "$1" "$2") $def " ans </dev/tty || return 1
    case "${ans,,}" in y|yes|s|si|sí) return 0 ;; n|no) return 1 ;; "") [[ "$3" == y ]] ;; *) return 1 ;; esac
}

ask_text() { # title text-es text-en default → the answer on stdout; 1 when cancelled
    local ans
    if [[ "$HAVE_UI" == 1 ]]; then ans="$(ui --title "$1" --inputbox "$(m "$2" "$3")" 13 74 "$4")" || return 1
    else read -r -p "$(m "$2" "$3") [$4] " ans </dev/tty || return 1; fi
    printf '%s' "${ans:-$4}"
}
ask_secret() { # title text-es text-en → the answer (empty means "make one"); asks twice
    local a b
    while :; do
        if [[ "$HAVE_UI" == 1 ]]; then
            a="$(ui --title "$1" --passwordbox "$(m "$2" "$3")" 13 74)" || return 1
            [[ -n "$a" ]] || return 0
            b="$(ui --title "$1" --passwordbox "$(m "Escríbela otra vez para comprobar." "Type it again to check.")" 9 74)" || return 1
        else
            read -r -s -p "$(m "$2" "$3") " a </dev/tty || return 1; echo
            [[ -n "$a" ]] || return 0
            read -r -s -p "$(m "Otra vez: " "Again: ") " b </dev/tty || return 1; echo
        fi
        if [[ "$a" == "$b" ]]; then printf '%s' "$a"; return 0; fi
        if [[ "$HAVE_UI" == 1 ]]; then ui --msgbox "$(m "No coinciden. Prueba otra vez." "They do not match. Try again.")" 8 50 || true; else say "No coinciden." "They do not match."; fi
    done
}
ask_choice() { # title text-es text-en default tag label [tag label ...] → the tag chosen on stdout; 1 when cancelled
    local title="$1" text; text="$(m "$2" "$3")"; local def="$4"; shift 4
    local args=() i n=0 pick
    if [[ "$HAVE_UI" == 1 ]]; then
        while [[ $# -ge 2 ]]; do args+=("$1" "$2" "$([[ "$1" == "$def" ]] && echo ON || echo OFF)"); shift 2; n=$((n + 1)); done
        local h=$((12 + n * 2)) rows="$n"
        (( h <= 24 )) || h=24
        (( rows <= h - 10 )) || rows=$((h - 10))
        ui --title "$title" --notags --radiolist "$text" "$h" 78 "$rows" "${args[@]}" || return 1
        return 0
    fi
    echo "$text"; local tags=()
    while [[ $# -ge 2 ]]; do tags+=("$1"); n=$((n + 1)); echo "  $n) $2"; shift 2; done
    for i in "${!tags[@]}"; do [[ "${tags[$i]}" == "$def" ]] && def=$((i + 1)); done
    read -r -p "[$def] " pick </dev/tty || return 1; pick="${pick:-$def}"
    [[ "$pick" =~ ^[0-9]+$ && "$pick" -ge 1 && "$pick" -le "$n" ]] || { say "elección no válida" "not a valid choice" >&2; return 1; }
    printf '%s' "${tags[$((pick - 1))]}"
}

# --- the host: what is there -----------------------------------------------------------------------------------------------------------------------------
if [[ "$DRY" == 0 ]]; then
    [[ "$(id -u)" == 0 ]] || die "ejecútalo como root, en el host de Proxmox" "run it as root, on the Proxmox host"
    command -v pct >/dev/null && command -v pveam >/dev/null || die "no están pct ni pveam: esto no es un host de Proxmox VE" "pct and pveam are not here: this is not a Proxmox VE host"
fi

host_subuid() { awk -F: '$1 == "root" {print $2; exit}' "$ETC/subuid" 2>/dev/null || true; }
host_subgid() { awk -F: '$1 == "root" {print $2; exit}' "$ETC/subgid" 2>/dev/null || true; }
ROOT_UID="$(host_subuid)"; ROOT_UID="${ROOT_UID:-100000}"; ROOT_GID="$(host_subgid)"; ROOT_GID="${ROOT_GID:-100000}"

# gpus: one line per graphics card of the machine (NVIDIA, Intel, AMD):
#   ADDRESS NAME DRIVER STATE VM DEVICE-ID VENDOR MEMORY VM-KEY   (tab separated; "-" when a field is empty: read would swallow an empty one)
# STATE: vm (a virtual machine has it), vfio (reserved for passthrough), host (the host's driver has it: a container can share it), free (an NVIDIA card with no
# driver yet), nodriver (an Intel or AMD card with no driver on the host, so there is no render node to give). MEMORY: MB, shared (integrated: the machine's) or -
PVE_MAPPING="$ETC/pve/mapping/pci.cfg"
mapped_paths() { # the PCI addresses of a resource mapping of Proxmox (a VM can name a card by its mapping instead of its address)
    [[ -r "$PVE_MAPPING" ]] || return 0
    awk -v want="$1" '/^[^[:space:]]/ {name = $NF; next}
        name == want && $1 == "map" {n = split($2, kv, ","); for (i = 1; i <= n; i++) if (kv[i] ~ /^path=/) {sub(/^path=/, "", kv[i]); gsub(/;/, "\n", kv[i]); print kv[i]}}' "$PVE_MAPPING"
}
vm_conf() { # the config of a VM as it is now and its pending changes: a snapshot keeps old lines, and a card freed since must not count as taken
    awk 'BEGIN {now = 1} /^\[/ {now = ($0 == "[PENDING]")} now' "$1"
}
vm_of() { # short address (81:00) → "VM-ID KEY" of the virtual machine that has that card, nothing when none has
    local short="$1" conf key name text
    for conf in "$QEMU_DIR"/*.conf; do
        [[ -e "$conf" ]] || continue
        text="$(vm_conf "$conf")"
        key="$(grep -E "^hostpci[0-9]+:.*(0000:)?${short}(\.[0-7])?([,;[:space:]]|$)" <<<"$text" | head -n1 | cut -d: -f1 || true)"
        if [[ -z "$key" ]]; then
            for name in $(sed -nE 's/^hostpci[0-9]+:.*mapping=([^,[:space:]]+).*/\1/p' <<<"$text"); do
                if mapped_paths "$name" | grep -qE "(^|:)${short}(\.[0-7])?$"; then key="$(grep -E "^hostpci[0-9]+:.*mapping=${name}([,[:space:]]|$)" <<<"$text" | head -n1 | cut -d: -f1 || true)"; break; fi
            done
        fi
        if [[ -n "$key" ]]; then printf '%s %s\n' "$(basename "$conf" .conf)" "$key"; return 0; fi
    done
    return 0
}
nvidia_memory() { # address → MB, asked to the host's driver (there is no other way to know it)
    command -v nvidia-smi >/dev/null 2>&1 || return 0
    nvidia-smi --query-gpu=pci.bus_id,memory.total --format=csv,noheader,nounits 2>/dev/null \
        | awk -F', *' -v a="$1" 'tolower(substr($1, length($1) - 11)) == tolower(a) {print $2; exit}' || true
}
render_node() { # address → the render node of that card (/dev/dri/renderD*), nothing when it has none
    local d
    for d in "$SYSFS_PCI/$1"/drm/renderD*; do [[ -e "$d" ]] && { printf '%s\n' "$DEV/dri/${d##*/}"; return 0; }; done
    return 0
}
gpus() {
    command -v lspci >/dev/null 2>&1 || return 0
    local line addr name drv vm key state short devid vid vendor mem
    while IFS= read -r line; do
        [[ "$line" =~ \[(10de|8086|1002):([0-9a-fA-F]{4})\] ]] || continue
        vid="${BASH_REMATCH[1]}"; devid="${BASH_REMATCH[2],,}"; addr="${line%% *}"
        name="$(sed -E 's/^[^]]*\]: //; s/ \[(10de|8086|1002):[0-9a-fA-F]{4}\].*//; s/^(NVIDIA Corporation|Intel Corporation|Advanced Micro Devices, Inc\. \[AMD\/ATI\]) //; s/^.*\[([^]]*)\].*$/\1/' <<<"$line")"
        case "$vid" in
            10de) vendor=nvidia ;;
            8086) vendor=intel; [[ "$name" == Intel* ]] || name="Intel $name" ;;
            *) vendor=amd; [[ "$name" == AMD* ]] || name="AMD $name" ;;
        esac
        drv="-"; [[ -L "$SYSFS_PCI/$addr/driver" ]] && drv="$(basename "$(readlink "$SYSFS_PCI/$addr/driver")")"
        short="${addr#0000:}"; short="${short%.*}"
        vm=""; key=""; read -r vm key <<<"$(vm_of "$short")" || true
        if [[ -n "$vm" ]]; then state=vm
        elif [[ "$drv" == vfio-pci ]]; then state=vfio
        elif [[ "$vendor" == nvidia ]]; then if [[ "$drv" == nvidia ]]; then state=host; else state=free; fi
        elif [[ "$drv" != "-" && -n "$(render_node "$addr")" ]]; then state=host
        else state=nodriver; fi
        mem="-"
        case "$vendor" in
            nvidia) [[ "$state" != host ]] || mem="$(nvidia_memory "$addr")" ;;
            intel) [[ "$addr" != 0000:00:02.0 ]] || mem=shared ;;
            amd)
                if [[ -r "$SYSFS_PCI/$addr/mem_info_vram_total" ]]; then mem=$(( $(cat "$SYSFS_PCI/$addr/mem_info_vram_total") / 1048576 )); (( mem >= 4096 )) || mem=shared; fi ;;
        esac
        printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$addr" "$name" "$drv" "$state" "${vm:--}" "$devid" "$vendor" "${mem:--}" "${key:--}"
    done < <(lspci -D -nn 2>/dev/null | grep -E '\[(0300|0302|0380)\]: ' || true)
}
state_text() { # state vm vendor
    case "$1" in
        vm) if [[ -n "$TURN_VM" && "$2" == "$TURN_VM" ]]; then m "es de la máquina virtual $2 e irá por turnos" "belongs to virtual machine $2 and will go by turns"
            else m "es de la máquina virtual $2: no se toca" "belongs to virtual machine $2: left alone"; fi ;;
        vfio) m "reservada para pasarla a una máquina virtual: no se toca" "reserved to pass to a virtual machine: left alone" ;;
        host) if [[ "${3:-nvidia}" == nvidia ]]; then m "la usa el driver NVIDIA del host: disponible" "used by the host's NVIDIA driver: available"
              else m "libre: Proxmox sigue usándola para su pantalla y el contenedor la comparte" "free: Proxmox goes on using it for its screen and the container shares it"; fi ;;
        free) m "libre: nadie la usa" "free: nobody uses it" ;;
        nodriver) m "el host no tiene driver para ella: no se puede dar" "the host has no driver for it: it cannot be given" ;;
    esac
}
mem_text() { # memory field of a card
    case "$1" in
        shared) m "integrada: usa la memoria del equipo" "integrated: it uses the machine's memory" ;;
        -) m "memoria desconocida" "memory unknown" ;;
        *) printf '%s GB' "$(( ($1 + 512) / 1024 ))" ;;
    esac
}
can_give() { # vendor state: whether the container can have that card
    if [[ "$1" == nvidia ]]; then [[ "$2" == host || "$2" == free ]]; else [[ "$2" == host ]]; fi
}
audio_id() { # short address → the PCI id of the sound of that card, if it has one: it is reserved along with it
    lspci -D -nn 2>/dev/null | grep -E "^0000:$1\.1 " | grep -oE '\[(10de|8086|1002):[0-9a-fA-F]{4}\]' | head -n1 | tr -d '[]' || true
}
blocked_guide() { # the record of a card a virtual machine has, or that is reserved: what it would cost to take it, and how
    local addr name drv state vm devid vendor mem key short ids aud vmname="" n=1 screen=0
    IFS=$'\t' read -r addr name drv state vm devid vendor mem key <<<"$1"
    short="${addr#0000:}"; short="${short%.*}"
    ids="$(case "$vendor" in nvidia) echo 10de ;; intel) echo 8086 ;; *) echo 1002 ;; esac):$devid"
    aud="$(audio_id "$short")"; [[ -z "$aud" ]] || ids+=",$aud"
    if [[ "$state" == vm ]]; then
        vmname="$(vm_conf "$QEMU_DIR/$vm.conf" | sed -n 's/^name:[[:space:]]*//p' | head -n1)"
        if vm_conf "$QEMU_DIR/$vm.conf" | grep "^$key:.*x-vga=1" >/dev/null; then screen=1; fi
        say "  $name: es de la máquina virtual $vm${vmname:+ ($vmname)} y no la toco. Si se la quitas, esa máquina se queda sin ella: sin imagen en el monitor enchufado a ella y sin aceleración 3D, de vídeo ni CUDA dentro$( ((screen)) && echo "; además es su pantalla, así que tendrás que ponerle una virtual (Hardware > Display) para verla"). Para liberarla:" \
            "  $name: virtual machine $vm${vmname:+ ($vmname)} has it and I leave it alone. If you take it away, that machine is left without it: no picture on the monitor plugged into it and no 3D, video or CUDA acceleration inside$( ((screen)) && echo "; it is also its screen, so you will have to give it a virtual one (Hardware > Display) to see it"). To free it:"
        echo "    $n. $(m "Apaga la máquina:" "Shut the machine down:")  qm shutdown $vm"; n=$((n + 1))
        echo "    $n. $(m "Quítasela:" "Take the card out of it:")  qm set $vm --delete $key   $(m "(o en la web: VM $vm > Hardware > PCI Device > Remove)" "(or on the web page: VM $vm > Hardware > PCI Device > Remove)")"; n=$((n + 1))
    else
        say "  $name: está reservada para máquinas virtuales (vfio-pci) y no la toco. Para liberarla:" "  $name: it is reserved for virtual machines (vfio-pci) and I leave it alone. To free it:"
    fi
    echo "    $n. $(m "Devuélvesela a Proxmox. Con ProxMenux (comando «menu»):" "Give it back to Proxmox. With ProxMenux (command \"menu\"):") Hardware: GPUs and Coral-TPU > Switch GPU Mode (VM <-> LXC)"; n=$((n + 1))
    echo "       $(m "A mano: quita $ids de «options vfio-pci ids=» en /etc/modprobe.d/ (y de «vfio-pci.ids=» en la línea del kernel, si está) y ejecuta: update-initramfs -u -k all" "By hand: remove $ids from \"options vfio-pci ids=\" in /etc/modprobe.d/ (and from \"vfio-pci.ids=\" on the kernel command line, if it is there) and run: update-initramfs -u -k all")"
    echo "    $n. $(m "Reinicia Proxmox (se paran todas las máquinas virtuales y contenedores)." "Reboot Proxmox (every virtual machine and container stops).")"; n=$((n + 1))
    echo "    $n. $(m "Vuelve a ejecutar este script, o añádela al contenedor que ya tengas:" "Run this script again, or add it to the container you have:")  bash $0 --update-gpu --id <id> --gpu all"
    if [[ "$state" == vm && "$vendor" == nvidia ]]; then
        echo "    $(m "O, sin quitársela a la máquina $vm, compártela por turnos (Veritmo la usa solo con la máquina apagada; al encenderla, Veritmo se para):" "Or, without taking it from machine $vm, share it by turns (Veritmo uses it only while the machine is off; turning the machine on stops Veritmo):")  bash $0 --share-gpu-with-vm $vm --id <id>"
    fi
}
blocked_guides() {
    local rec addr name drv state vm rest
    while IFS= read -r rec; do
        [[ -n "$rec" ]] || continue
        IFS=$'\t' read -r addr name drv state vm rest <<<"$rec"
        [[ "$state" == vm || "$state" == vfio ]] || continue
        # the card that was asked to go by turns needs no guide to take it from its machine: it stays there
        [[ "$state" == vm && -n "$TURN_VM" && "$vm" == "$TURN_VM" && ( -z "$TURN_ADDR" || "$addr" == "$TURN_ADDR" ) ]] && continue
        blocked_guide "$rec"
    done <<<"$CARDS"
}
list_cards() {
    local addr name drv state vm devid vendor mem key
    step "las tarjetas gráficas de este equipo" "the graphics cards of this machine"
    while IFS=$'\t' read -r addr name drv state vm devid vendor mem key; do
        echo "  $addr  $name — $(state_text "$state" "$vm" "$vendor") · $(mem_text "$mem")"
    done <<<"$CARDS"
    blocked_guides
}

host_driver_version() { # the version of the NVIDIA driver loaded in the host, "" when there is none
    local v=""
    if command -v nvidia-smi >/dev/null 2>&1; then v="$(nvidia-smi --query-gpu=driver_version --format=csv,noheader 2>/dev/null | head -1 || true)"; fi
    # with every NVIDIA card in a virtual machine nvidia-smi sees none and says nothing: the module that is loaded knows its version
    if [[ -z "$v" && -r "$SYS_MODULE/nvidia/version" ]]; then v="$(head -n1 "$SYS_MODULE/nvidia/version")"; fi
    printf '%s\n' "$v"
}

# --- the cards for the container -----------------------------------------------------------------------------------------------------------------------------
CARDS=""; SEL_NV=""; SEL_DRI=""; HOST_DRIVER_VERSION=""; NV_MINORS=""; DRIVER_VERSION=""; SKIPPED_CARD=""; NEED_DRIVER=0
card_at() { awk -F'\t' -v a="${1,,}" 'tolower($1) == a' <<<"$CARDS"; }
names_of() { awk -F'\t' 'NF {printf "%s%s", sep, $2; sep = ", "}' <<<"$1"; }
ask_cards() { # the records ticked beforehand → PICKED: the ones the person ticks
    local ticked="$1" addr name drv state vm devid vendor mem key rec i=0 recs=() args=() on pick ans
    while IFS= read -r rec; do
        [[ -n "$rec" ]] || continue
        IFS=$'\t' read -r addr name drv state vm devid vendor mem key <<<"$rec"
        can_give "$vendor" "$state" || continue
        recs+=("$rec"); i=$((i + 1)); on=OFF; grep -qF "$addr"$'\t' <<<"$ticked" && on=ON
        args+=("$i" "$name ($(mem_text "$mem")) $addr" "$on")
    done <<<"$CARDS"
    PICKED=""
    local blocked; blocked="$(blocked_guides)"
    if [[ "$HAVE_UI" == 1 ]]; then
        [[ -z "$blocked" ]] || ui --title "$(m "Tarjetas que no se pueden elegir" "Cards that cannot be chosen")" --scrolltext --msgbox "$blocked" 22 78 || cancelled
        [[ "$i" -gt 0 ]] || return 0
        ans="$(ui --title "$(m "Tarjetas gráficas" "Graphics cards")" --separate-output --notags --checklist \
            "$(m "Marca con la barra espaciadora las que doy al contenedor (ninguna: irá en el procesador). Una integrada es lenta y usa la memoria del equipo." "Tick with the space bar the ones I give the container (none: it runs on the processor). An integrated one is slow and uses the machine's memory.")" \
            $((11 + i)) 78 "$i" "${args[@]}")" || cancelled
    else
        [[ "$i" -gt 0 ]] || return 0
        echo "$(m "¿Qué tarjetas le doy al contenedor?" "Which cards do I give the container?")"
        local def=""
        for ((pick = 0; pick < i; pick++)); do
            on=" "; [[ "${args[$((pick * 3 + 2))]}" == ON ]] && { on=x; def+="$((pick + 1)) "; }
            echo "  $((pick + 1))) [$on] ${args[$((pick * 3 + 1))]}"
        done
        read -r -p "$(m "Números separados por espacios (0: ninguna)" "Numbers separated by spaces (0: none)") [${def% }] " ans </dev/tty || cancelled
        ans="${ans:-$def}"
    fi
    for pick in ${ans//,/ }; do
        [[ "$pick" == 0 ]] && continue
        [[ "$pick" =~ ^[0-9]+$ && "$pick" -ge 1 && "$pick" -le "$i" ]] || die "elección no válida" "not a valid choice"
        PICKED+="${recs[$((pick - 1))]}"$'\n'
    done
}
split_cards() { # the chosen records → SEL_NV (NVIDIA: device files) and SEL_DRI (Intel and AMD: /dev/dri)
    SEL_NV="$(awk -F'\t' '$7 == "nvidia"' <<<"$1")"; SEL_DRI="$(awk -F'\t' 'NF && $7 != "nvidia"' <<<"$1")"
}
choose_gpu() {
    [[ "$GPU" == none ]] && return 0
    local d rec addr name drv state vm devid vendor mem key picked="" nvidia_there=0 others=0
    CARDS="$(gpus)"
    [[ -z "$CARDS" ]] || list_cards
    if (( ${#GPU_DEVICES[@]} )); then
        for d in "${GPU_DEVICES[@]}"; do
            rec="$(card_at "$d")"
            [[ -n "$rec" ]] || die "la tarjeta $d no está disponible: no existe" "the card $d is not available: it does not exist"
            IFS=$'\t' read -r addr name drv state vm devid vendor mem key <<<"$rec"
            case "$state" in
                vm) die "la tarjeta $d no está disponible: es de una máquina virtual (no la toco)" "the card $d is not available: a virtual machine has it (I leave it alone)" ;;
                vfio) die "la tarjeta $d no está disponible: está reservada para una máquina virtual (no la toco)" "the card $d is not available: it is reserved for a virtual machine (I leave it alone)" ;;
                nodriver) die "la tarjeta $d no está disponible: el host no tiene driver para ella" "the card $d is not available: the host has no driver for it" ;;
            esac
            [[ "$GPU" != nvidia || "$vendor" == nvidia ]] || die "--gpu nvidia y --gpu-device $d se contradicen: no es NVIDIA" "--gpu nvidia and --gpu-device $d contradict each other: it is not an NVIDIA one"
            grep -qF "$addr"$'\t' <<<"$picked" || picked+="$rec"$'\n'
        done
    else
        while IFS= read -r rec; do
            [[ -n "$rec" ]] || continue
            IFS=$'\t' read -r addr name drv state vm devid vendor mem key <<<"$rec"
            [[ "$vendor" != nvidia ]] || nvidia_there=1
            can_give "$vendor" "$state" || continue
            if [[ "$vendor" == nvidia || "$GPU" == all ]]; then picked+="$rec"$'\n'; else others=1; fi
        done <<<"$CARDS"
        # by default an integrated card goes only when the machine has no NVIDIA card at all
        if [[ "$GPU" == auto && "$nvidia_there" == 0 ]]; then picked="$(awk -F'\t' '$4 == "host" && $7 != "nvidia"' <<<"$CARDS")"; fi
    fi
    if [[ "$GPU" == nvidia ]] && ! awk -F'\t' '$7 == "nvidia" {f = 1} END {exit !f}' <<<"$picked"; then
        die "no hay ninguna tarjeta NVIDIA libre para el contenedor (las que hay son de máquinas virtuales o están reservadas)" "there is no free NVIDIA card for the container (the ones there are belong to virtual machines or are reserved)"
    fi
    if [[ "$INTERACTIVE" == 1 && "$GPU" == auto && ${#GPU_DEVICES[@]} == 0 && -n "$CARDS" ]]; then ask_cards "$picked"; picked="$PICKED"; fi
    split_cards "$picked"
    if [[ -z "$SEL_NV$SEL_DRI" ]]; then
        [[ -n "$CARDS" ]] || return 0
        if [[ "$others" == 1 ]]; then note "ninguna NVIDIA libre: el contenedor irá sin tarjeta (CPU); la integrada se puede dar con --gpu all o --gpu-device" "no NVIDIA card is free: the container goes with no card (CPU); the integrated one can be given with --gpu all or --gpu-device"
        elif awk -F'\t' '($7 == "nvidia" && ($4 == "host" || $4 == "free")) || ($7 != "nvidia" && $4 == "host") {f = 1} END {exit !f}' <<<"$CARDS"; then note "sin tarjeta: el contenedor irá en CPU" "no card: the container will run on the CPU"
        else note "ninguna libre: el contenedor irá sin tarjeta (CPU)" "none is free: the container goes with no card (CPU)"; fi
    fi
}

# secure_boot_guide: what Secure Boot is doing here, and how to get out of it. Said in full, because whoever reads it may never have opened the BIOS.
secure_boot_guide() {
    echo
    say "Secure Boot está activado en el firmware de esta máquina, y con él el driver de NVIDIA no se puede cargar: el kernel solo carga módulos firmados, y el que se compila aquí no lo está." \
        "Secure Boot is turned on in this machine's firmware, and with it the NVIDIA driver cannot be loaded: the kernel only loads signed modules, and the one built here is not signed."
    say "Es el ajuste del firmware de la máquina física (el menú BIOS/UEFI de la placa, al que se entra pulsando una tecla al encender), no la opción «BIOS» que Proxmox muestra en cada máquina virtual: esa es la de la propia VM y no se toca. Puedes comprobarlo con: mokutil --sb-state" \
        "This is the firmware setting of the physical machine (the motherboard's BIOS/UEFI menu, which you reach by pressing a key at power-on), not the \"BIOS\" option that Proxmox shows for each virtual machine: that one is the VM's own and is left as it is. You can check it with: mokutil --sb-state"
    echo
    say "Para darle la tarjeta al contenedor tienes dos caminos:" "To give the card to the container you have two ways:"
    echo "  A) $(m "Desactivar Secure Boot (lo más sencillo):" "Turn Secure Boot off (the simplest):")"
    echo "       1. $(m "Reinicia este equipo y entra en la BIOS/UEFI (normalmente con Supr o F2 nada más arrancar)." "Reboot this machine and enter the BIOS/UEFI (usually Del or F2 as it starts).")"
    echo "       2. $(m "Busca «Secure Boot» (en Security o en Boot) y ponlo en Disabled. En algunas placas hay que cambiar antes su modo a «Custom»." "Find \"Secure Boot\" (under Security or Boot) and set it to Disabled. On some boards you first have to change its mode to \"Custom\".")"
    echo "       3. $(m "Guarda, arranca Proxmox de nuevo y comprueba:   mokutil --sb-state   (debe decir: SecureBoot disabled)" "Save, boot Proxmox again and check:   mokutil --sb-state   (it must say: SecureBoot disabled)")"
    echo "       4. $(m "Vuelve a ejecutar este script." "Run this script again.")"
    echo "     $(m "Ojo: reiniciar el equipo apaga todas las máquinas virtuales y contenedores que estén en marcha. Desactivarlo no cambia la configuración de tus máquinas virtuales." "Mind that rebooting stops every virtual machine and container that is running. Turning it off does not change your virtual machines' settings.")"
    echo "  B) $(m "Mantener Secure Boot y firmar el módulo con una clave tuya (MOK): hace falta un reinicio con la consola delante para confirmar la clave. Este script todavía no lo hace; mira https://wiki.debian.org/SecureBoot" "Keep Secure Boot and sign the module with a key of your own (MOK): it needs a reboot with the console in front to confirm the key. This script does not do it yet; see https://wiki.debian.org/SecureBoot")"
    echo
    say "O sigue ahora sin la tarjeta (el contenedor irá en CPU): vuelve a ejecutarlo con --gpu none." "Or go on now without the card (the container will run on the CPU): run it again with --gpu none."
    echo
}
secure_boot_on() { # the SecureBoot variable of the firmware: its last byte is 1 when it is on
    local f; f="$(ls "$EFIVAR_DIR"/SecureBoot-* 2>/dev/null | head -1 || true)"
    [[ -n "$f" ]] || return 1
    [[ "$(od -An -t u1 "$f" 2>/dev/null | awk '{print $NF}')" == 1 ]]
}
kernel_floor_major() { # the oldest driver branch that builds against this kernel: 580 from 6.17 on and for every 7.x
    local maj="${KERNEL%%.*}" min="${KERNEL#*.}"; min="${min%%.*}"
    maj=$((10#${maj:-0})); min=$((10#${min:-0}))
    if (( maj * 1000 + min >= 6017 )); then echo 580; else echo 570; fi
}
nvidia_supports() { # version device-id: the page of supported cards of that version lists the device (a driver may build and still refuse the card at probe)
    local page; page="$(curl -fsSL -m 30 "$NVIDIA_URL/$1/README/supportedchips.html" 2>/dev/null | awk '/legacy GPUs that are no longer supported/ {exit} {print}' || true)"
    [[ -n "$page" ]] || return 2
    grep -aiqE "<tr[[:space:]]+id=\"devid${2}" <<<"$page"
}
nvidia_run_exists() { curl -fsSIL -m 30 "$NVIDIA_URL/$1/NVIDIA-Linux-x86_64-$1.run" >/dev/null 2>&1; }
choose_driver_version() { # sets DRIVER_VERSION (one that supports every chosen card) or dies, before anything is installed
    DRIVER_VERSION=""
    local want="$NVIDIA_DRIVER" floor v rc cands name devid ok cards
    floor="$(kernel_floor_major)"
    if [[ -n "$want" ]]; then cands="$want"
    else
        cands="$(curl -fsSL -m 30 "$NVIDIA_URL/" 2>/dev/null | grep -oE "href=[\"']${floor}\.[0-9]+(\.[0-9]+)?/[\"']" | grep -oE "[0-9.]+[0-9]" | sort -Vr | head -3 || true)"
        if [[ -z "$cands" ]]; then
            die "no pude ver las versiones de NVIDIA (¿hay red?)" "I could not read the NVIDIA versions (is there network?)"
        fi
    fi
    for v in $cands; do
        nvidia_run_exists "$v" || continue
        ok=1
        while IFS=$'\t' read -r _ name _ _ _ devid _; do
            rc=0; nvidia_supports "$v" "$devid" || rc=$?
            [[ "$rc" == 0 || ( "$rc" == 2 && -n "$want" ) ]] || { ok=0; break; }
        done <<<"$SEL_NV"
        if [[ "$ok" == 1 ]]; then DRIVER_VERSION="$v"; return 0; fi
    done
    cards="$(awk -F'\t' 'NF {printf "%s%s, 10de:%s", sep, $2, $6; sep = "; "}' <<<"$SEL_NV")"
    die "ninguna versión de NVIDIA de la rama $floor soporta tu tarjeta ($cards) y compila con tu kernel ($KERNEL): no instalo nada. Prueba otra con --nvidia-driver" \
        "no NVIDIA version of the $floor branch supports your card ($cards) and builds with your kernel ($KERNEL): I install nothing. Try another with --nvidia-driver"
}

apt_mismatch() { # a codename in the apt sources that is not the system's: installing packages would mix two Debians
    local os found w
    os="$(sed -n 's/^VERSION_CODENAME=//p' "$OS_RELEASE" 2>/dev/null | head -1)"
    found="$(grep -rhsoE '\b(bullseye|bookworm|trixie|forky)\b' "$APT_DIR/sources.list" "$APT_DIR/sources.list.d" 2>/dev/null | sort -u | tr '\n' ' ' || true)"
    for w in $found; do if [[ "$w" != "$os" ]]; then echo "$os|$found"; return 0; fi; done
    return 1
}
missing_build_tools() { # what the compile of the module needs and the host lacks
    local t out=""
    for t in gcc make dkms; do command -v "$t" >/dev/null 2>&1 || out+="$t "; done
    if ! dpkg -s "proxmox-headers-$KERNEL" >/dev/null 2>&1 && ! dpkg -s "pve-headers-$KERNEL" >/dev/null 2>&1; then out+="proxmox-headers-$KERNEL "; fi
    printf '%s' "$out"
}

# --- the driver on the host ---------------------------------------------------------------------------------------------------------------------------------
install_host_driver() {
    local ver="$DRIVER_VERSION" run miss mm
    run="$WORK/NVIDIA-Linux-x86_64-$DRIVER_VERSION.run"
    step "driver NVIDIA $ver en el host (compila un módulo del kernel: tarda unos minutos y casi no se ve nada mientras tanto; no está colgado)" "NVIDIA driver $ver on the host (it compiles a kernel module: it takes a few minutes and almost nothing shows meanwhile; it is not stuck)"
    miss="$(missing_build_tools)"
    if [[ -n "$miss" ]]; then
        if mm="$(apt_mismatch)"; then
            die "faltan herramientas ($miss) pero las fuentes de apt hablan de otro Debian ($mm): instalarlas mezclaría dos versiones. Busca las líneas con: grep -rn -E 'bullseye|bookworm|trixie' /etc/apt/ y deja solo el nombre de tu versión (la primera, antes del |); luego apt update y vuelve a ejecutar. No se cambió nada." \
                "tools are missing ($miss) but the apt sources name another Debian ($mm): installing them would mix two versions. Find the lines with: grep -rn -E 'bullseye|bookworm|trixie' /etc/apt/ and leave only the name of your version (the first one, before the |); then apt update and run this again. Nothing was changed."
        fi
        note "se descargan e instalan las herramientas para compilar el módulo del driver (build-essential, dkms y las cabeceras del kernel $KERNEL): unos 250 MB, uno o dos minutos" "downloading and installing the tools that compile the driver module (build-essential, dkms and the headers of kernel $KERNEL): about 250 MB, a minute or two"
        apt_host install -y build-essential dkms "proxmox-headers-$KERNEL"
    fi
    run mkdir -p "$WORK"
    if [[ "$DRY" == 1 || ! -s "$run" ]]; then
        note "se descarga el instalador del driver $ver de NVIDIA: unos 350 MB (de 1 a 5 minutos según tu conexión), y luego se compila el módulo (otros 2 a 5 minutos)" "downloading NVIDIA's installer of driver $ver: about 350 MB (1 to 5 minutes depending on your connection), then the module is compiled (another 2 to 5)"
        run curl -fsSL -o "$run" "$NVIDIA_URL/$ver/NVIDIA-Linux-x86_64-$ver.run"
    fi
    write_file "$ETC/modprobe.d/veritmo-nvidia.conf" <<EOF
# Written by veritmo-lxc.sh: the NVIDIA driver is for the host's free card; the cards reserved for virtual machines are claimed by vfio-pci first.
blacklist nouveau
blacklist nova_core
options nouveau modeset=0
softdep nvidia pre: vfio-pci
EOF
    write_file "$ETC/modules-load.d/veritmo-nvidia.conf" <<EOF
nvidia
nvidia_uvm
EOF
    write_file "$ETC/udev/rules.d/70-veritmo-nvidia.rules" <<EOF
# Written by veritmo-lxc.sh: the device files a container needs (the compute one is made when its module loads).
KERNEL=="nvidia", RUN+="/bin/bash -c '/usr/bin/nvidia-smi -L'"
KERNEL=="nvidia_uvm", RUN+="/bin/bash -c '/usr/bin/nvidia-modprobe -c0 -u'"
EOF
    run_logged sh "$run" --silent --dkms --kernel-module-type=open --no-opengl-files
    run_logged update-initramfs -u -k all
    run modprobe nvidia
    run modprobe nvidia_uvm
    run nvidia-modprobe -c0 -u
    if [[ "$DRY" == 0 && "${DRIVER_NO_CARD_CHECK:-0}" == 0 ]]; then
        nvidia-smi -L >/dev/null 2>&1 || die "el driver se instaló pero nvidia-smi no ve ninguna tarjeta. Para deshacerlo: nvidia-installer --uninstall (y borra /etc/modprobe.d/veritmo-nvidia.conf)" \
            "the driver installed but nvidia-smi sees no card. To undo it: nvidia-installer --uninstall (and delete /etc/modprobe.d/veritmo-nvidia.conf)"
    fi
}

# the number of the device file of a card (its "minor"), which is not always the index nvidia-smi shows
gpu_minor() { # address
    local info="$PROC_NVIDIA/${1,,}/information"
    if [[ -r "$info" ]]; then sed -n 's/^Device Minor:[[:space:]]*//p' "$info" | head -1; fi
    return 0
}
find_minors() { # sets NV_MINORS: one per chosen NVIDIA card
    local addr name minor
    NV_MINORS=""
    while IFS=$'\t' read -r addr name _; do
        [[ -n "$addr" ]] || continue
        minor="$(gpu_minor "$addr")"
        if [[ -z "$minor" ]]; then
            if [[ "$DRY" == 1 ]]; then minor="<minor>"; else die "no pude saber el número de dispositivo de la tarjeta $addr" "I could not find the device number of the card $addr"; fi
        fi
        NV_MINORS+="$minor "
    done <<<"$SEL_NV"
}
is_node() { if [[ -n "${VERITMO_DEV:-}" ]]; then [[ -e "$1" ]]; else [[ -c "$1" ]]; fi; }  # a device file (a plain file stands for one in the tests)
nvidia_nodes() { # the device files to give the container
    local d n
    for n in $NV_MINORS; do if is_node "$DEV/nvidia$n"; then echo "$DEV/nvidia$n"; fi; done
    for d in "$DEV/nvidiactl" "$DEV/nvidia-uvm" "$DEV/nvidia-uvm-tools" "$DEV/nvidia-modeset"; do if is_node "$d"; then echo "$d"; fi; done
    return 0
}
nvidia_majors() {
    local d; for d in $(nvidia_nodes); do printf '%d\n' "0x$(stat -c %t "$d")"; done | sort -un | tr '\n' ' '
    return 0
}

# --- the cards, in the container's config ------------------------------------------------------------------------------------------------------------------------
cards_file() { printf '%s\n' "$ETC/veritmo-lxc/$ID.cards"; } # what was given to the container, by address: the device numbers can change with a reboot
conf_add() { # lines for the container's config: before the first snapshot section, never inside one
    local conf="$PVE_LXC_DIR/$ID.conf" l tmp
    if [[ -f "$conf" ]] && grep -q '^\[' "$conf"; then
        tmp="$(mktemp)"
        LINES_TO_ADD="$(printf '%s\n' "$@")" awk '/^\[/ && !done {print ENVIRON["LINES_TO_ADD"]; done = 1} {print}' "$conf" >"$tmp"
        cat "$tmp" >"$conf"; rm -f "$tmp"
    else
        for l in "$@"; do echo "$l" >>"$conf"; done
    fi
    for l in "$@"; do journal "added to $ID.conf: $l"; done
}
next_dev() { # the first free devN of the container
    local n=0
    while awk -v d="dev$n:" '/^\[/ {exit} $1 == d {f = 1} END {exit !f}' "$PVE_LXC_DIR/$ID.conf" 2>/dev/null; do n=$((n + 1)); done
    echo "$n"
}
# With the driver's persistence mode off, every nvidia-smi starts the driver again when nobody holds the card: seconds per call, and Veritmo asks it many times to
# read the machine (the page of /setup/ looked frozen for nine seconds). With it on the driver stays awake. A card that is shared with a virtual machine in turns
# (TURN_CARDS) is left out: with it on, the card could not be handed back to the machine.
PM_UNIT="$ETC/systemd/system/veritmo-nvidia-pm.service"
# the unit that turns persistence mode on at every boot has one line per card; "-" in front: a card that is not there (a virtual machine has it) does not fail the unit
pm_smi() { command -v nvidia-smi || echo /usr/bin/nvidia-smi; }
pm_line() { printf 'ExecStart=-%s -i 0000%s -pm 1' "$(pm_smi)" "$1"; } # address (0000:81:00.0)
pm_lines() { sed -n 's/^ExecStart=-\{0,1\}\(.*\)$/\1/p' "$PM_UNIT" 2>/dev/null | sed 's/^/ExecStart=-/' || true; }
pm_has() { grep -qF -- "-i 0000$1 -pm 1" "$PM_UNIT" 2>/dev/null; } # address
pm_write_unit() { # the ExecStart lines (none: the unit is taken away)
    local lines="$1"
    if [[ -z "$lines" ]]; then
        [[ "$DRY" == 1 || -e "$PM_UNIT" ]] || return 0
        run systemctl disable veritmo-nvidia-pm.service || true
        run rm -f "$PM_UNIT"; run systemctl daemon-reload
        return 0
    fi
    write_file "$PM_UNIT" 644 <<EOF_UNIT
[Unit]
Description=Veritmo: NVIDIA persistence mode (the driver stays awake, so nvidia-smi answers at once)
After=systemd-modules-load.service

[Service]
Type=oneshot
RemainAfterExit=yes
$lines

[Install]
WantedBy=multi-user.target
EOF_UNIT
    run systemctl daemon-reload
    run systemctl enable veritmo-nvidia-pm.service
}
pm_drop() { # address: out of the unit (the card is to be handed to a virtual machine, and with persistence on the driver would not let go of it)
    local keep; keep="$(pm_lines | grep -vF -- "-i 0000$1 -pm 1" || true)"
    pm_write_unit "$keep"
}
# With the driver's persistence mode off, every nvidia-smi starts the driver again when nobody holds the card: seconds per call, and Veritmo asks it many times to
# read the machine (the page of /setup/ looked frozen for nine seconds). With it on the driver stays awake. A card that is shared with a virtual machine in turns
# (TURN_CARDS) is left out: with it on, the card could not be handed back to the machine.
persistence_on() {
    local addr id lines smi
    [[ -n "$SEL_NV" ]] || return 0
    lines="$(pm_lines)"; smi="$(pm_smi)"
    local ids=""
    while IFS=$'\t' read -r addr _; do
        [[ -n "$addr" ]] || continue
        [[ " ${TURN_CARDS,,} " != *" ${addr,,} "* ]] || continue
        ids+="$addr "
    done <<<"$SEL_NV"
    [[ -n "$ids" ]] || return 0
    step "NVIDIA: modo persistente en el host, para que nvidia-smi conteste al momento (y se activa también al arrancar)" "NVIDIA: persistence mode on the host, so nvidia-smi answers at once (and it is turned on at every boot too)"
    for id in $ids; do
        run "$smi" -i "0000$id" -pm 1 || note "no pude activar el modo persistente de 0000$id: Veritmo funciona igual, solo tarda más en leer la máquina" "I could not turn persistence mode on for 0000$id: Veritmo works all the same, it only takes longer to read the machine"
        pm_has "$id" || lines+="${lines:+$'\n'}$(pm_line "$id")"
    done
    pm_write_unit "$lines"
}
# --- the device numbers of NVIDIA, renewed at every boot ------------------------------------------------------------------------------------------------------------
# A container gets the permission to use a device by its number ("c 510:* rwm"), and the number of nvidia-uvm is not fixed: it is given when the module loads, and
# it is another one after some boots or updates. A container with a stale number loses CUDA (the card is seen, nothing computes). So the numbers are written down
# BY NAME (ID.majors) and a small unit of the host runs before the containers start, reads /proc/devices and fixes the lines of the config that changed.
PROC_DEVICES="${VERITMO_PROC_DEVICES:-/proc/devices}"
MAJ_BIN="${VERITMO_SBIN:-/usr/local/sbin}/veritmo-majors"; MAJ_UNIT="$ETC/systemd/system/veritmo-lxc-majors.service"
majors_helper() {
cat <<'EOF_MAJ'
#!/bin/bash
# veritmo-majors: renews the device numbers of NVIDIA in the settings of the containers that Veritmo's script gave a card to.
# Written by veritmo-lxc.sh; a unit of the host runs it before the containers start. Usage: veritmo-majors DIR LXC DEVICES
#   DIR      /etc/veritmo-lxc (what the script wrote down: ID.majors, ID.cards, turn-ID.lines)
#   LXC      /etc/pve/lxc (the settings of the containers)
#   DEVICES  /proc/devices
set -u
DIR="${1:-}"; LXC="${2:-}"; DEVS="${3:-/proc/devices}"
[ -d "$DIR" ] && [ -d "$LXC" ] && [ -r "$DEVS" ] || exit 0
command -v modprobe >/dev/null 2>&1 && modprobe nvidia_uvm >/dev/null 2>&1
for rec in "$DIR"/*.majors; do
    [ -e "$rec" ] || continue
    id="$(basename "$rec" .majors)"; map=""; out=""
    while read -r name old; do
        [ -n "$name" ] || continue
        cur="$(awk -v n="$name" '/^Character devices:/ {c = 1; next} /^Block devices:/ {c = 0} c && $2 == n {print $1; exit}' "$DEVS")"
        if [ -z "$cur" ] || [ "$cur" = "$old" ]; then out="$out$name $old
"; continue; fi
        map="$map$old $cur
"; out="$out$name $cur
"
    done <"$rec"
    [ -n "$map" ] || continue
    for f in "$LXC/$id.conf" "$DIR/turn-$id.lines" "$DIR/$id.cards"; do
        [ -f "$f" ] || continue
        tmp="$(mktemp)" || continue
        MAP="$map" awk 'BEGIN {n = split(ENVIRON["MAP"], l, "\n"); for (i = 1; i <= n; i++) {split(l[i], p, " "); if (p[1] != "") to[p[1]] = p[2]}}
            /^\[/ {snap = 1}
            !snap && $1 == "lxc.cgroup2.devices.allow:" && $2 == "c" {split($3, a, ":"); if (a[1] in to) {$3 = to[a[1]] ":" a[2]; print; next}}
            $1 == "major" && ($2 in to) {print "major " to[$2]; next}
            {print}' "$f" >"$tmp" && cat "$tmp" >"$f"
        rm -f "$tmp"
    done
    printf '%s' "$out" >"$rec"
    logger -t veritmo-majors "container $id: the device numbers of NVIDIA were renewed" >/dev/null 2>&1 || true
done
exit 0
EOF_MAJ
}
dev_name() { awk -v m="$1" '/^Character devices:/ {c = 1; next} /^Block devices:/ {c = 0} c && $1 == m {print $2; exit}' "$PROC_DEVICES" 2>/dev/null || true; }
majors_install_unit() {
    write_file "$MAJ_BIN" 755 < <(majors_helper)
    write_file "$MAJ_UNIT" 644 <<EOF_UNIT
[Unit]
Description=Veritmo: renew the device numbers of NVIDIA in the containers' settings (nvidia-uvm gets another one at some boots)
After=systemd-modules-load.service
Before=pve-guests.service

[Service]
Type=oneshot
ExecStart=$MAJ_BIN $ETC/veritmo-lxc $PVE_LXC_DIR $PROC_DEVICES

[Install]
WantedBy=multi-user.target
EOF_UNIT
    run systemctl daemon-reload
    run systemctl enable veritmo-lxc-majors.service
}
majors_record() { # container-id "the numbers": written down by name, and the unit that renews them is put in
    local id="$1" mj name rec=""
    step "NVIDIA: el número de /dev/nvidia-uvm cambia en algunos arranques; se apunta por nombre y un servicio del host lo renueva antes de que arranquen los contenedores" \
         "NVIDIA: the number of /dev/nvidia-uvm changes at some boots; it is written down by name and a service of the host renews it before the containers start"
    if [[ "$DRY" == 1 ]]; then echo "+ write $ETC/veritmo-lxc/$id.majors   (name and number of each NVIDIA device, from /proc/devices)"; majors_install_unit; return 0; fi
    for mj in $2; do name="$(dev_name "$mj")"; [[ -z "$name" ]] || rec+="$name $mj"$'\n'; done
    [[ -n "$rec" ]] || { note "no encuentro los nombres de los dispositivos NVIDIA en /proc/devices: el número de nvidia-uvm no se renovará solo (se arregla con --update-gpu --id $id)" "I cannot find the names of the NVIDIA devices in /proc/devices: the number of nvidia-uvm will not be renewed by itself (--update-gpu --id $id fixes it)"; return 0; }
    mkdir -p "$ETC/veritmo-lxc"; printf '%s' "$rec" >"$ETC/veritmo-lxc/$id.majors"; journal "wrote $ETC/veritmo-lxc/$id.majors"
    majors_install_unit
}
majors_forget() { # container-id: when no container is left with a record, the unit goes too
    local f="$ETC/veritmo-lxc/$1.majors"
    [[ "$DRY" == 1 || -e "$f" ]] || return 0
    [[ "$DRY" == 1 ]] && return 0
    rm -f "$f"; journal "removed $f"
    if ! ls "$ETC/veritmo-lxc"/*.majors >/dev/null 2>&1; then
        run systemctl disable veritmo-lxc-majors.service || true
        run rm -f "$MAJ_UNIT" "$MAJ_BIN"; run systemctl daemon-reload
    fi
}

give_cards() { # SEL_NV and SEL_DRI into the container
    local majors="" devices d mj rel l conf_lines=() n addr name node gid state="" planned=0
    if [[ -n "$SEL_NV" ]]; then
        [[ "$DRY" == 1 ]] || nvidia-smi -L >/dev/null 2>&1 || true # makes the device files, when nothing has used the cards since the boot
        find_minors
        majors="$(nvidia_majors)"; devices="$(nvidia_nodes)"
        if [[ "$DRY" == 1 && -z "$devices" ]]; then
            for n in $NV_MINORS; do devices+="$DEV/nvidia$n "; done
            devices+="$DEV/nvidiactl $DEV/nvidia-uvm $DEV/nvidia-uvm-tools"; majors="<majors>"
        fi
        [[ "$DRY" == 1 || -n "$devices" ]] || die "no hay /dev/nvidia* en el host: ¿está cargado el driver?" "no /dev/nvidia* on the host: is the driver loaded?"
        step "NVIDIA: la tarjeta entra en el contenedor como dispositivos; estas líneas $([[ "$DRY" == 1 ]] && echo "se añadirían a" || echo "se añaden a") $PVE_LXC_DIR/$ID.conf" \
             "NVIDIA: the card goes into the container as devices; these lines $([[ "$DRY" == 1 ]] && echo "would be added to" || echo "are being added to") $PVE_LXC_DIR/$ID.conf"
        set -f # "c 195:* rwm" is not a file pattern
        for mj in $majors; do conf_lines+=("lxc.cgroup2.devices.allow: c $mj:* rwm"); state+="major $mj"$'\n'; done
        set +f
        for d in $devices; do rel="dev/${d#"$DEV"/}"; conf_lines+=("lxc.mount.entry: $d $rel none bind,optional,create=file"); done
        if [[ "$DRY" == 1 ]]; then for l in "${conf_lines[@]}"; do echo "  $l"; done; else conf_add "${conf_lines[@]}"; fi
        while IFS=$'\t' read -r addr name _; do state+="nvidia $addr"$'\n'; done <<<"$SEL_NV"
        majors_record "$ID" "$majors"
    else
        majors_forget "$ID"
    fi
    while IFS=$'\t' read -r addr name _; do
        [[ -n "$addr" ]] || continue
        node="$(render_node "$addr")"; gid="$(stat -c %g "$node" 2>/dev/null || true)"
        [[ "$DRY" == 1 || -n "$gid" ]] || die "no está $node en el host: ¿está cargado el driver de $name?" "$node is not on the host: is the driver of $name loaded?"
        step "$name: entra por $node, con el grupo que tiene en el host; Proxmox la sigue usando" "$name: it goes in through $node, with the group it has on the host; Proxmox goes on using it"
        if [[ "$DRY" == 1 ]]; then n="$planned"; else n="$(next_dev)"; fi
        planned=$((planned + 1))
        run pct set "$ID" "-dev$n" "$node,gid=${gid:-<gid>}"
        state+="dri $addr"$'\n'
    done <<<"$SEL_DRI"
    persistence_on
    [[ "$DRY" == 1 ]] && return 0
    if [[ -n "$state" ]]; then mkdir -p "$ETC/veritmo-lxc"; printf '%s' "$state" >"$(cards_file)"; journal "wrote $(cards_file)"; else rm -f "$(cards_file)"; fi
}
drop_cards() { # takes out of the container's config the cards given before (and only those lines)
    local conf="$PVE_LXC_DIR/$ID.conf" majors="195" key tmp
    [[ "$DRY" == 1 ]] && { echo "+ remove from $conf the lines of the cards given before"; return 0; }
    [[ -f "$conf" ]] || return 0
    mkdir -p "$WORK"; cp "$conf" "$WORK/$ID.conf.bak-$(date +%Y%m%d%H%M%S)"; journal "saved a copy of $conf in $WORK"
    for key in $(awk -v dri="$DEV/dri/" '/^\[/ {exit} /^dev[0-9]+:/ && index($2, dri) {sub(":", "", $1); print $1}' "$conf"); do run pct set "$ID" --delete "$key"; done
    if [[ -r "$(cards_file)" ]]; then majors+=" $(awk '$1 == "major" {print $2}' "$(cards_file)" | tr '\n' ' ')"; fi
    majors+=" $(NV_MINORS=""; nvidia_majors)" # the ones of the control devices as they are now
    tmp="$(mktemp)"
    awk -v nv="lxc.mount.entry: $DEV/nvidia" -v majors="$majors" '
        BEGIN {n = split(majors, list, " "); for (i = 1; i <= n; i++) gone["lxc.cgroup2.devices.allow: c " list[i] ":* rwm"] = 1}
        /^\[/ {snapshots = 1}
        !snapshots && (index($0, nv) == 1 || ($0 in gone)) {next}
        {print}' "$conf" >"$tmp"
    cat "$tmp" >"$conf"; rm -f "$tmp"
}
gpu_packages() { # what Vulkan needs inside, for the cards given
    [[ -n "$SEL_NV$SEL_DRI" ]] || return 0
    printf 'libvulkan1'
    [[ -z "$SEL_DRI" ]] || printf ' mesa-vulkan-drivers'
}
apt_inside() { # packages
    inside "export DEBIAN_FRONTEND=noninteractive LC_ALL=C; for i in \$(seq 1 60); do apt-get -o DPkg::Lock::Timeout=300 update -qq && break; [ \"\$i\" = 60 ] && exit 1; sleep 5; done; apt-get -o DPkg::Lock::Timeout=300 install -y -qq --no-install-recommends $1 >/dev/null"
}
nvidia_loaded() { awk -F'\t' '$7 == "nvidia" && $4 == "host" {f = 1} END {exit !f}' <<<"$CARDS"; }
drop_unbound() { # with the host's driver loaded, a card it has not taken yet (just freed from a virtual machine) is left out until a reboot
    local rec addr name drv state rest keep=""
    while IFS= read -r rec; do
        [[ -n "$rec" ]] || continue
        IFS=$'\t' read -r addr name drv state rest <<<"$rec"
        if [[ "$state" == host ]]; then keep+="$rec"$'\n'; continue; fi
        (( ${#GPU_DEVICES[@]} == 0 )) || die "la tarjeta $addr ($name) aún no tiene el driver NVIDIA, que en el host ya está cargado: reinicia Proxmox y vuelve a ejecutar. No se cambió nada." \
            "the card $addr ($name) does not have the NVIDIA driver yet, which the host has loaded: reboot Proxmox and run this again. Nothing was changed."
        note "$name aún no tiene el driver (¿recién liberada?): se queda fuera; reinicia Proxmox y añádela" "$name does not have the driver yet (just freed?): it is left out; reboot Proxmox and add it"
    done <<<"$SEL_NV"
    SEL_NV="${keep%$'\n'}"
}

# the userland of the host's driver in the container: the installer is unpacked on the host and copied in, so the container needs neither the download nor the memory
install_userland() {
    local ver="$1" run="$WORK/NVIDIA-Linux-x86_64-$1.run" dir="$WORK/extracted-$1"
    step "NVIDIA: el contenedor necesita el userland exactamente de la versión del driver del host ($ver); otra versión detiene CUDA con 'Driver/library version mismatch'" \
         "NVIDIA: the container needs the userland of exactly the host's driver version ($ver); another version stops CUDA with 'Driver/library version mismatch'"
    run mkdir -p "$WORK"
    if [[ "$DRY" == 1 || ! -s "$run" ]]; then
        note "se descarga el instalador del driver $ver (unos 350 MB; 1 a 5 minutos) y de él se saca lo que lleva el contenedor" "downloading the installer of driver $ver (about 350 MB; 1 to 5 minutes), and what the container gets is taken out of it"
        run curl -fsSL -o "$run" "$NVIDIA_URL/$ver/NVIDIA-Linux-x86_64-$ver.run"
    fi
    run rm -rf "$dir"
    run sh "$run" --extract-only --target "$dir"
    run tar -czf "$WORK/nvidia-$ver.tar.gz" -C "$dir" .
    run pct push "$ID" "$WORK/nvidia-$ver.tar.gz" /tmp/nvidia.tar.gz
    inside 'mkdir -p /tmp/nvidia-install && tar -xzf /tmp/nvidia.tar.gz -C /tmp/nvidia-install && /tmp/nvidia-install/nvidia-installer --no-kernel-modules --no-questions --ui=none --no-nouveau-check --no-dkms --no-install-compat32-libs >/tmp/nvidia-installer.log 2>&1; rc=$?; [ $rc = 0 ] || { echo "the NVIDIA installer failed; the end of what it said:" >&2; tail -n 25 /tmp/nvidia-installer.log >&2; }; rm -rf /tmp/nvidia-install /tmp/nvidia.tar.gz; exit $rc'
    run rm -rf "$dir" "$WORK/nvidia-$ver.tar.gz"
    inside "test \"\$(nvidia-smi --query-gpu=driver_version --format=csv,noheader | head -1)\" = '$ver' || { echo 'nvidia-smi inside does not show driver $ver' >&2; exit 1; }"
}

motd_text() { # what the container shows on login: the address, the page to manage it and what to type (written in the language of this run)
    cat <<EOS
#!/bin/bash
# Written by veritmo-lxc.sh: what is shown on login. chmod -x it to get the usual banner back.
. /etc/os-release 2>/dev/null
ip="\$(hostname -I 2>/dev/null | awk '{print \$1}')"
addr="\$(sed -n 's/^VERITMO_ADDR=//p' /etc/veritmo/env 2>/dev/null)"; port="\${addr##*:}"; port="\${port:-4666}"
token="\$(sed -n 's/^VERITMO_TOKEN=//p' /etc/veritmo/env 2>/dev/null)"
echo
echo "    Veritmo LXC Container"
echo "    🌐   Veritmo $(m "(la aplicación)" "(the app)"):   http://\${ip}:\${port}/"
echo "    ⚙️   $(m "Instalación y gestión" "Install and manage"):   http://\${ip}:\${port}/setup/"
echo "    👆   $(m "Ctrl+clic (⌘+clic en Mac) sobre un enlace lo abre: copiar tantos caracteres es de otro siglo." "Ctrl+click (⌘+click on a Mac) on a link opens it: copying that many characters is so last century.")"
# the key is shown once, apart from the addresses (an address with the key in it gets pasted into chats and tickets), with the warning not to share it
[ -n "\$token" ] && { echo; echo "    🔑   $(m "CLAVE DE ACCESO (no la compartas: da entrada completa a Veritmo; la página la pide la primera vez)" "ACCESS KEY (do not share it: it gives full access to Veritmo; the page asks for it the first time)")"; echo "         \$token"; echo; }
if systemctl is-active --quiet veritmo; then echo "    ✅   $(m "Servicio en marcha" "Service running")"; else echo "    ⚠️   $(m "El servicio está parado: journalctl -u veritmo -n 30" "The service is stopped: journalctl -u veritmo -n 30")"; fi
nvidia-smi --query-gpu=name,memory.total --format=csv,noheader 2>/dev/null | while read -r card; do echo "    🎮   $(m "Tarjeta" "Card"): \$card"; done
for node in /dev/dri/renderD*; do [ -e "\$node" ] && echo "    🎮   $(m "Tarjeta por Vulkan" "Card through Vulkan"): \$node"; done
echo "    🖥️   OS: \${PRETTY_NAME:-Linux}"
echo "    🏠   Hostname: \$(hostname)"
echo "    💡   IP: \${ip}"
$([[ -n "$SUDO_NAME" ]] && echo "systemctl is-active --quiet ssh && echo \"    🔐   SSH: ssh $SUDO_NAME@\${ip}\"")
echo "    🛠️   $(m "Estado" "Status"): systemctl status veritmo     $(m "Registro" "Log"): journalctl -u veritmo -f"
echo "    🍻   $(m "Disfrútalo. Si algo falla, seguro que no fue culpa tuya." "Enjoy it. If something breaks, it surely was not your fault.")"
echo
EOS
}
install_motd() {
    step "lo que se ve al entrar en el contenedor: la dirección, la página de gestión y cómo mirar el servicio" "what is shown on login in the container: the address, the management page and how to look at the service"
    local mv='mkdir -p /etc/update-motd.d.disabled; for f in /etc/update-motd.d/*; do [ "$f" = /etc/update-motd.d/00-veritmo ] || mv "$f" /etc/update-motd.d.disabled/; done; : > /etc/motd; rm -f /run/motd.dynamic; /etc/update-motd.d/00-veritmo >/dev/null'
    if [[ "$DRY" == 1 ]]; then echo "+ pct push $ID <the banner> /etc/update-motd.d/00-veritmo --perms 755"; motd_text | sed 's/^/  | /'; inside "$mv"; return 0; fi
    local f="$WORK/motd.$$"; mkdir -p "$WORK"; motd_text >"$f"
    run pct push "$ID" "$f" /etc/update-motd.d/00-veritmo --perms 755; rm -f "$f"
    inside "$mv"
}

# --- one card, by turns, with a virtual machine ------------------------------------------------------------------------------------------------------------------
# The card stays in the machine's settings (hostpci), so the machine starts as always. Veritmo gets it only while the machine is off: a hook of the machine
# (pre-start) stops Veritmo and hands the card back to vfio-pci, a hook of the container (pre-start) takes it when the machine is off. The logic is one small script
# (veritmo-turn) written on the host's own disk, and the hooks are snippets on the host's own disk too: root runs them, so never on a network folder.
# Nothing in /etc/modprobe.d changes: after Proxmox restarts, the card is as the machine's settings say. Everything is written down in turn-ID.conf to undo it.
VZ="${VERITMO_VZ:-/var/lib/vz}"; SBIN="${VERITMO_SBIN:-/usr/local/sbin}"; TURN_BIN="$SBIN/veritmo-turn"
turn_conf() { printf '%s\n' "$ETC/veritmo-lxc/turn-$ID.conf"; }
turn_val() { sed -n "s/^$1=//p" "$(turn_conf)" 2>/dev/null | head -n1 || true; }
turn_helper() { # the script that hands the card over, as it is written on the host
cat <<'EOF_HELPER'
#!/bin/bash
# veritmo-turn: one NVIDIA card that works for Veritmo (a container) or for a virtual machine, never for both at once.
# Written by veritmo-lxc.sh (--share-gpu-with-vm). The hooks of the machine and of the container run it; by hand:
#   veritmo-turn CONF status      who has the card now (changes nothing)
#   veritmo-turn CONF to-veritmo  gives it to Veritmo (stops and starts the container; the machine must be off)
#   veritmo-turn CONF to-vm       gives it back to the machine (stops the container)
#   veritmo-turn CONF take        the card to Veritmo with the container stopped (the script that prepares the container uses it)
# It never touches /etc/modprobe.d: after Proxmox restarts, the card is as the machine's own settings say.
set -u
CONF="${1:-}"; CMD="${2:-status}"
[ -r "$CONF" ] || { echo "veritmo-turn: cannot read '$CONF'" >&2; exit 1; }
val() { sed -n "s/^$1=//p" "$CONF" | head -n1; }
VM="$(val VM)"; CT="$(val CT)"; GPU="$(val GPU)"; LANGUI="$(val LANG)"
[ -n "$VM" ] && [ -n "$CT" ] && [ -n "$GPU" ] || { echo "veritmo-turn: $CONF is incomplete" >&2; exit 1; }
SYS="${VERITMO_TURN_SYS:-/sys}"; PROC="${VERITMO_TURN_PROC:-/proc}"; DEVDIR="${VERITMO_TURN_DEV:-/dev}"
PVE_LXC="${VERITMO_TURN_PVE_LXC:-/etc/pve/lxc}"; WAIT="${VERITMO_TURN_WAIT:-30}"
DEV="$SYS/bus/pci/devices/$GPU"; CONFCT="$PVE_LXC/$CT.conf"

t() { if [ "$LANGUI" = es ]; then printf '%s' "$1"; else printf '%s' "$2"; fi; }
log() { local s; s="$(t "$1" "$2")"; echo "[veritmo-turn] $s"; logger -t veritmo-turn -- "$s" 2>/dev/null || true; }
fail() { log "ERROR: $1" "ERROR: $2"; exit 1; }
driver() { if [ -e "$DEV/driver" ]; then basename "$(readlink -f "$DEV/driver")"; else echo none; fi; }
vm_stopped() { qm status "$VM" 2>/dev/null | grep -q stopped; }
ct_stopped() { pct status "$CT" 2>/dev/null | grep -q stopped; }
minor() { awk '/Device Minor/ {print $NF}' "$PROC/driver/nvidia/gpus/$GPU/information" 2>/dev/null; }

stop_ct() {
    ct_stopped && return 0
    log "paro Veritmo (contenedor $CT): lo que estuviera generando se corta" "I stop Veritmo (container $CT): whatever it was generating is cut"
    pct shutdown "$CT" --timeout 60 >/dev/null 2>&1 || pct stop "$CT" >/dev/null 2>&1
    ct_stopped || fail "el contenedor $CT no se ha parado" "container $CT did not stop"
}
start_ct() { ct_stopped || return 0; log "arranco Veritmo" "I start Veritmo"; pct start "$CT" || fail "el contenedor $CT no arranca" "container $CT does not start"; }
users() { # the processes that have the card's device open
    local f; for f in "$PROC"/[0-9]*/fd/*; do [ "$(readlink "$f" 2>/dev/null)" = "$DEVDIR/nvidia$1" ] && echo "$f" | awk -F/ '{print $(NF-2)}'; done | sort -u
}
switch_to() { # the driver the card is to have; in the background, so that a card that will not let go does not hold this script
    local want="$1" i
    [ "$(driver)" = "$want" ] && return 0
    echo "$want" > "$DEV/driver_override" || return 1
    ( [ -e "$DEV/driver" ] && echo "$GPU" > "$DEV/driver/unbind"; echo "$GPU" > "$SYS/bus/pci/drivers_probe" ) 2>/dev/null &
    for i in $(seq 1 "$WAIT"); do sleep 1; [ "$(driver)" = "$want" ] && return 0; done
    return 1
}
line_of() { printf 'lxc.mount.entry: %s/nvidia%s dev/nvidia%s none bind,optional,create=file' "$DEVDIR" "$1" "$1"; }
add_line() { # the container sees the card's device file; "optional": nothing happens when it is not there (the machine has the card)
    local l tmp; l="$(line_of "$1")"
    grep -qxF "$l" "$CONFCT" && return 0
    tmp="$(mktemp)"
    awk -v l="$l" '/^\[/ && !p {print l; p=1} {print} END {if (!p) print l}' "$CONFCT" > "$tmp" && cat "$tmp" > "$CONFCT" || { rm -f "$tmp"; return 1; }
    rm -f "$tmp"
    local lines; lines="$(val LINES)"
    case " $lines " in *" $1 "*) ;; *) tmp="$(mktemp)"; { grep -v '^LINES=' "$CONF"; echo "LINES=${lines:+$lines }$1"; } > "$tmp"; cat "$tmp" > "$CONF"; rm -f "$tmp" ;; esac
}
smi_id() { printf '0000%s' "$GPU"; }

to_veritmo() { # by hand: the machine is off, and the container is stopped and started
    vm_stopped || fail "la máquina $VM está encendida: apágala antes" "machine $VM is on: turn it off first"
    [ -d "$SYS/module/nvidia" ] || modprobe nvidia || fail "no está el driver de NVIDIA" "the NVIDIA driver is not there"
    stop_ct
    if ! switch_to nvidia; then start_ct; fail "la tarjeta no ha vuelto a Proxmox (driver: $(driver)); Veritmo sigue con las demás. Reiniciar Proxmox lo arregla" "the card did not come back to Proxmox (driver: $(driver)); Veritmo goes on with the others. Restarting Proxmox fixes it"; fi
    nvidia-smi >/dev/null 2>&1; sleep 1
    local n; n="$(minor)"
    [ -n "$n" ] || { start_ct; fail "el driver no reconoce la tarjeta" "the driver does not recognise the card"; }
    [ -e "$DEVDIR/nvidia$n" ] || nvidia-modprobe -c "$n" 2>/dev/null
    [ -e "$DEVDIR/nvidia$n" ] || { start_ct; fail "no existe $DEVDIR/nvidia$n" "$DEVDIR/nvidia$n does not exist"; }
    add_line "$n" || { start_ct; fail "no pude escribir $CONFCT" "I could not write $CONFCT"; }
    start_ct
    log "la tarjeta es de Veritmo" "the card is Veritmo's"
}
take() { # for the script that prepares the container: the card to the host's driver, with the machine off and the container stopped; it starts nothing
    vm_stopped || fail "la máquina $VM está encendida: apágala antes" "machine $VM is on: turn it off first"
    ct_stopped || fail "el contenedor $CT está en marcha: páralo antes" "container $CT is running: stop it first"
    [ -d "$SYS/module/nvidia" ] || modprobe nvidia || fail "no está el driver de NVIDIA" "the NVIDIA driver is not there"
    if ! switch_to nvidia; then fail "la tarjeta no ha vuelto a Proxmox (driver: $(driver)): reinicia Proxmox y vuelve a probar" "the card did not come back to Proxmox (driver: $(driver)): restart Proxmox and try again"; fi
    modprobe nvidia_uvm 2>/dev/null
    nvidia-smi >/dev/null 2>&1; sleep 1
    local n; n="$(minor)"
    [ -n "$n" ] || fail "el driver no reconoce la tarjeta" "the driver does not recognise the card"
    nvidia-modprobe -c "$n" -u 2>/dev/null
    [ -e "$DEVDIR/nvidia$n" ] || nvidia-modprobe -c "$n" 2>/dev/null
    [ -e "$DEVDIR/nvidia$n" ] || fail "no existe $DEVDIR/nvidia$n" "$DEVDIR/nvidia$n does not exist"
    log "la tarjeta es de Veritmo (número $n)" "the card is Veritmo's (number $n)"
}
to_vm() { # "hook": it is the machine's pre-start (the container goes down, and a refusal stops the machine from starting)
    local hook="${1:-}" n p
    if [ "$(driver)" = vfio-pci ]; then [ "$hook" = hook ] && stop_ct; log "la tarjeta ya está lista para la máquina" "the card is already ready for the machine"; return 0; fi
    [ "$hook" = hook ] || vm_stopped || fail "la máquina $VM ya está encendida" "machine $VM is on already"
    stop_ct
    n="$(minor)"
    p="$([ -n "$n" ] && users "$n" | tr '\n' ' ')"; p="${p% }"
    [ -z "$p" ] || { start_ct; fail "la usan los procesos $p: no la suelto" "processes $p are using the card: I do not let go of it"; }
    if [ "$(cat "$SYS/module/nvidia_drm/parameters/modeset" 2>/dev/null)" = Y ]; then
        modprobe -r nvidia_drm 2>/dev/null || { start_ct; fail "Proxmox usa la pantalla de NVIDIA (nvidia_drm): no suelto la tarjeta para no colgarla" "Proxmox uses the NVIDIA screen (nvidia_drm): I do not let go of the card, to avoid hanging it"; }
    fi
    # with persistence mode on the driver keeps the card, and it could not be handed over
    nvidia-smi -i "$(smi_id)" -pm 0 >/dev/null 2>&1
    switch_to vfio-pci || fail "la tarjeta no se ha soltado (driver: $(driver)): reinicia Proxmox para dársela a la máquina" "the card was not let go (driver: $(driver)): restart Proxmox to give it to the machine"
    log "la tarjeta está lista para la máquina" "the card is ready for the machine"
}
hook_ct() { # right before Veritmo starts; it never stops it from starting: without the card it goes on with the others
    local n
    vm_stopped || { log "la máquina $VM está encendida: Veritmo arranca solo con las demás tarjetas" "machine $VM is on: Veritmo starts with the other cards only"; return 0; }
    [ -d "$SYS/module/nvidia" ] || modprobe nvidia 2>/dev/null
    switch_to nvidia || { log "AVISO: la tarjeta no ha vuelto a Proxmox: Veritmo arranca solo con las demás" "WARNING: the card did not come back to Proxmox: Veritmo starts with the others only"; return 0; }
    nvidia-smi >/dev/null 2>&1; sleep 1
    n="$(minor)"
    [ -n "$n" ] || { log "AVISO: el driver no reconoce la tarjeta" "WARNING: the driver does not recognise the card"; return 0; }
    [ -e "$DEVDIR/nvidia$n" ] || nvidia-modprobe -c "$n" 2>/dev/null
    if ! grep -qxF "$(line_of "$n")" "$CONFCT" 2>/dev/null; then
        add_line "$n" && log "AVISO: la tarjeta ha cogido el número $n y el contenedor no lo tenía: ya está apuntado, pero esta vez arranca sin ella (páralo y vuelve a arrancarlo)" \
            "WARNING: the card took number $n and the container did not have it: it is written down now, but this time it starts without the card (stop it and start it again)"
        return 0
    fi
    log "la tarjeta es de Veritmo" "the card is Veritmo's"
}
status() {
    local d who=""; d="$(driver)"
    if [ "$d" = vfio-pci ]; then who="$(t '(para la máquina)' '(for the machine)')"; fi
    if [ "$d" = nvidia ]; then who="$(t '(en Proxmox, para Veritmo)' '(on Proxmox, for Veritmo)')"; fi
    echo "$(t 'tarjeta:  ' 'card:     ')$GPU  driver $d $who"
    echo "$(t 'máquina:  ' 'machine:  ')$VM  $(qm status "$VM" 2>/dev/null)"
    echo "Veritmo:   $CT  $(pct status "$CT" 2>/dev/null)"
    echo "nvidia_drm: $(cat "$SYS/module/nvidia_drm/parameters/modeset" 2>/dev/null || echo "$(t 'no cargado' 'not loaded')")"
}
case "$CMD" in
    status) status ;;
    to-veritmo) to_veritmo ;;
    to-vm) to_vm ;;
    take) take ;;
    hook-vm) to_vm hook ;;
    hook-ct) hook_ct ;;
    *) sed -n '2,8p' "$0"; exit 1 ;;
esac
EOF_HELPER
}
turn_find_card() { # TURN_VM (and TURN_GPU when the machine has several) → TURN_ADDR, TURN_NAME; dies when there is none
    local rec addr name drv state vm devid vendor mem key found="" n
    [[ -f "$QEMU_DIR/$TURN_VM.conf" ]] || die "no existe la máquina virtual $TURN_VM" "there is no virtual machine $TURN_VM"
    CARDS="$(gpus)"
    while IFS= read -r rec; do
        [[ -n "$rec" ]] || continue
        IFS=$'\t' read -r addr name drv state vm devid vendor mem key <<<"$rec"
        [[ "$vendor" == nvidia && "$vm" == "$TURN_VM" ]] || continue
        [[ -z "$TURN_GPU" || "${addr,,}" == "${TURN_GPU,,}" ]] || continue
        found+="$rec"$'\n'
    done <<<"$CARDS"
    n="$(grep -c . <<<"$found" || true)"
    if [[ "$n" == 0 ]]; then
        die "la máquina $TURN_VM no tiene ninguna tarjeta NVIDIA${TURN_GPU:+ ($TURN_GPU)} pasada (hostpci): no hay nada que compartir por turnos" \
            "machine $TURN_VM has no NVIDIA card${TURN_GPU:+ ($TURN_GPU)} passed through (hostpci): there is nothing to share by turns"
    elif [[ "$n" -gt 1 ]]; then
        die "la máquina $TURN_VM tiene varias tarjetas NVIDIA ($(names_of "$found")): di cuál con --turn-gpu 0000:02:00.0" "machine $TURN_VM has several NVIDIA cards ($(names_of "$found")): say which with --turn-gpu 0000:02:00.0"
    fi
    IFS=$'\t' read -r TURN_ADDR TURN_NAME TURN_DRV _ <<<"$found"; TURN_REC="$(head -n1 <<<"$found")"
    TURN_CARDS="$TURN_ADDR"
    TURN_VMNAME="$(vm_conf "$QEMU_DIR/$TURN_VM.conf" | sed -n 's/^name:[[:space:]]*//p' | head -n1)"
}
turn_expected_minor() { # the device number the card will take when the host's driver gets it: the lowest that no card of the driver has
    local used=" " f n=0
    for f in "$PROC_NVIDIA"/*/information; do [[ -e "$f" ]] && used+="$(awk '/Device Minor/ {print $NF}' "$f") "; done
    while [[ "$used" == *" $n "* ]]; do n=$((n + 1)); done
    echo "$n"
}
turn_line() { printf 'lxc.mount.entry: %s/nvidia%s dev/nvidia%s none bind,optional,create=file' "$DEV" "$1" "$1"; }
turn_ask_boot() { # who starts with Proxmox: sets TURN_BOOT (vm, container or keep)
    [[ -z "$TURN_BOOT" ]] || return 0
    if [[ "$INTERACTIVE" == 1 ]]; then
        TURN_BOOT="$(ask_choice "$(m "Quién arranca con Proxmox" "Who starts with Proxmox")" \
            "Con la tarjeta por turnos, solo uno de los dos la tiene a la vez. ¿Cuál arranca solo cuando se enciende Proxmox? (El otro lo enciendes tú, y si enciendes la máquina mientras Veritmo trabaja, Veritmo se para.)" \
            "With the card shared by turns, only one of the two has it at a time. Which one starts by itself when Proxmox starts? (You start the other, and if you start the machine while Veritmo is working, Veritmo stops.)" \
            vm "$(m "La máquina virtual $TURN_VM (Veritmo lo enciendes tú)" "The virtual machine $TURN_VM (you start Veritmo)")" \
            container "$(m "Veritmo (la máquina la enciendes tú)" "Veritmo (you start the machine)")" \
            keep "$(m "Lo dejo como está" "Leave it as it is")")" || cancelled
    else
        TURN_BOOT=keep
    fi
}
turn_hookscript_of() { awk '/^\[/ {exit} $1 == "hookscript:" {print $2}' "$1" 2>/dev/null || true; }
turn_onboot_of() { awk '/^\[/ {exit} $1 == "onboot:" {print $2}' "$1" 2>/dev/null || true; }
turn_snippets_content() { awk '/^dir: local$/ {f = 1; next} /^[a-z]+: / {f = 0} f && $1 == "content" {print $2}' "$ETC/pve/storage.cfg" 2>/dev/null || true; }
turn_needs_prep() { # a container with no NVIDIA device at all (the card of the machine is the only one, or it was made with --gpu none)
    # a dry run (and the count of steps) of a container that is not made yet: it will get the devices of the cards it is given, so the real run will not need to prepare it
    if [[ "$DRY" == 1 && -n "$SEL_NV" && ! -e "$PVE_LXC_DIR/$ID.conf" ]]; then return 1; fi
    ! grep -qs 'nvidiactl' "$PVE_LXC_DIR/$ID.conf"
}
turn_set() { # key value: in the record of the container
    local tc tmp; tc="$(turn_conf)"; tmp="$(mktemp)"
    { grep -v "^$1=" "$tc" 2>/dev/null || true; echo "$1=$2"; } >"$tmp"; cat "$tmp" >"$tc"; rm -f "$tmp"
}
turn_prepare_early() { # before anything is written: the machine must be off, and the host needs the driver (offered when it has none)
    local ver
    if [[ "$DRY" == 0 ]] && qm status "$TURN_VM" 2>/dev/null | grep -q running; then
        die "la máquina $TURN_VM está encendida y el contenedor $ID aún no tiene nada de NVIDIA: para prepararlo hay que coger la tarjeta y comprobarla dentro, y con la máquina encendida no se puede. Apágala (qm shutdown $TURN_VM) y vuelve a ejecutar este mismo comando. No se ha cambiado nada." \
            "machine $TURN_VM is on and container $ID has nothing from NVIDIA yet: to prepare it the card has to be taken and checked inside, and it cannot be while the machine is on. Turn it off (qm shutdown $TURN_VM) and run this same command again. Nothing was changed."
    fi
    ver="$(host_driver_version)"
    [[ -z "$ver" ]] || return 0
    if [[ "$INSTALL_HOST_DRIVER" != 1 ]]; then
        if [[ "$INTERACTIVE" == 1 ]] && ask_yes "El host no tiene el driver de NVIDIA, y Veritmo no puede usar la tarjeta sin él. ¿Lo instalo ahora? (compila un módulo del kernel: tarda unos minutos)" \
            "The host has no NVIDIA driver, and Veritmo cannot use the card without it. Install it now? (it compiles a kernel module: it takes a few minutes)" n; then INSTALL_HOST_DRIVER=1
        else
            die "el host no tiene el driver de NVIDIA: sin él Veritmo no puede usar la tarjeta. Añade --install-host-driver y lo instalo. No se ha cambiado nada." \
                "the host has no NVIDIA driver: Veritmo cannot use the card without it. Add --install-host-driver and I install it. Nothing was changed."
        fi
    fi
    if secure_boot_on; then secure_boot_guide; die "no se cambió nada: con Secure Boot activo no se puede cargar el driver" "nothing was changed: with Secure Boot on the driver cannot be loaded"; fi
    SEL_NV="$TURN_REC"; choose_driver_version; DRIVER_NO_CARD_CHECK=1; install_host_driver; SEL_NV=""
}
turn_prepare_late() { # the container gets everything NVIDIA needs: the card, its device files and permissions, the userland of the host's version, and a check inside
    local ver minor l major devices d rel recorded="" conf="$PVE_LXC_DIR/$ID.conf" want=() lf="$ETC/veritmo-lxc/turn-$ID.lines" tc uvm=0
    tc="$(turn_conf)"
    step "preparar el contenedor $ID para la tarjeta de NVIDIA: modulos al arrancar, la tarjeta, sus dispositivos y permisos, y el userland de la versión del host" \
         "prepare container $ID for the NVIDIA card: modules at boot, the card, its device files and permissions, and the userland of the host's version"
    ver="$(host_driver_version)"; [[ -n "$ver" || "$DRY" == 1 ]] || die "el host sigue sin driver de NVIDIA" "the host still has no NVIDIA driver"
    [[ -n "$ver" ]] || ver="<driver version>"
    # nvidia_uvm has to be there when Proxmox starts, with the card in the machine: its device is made when the module loads
    if ! grep -rqs 'nvidia_uvm' "$ETC/modules-load.d" "$ETC/modules" 2>/dev/null; then
        write_file "$ETC/modules-load.d/veritmo-nvidia-uvm.conf" 644 <<EOF_MOD
# Written by veritmo-lxc.sh (--share-gpu-with-vm): the NVIDIA modules are loaded when Proxmox starts, even if a machine has the card
nvidia
nvidia_uvm
EOF_MOD
        uvm=1
    fi
    if [[ "$DRY" == 1 ]] || pct status "$ID" 2>/dev/null | grep -q running; then run pct shutdown "$ID" --timeout 60 || run pct stop "$ID" || true; fi
    run "$TURN_BIN" "$tc" take
    SEL_NV="$TURN_REC"; find_minors; minor="${NV_MINORS%% *}"
    local majors; majors="$(nvidia_majors)"; devices="$(nvidia_nodes)"
    if [[ "$DRY" == 1 && -z "$devices" ]]; then
        for d in "$DEV/nvidia$minor" "$DEV/nvidiactl" "$DEV/nvidia-uvm" "$DEV/nvidia-uvm-tools"; do devices+="$d "; done; majors="<majors>"
    fi
    [[ "$DRY" == 1 || -n "$devices" ]] || die "no hay /dev/nvidia* en el host después de coger la tarjeta" "there is no /dev/nvidia* on the host after taking the card"
    set -f
    for major in $majors; do want+=("lxc.cgroup2.devices.allow: c $major:* rwm"); done
    set +f
    for d in $devices; do rel="dev/${d#"$DEV"/}"; want+=("lxc.mount.entry: $d $rel none bind,optional,create=file"); done
    for l in "${want[@]}"; do
        if grep -qxF "$l" "$conf" 2>/dev/null; then continue; fi # one the container had already (ProxMenux's, say) is not ours: it is not written down to be removed
        recorded+="$l"$'\n'
    done
    if [[ -n "$recorded" ]]; then
        if [[ "$DRY" == 1 ]]; then while IFS= read -r l; do [[ -z "$l" ]] || echo "+ add to $conf: $l"; done <<<"$recorded"
        else
            mkdir -p "$ETC/veritmo-lxc"; printf '%s' "$recorded" >"$lf"
            local arr=(); while IFS= read -r l; do [[ -z "$l" ]] || arr+=("$l"); done <<<"$recorded"
            conf_add "${arr[@]}"
        fi
    fi
    if [[ "$DRY" == 0 ]]; then turn_set LINES "$minor"; turn_set PREPARED 1; turn_set UVM_CONF "$uvm"; fi
    [[ -e "$ETC/veritmo-lxc/$ID.majors" ]] || majors_record "$ID" "$majors"
    run pct start "$ID"
    if [[ "$DRY" == 0 ]]; then local i; for i in $(seq 1 30); do pct exec "$ID" -- true >/dev/null 2>&1 && break; sleep 2; done; fi
    # a container that brings its driver already (one made by ProxMenux, say) is not given a second one
    if [[ "$DRY" == 0 ]] && inside 'nvidia-smi -L >/dev/null 2>&1'; then
        note "el contenedor ya trae el userland de NVIDIA: no lo instalo otra vez" "the container has the NVIDIA userland already: I do not install it again"
    else
        apt_inside "libvulkan1"
        install_userland "$ver"
    fi
    if [[ "$DRY" == 1 ]]; then echo "+ pct exec $ID -- nvidia-smi -L"
    elif inside 'nvidia-smi -L'; then say "Comprobado: nvidia-smi dentro del contenedor ve la tarjeta." "Checked: nvidia-smi inside the container sees the card."
    else say "OJO: nvidia-smi dentro del contenedor no ve la tarjeta. Mira: journalctl -t veritmo-turn" "MIND: nvidia-smi inside the container does not see the card. Look: journalctl -t veritmo-turn"; fi
}
server_answers() { # does Veritmo answer inside the container? any answer will do (a 401 is one); it is given 30 s
    local listen="${ADDR%:*}" port="${ADDR##*:}"; case "$listen" in ""|0.0.0.0|"[::]") listen=127.0.0.1 ;; esac
    inside "for i in \$(seq 1 30); do curl -s -o /dev/null --max-time 2 http://$listen:$port/ && exit 0; sleep 1; done; exit 1"
}
turn_take_now() { # the end of an install or a --resume that asked for a card by turns: the container takes the card now, and the server answers again
    [[ "${TURN_DONE:-0}" == 1 ]] || return 0
    if [[ "${TURN_PREPARED_NOW:-0}" != 1 ]]; then # a container that was just prepared took the card and was checked inside already
        if qm status "$TURN_VM" 2>/dev/null | grep -q running; then
            echo
            say "La máquina $TURN_VM está encendida y tiene la tarjeta: no toco nada. Cuando la apagues, para que Veritmo la coja: pct stop $ID && pct start $ID" \
                "Machine $TURN_VM is on and has the card: I touch nothing. When you turn it off, for Veritmo to take it: pct stop $ID && pct start $ID"
            return 0
        fi
        step "reiniciar el contenedor $ID para que coja la tarjeta de la máquina $TURN_VM (está apagada), comprobar con nvidia-smi que la ve y que Veritmo contesta otra vez" \
             "restart container $ID so that it takes the card of machine $TURN_VM (it is off), check with nvidia-smi that it sees it, and that Veritmo answers again"
        run pct shutdown "$ID" --forceStop 1 --timeout 60
        run pct start "$ID"
        if [[ "$DRY" == 0 ]]; then
            local i; for i in $(seq 1 30); do pct exec "$ID" -- true >/dev/null 2>&1 && break; sleep 2; done
        fi
        if [[ "$DRY" == 1 ]]; then echo "+ pct exec $ID -- nvidia-smi -L   (it has to list $TURN_NAME)"
        elif inside "nvidia-smi -L 2>/dev/null | grep -qF '$TURN_NAME'"; then say "Comprobado: nvidia-smi dentro del contenedor ve la tarjeta $TURN_NAME." "Checked: nvidia-smi inside the container sees the card $TURN_NAME."
        else say "OJO: nvidia-smi dentro del contenedor no ve la tarjeta $TURN_NAME. Mira: journalctl -t veritmo-turn" "MIND: nvidia-smi inside the container does not see the card $TURN_NAME. Look: journalctl -t veritmo-turn"; fi
    fi
    if [[ "$DRY" == 1 ]]; then echo "+ pct exec $ID -- (waits for the server to answer)"; return 0; fi
    server_answers
}
turn_enable() { # an existing container (ID) and the machine TURN_VM: the hooks, the helper and the card's device file in the container
    local confct="$PVE_LXC_DIR/$ID.conf" vmconf="$QEMU_DIR/$TURN_VM.conf" tc vmhook cthook hs c minor mem_mb
    local vm_was ct_was added=0 prepared_was="" uvm_was=""
    tc="$(turn_conf)"; vmhook="veritmo-turn-vm-$TURN_VM.sh"; cthook="veritmo-turn-ct-$ID.sh"
    if [[ "$DRY" == 0 ]]; then pct status "$ID" >/dev/null 2>&1 || die "no existe el contenedor $ID" "there is no container $ID"; fi
    [[ -n "${TURN_ADDR:-}" ]] || turn_find_card
    if [[ -r "$tc" && "$(turn_val VM)" != "$TURN_VM" ]]; then die "el contenedor $ID ya comparte una tarjeta con la máquina $(turn_val VM): quítalo antes con --stop-sharing-gpu --id $ID" "container $ID already shares a card with machine $(turn_val VM): undo that first with --stop-sharing-gpu --id $ID"; fi
    for hs in "$(turn_hookscript_of "$vmconf")" "$(turn_hookscript_of "$confct")"; do
        [[ -z "$hs" || "$hs" == "local:snippets/$vmhook" || "$hs" == "local:snippets/$cthook" ]] || die "ya hay otro gancho (hookscript) puesto: $hs. No lo piso: quítalo o únelo a mano" "another hook script is set already: $hs. I do not overwrite it: remove it or merge it by hand"
    done
    local prep=0; if turn_needs_prep; then prep=1; fi
    if [[ "$prep" == 1 ]]; then
        if [[ "${TURN_CONFIRMED:-0}" == 1 ]] && [[ "$DRY" == 0 ]] && qm status "$TURN_VM" 2>/dev/null | grep -q running; then
            echo; say "No he preparado la tarjeta por turnos: la máquina $TURN_VM está encendida y para dejar el contenedor listo hay que coger la tarjeta. Apágala y ejecuta: bash $0 --share-gpu-with-vm $TURN_VM --id $ID" \
                "I have not set up the card by turns: machine $TURN_VM is on and to get the container ready the card has to be taken. Turn it off and run: bash $0 --share-gpu-with-vm $TURN_VM --id $ID"
            return 0
        fi
    else
        [[ -n "$(host_driver_version)" || "$DRY" == 1 ]] || die "el host no tiene un driver NVIDIA cargado: sin él Veritmo no puede usar la tarjeta (instálalo con --install-host-driver)" "the host has no NVIDIA driver loaded: Veritmo cannot use the card without it (install it with --install-host-driver)"
    fi
    turn_ask_boot
    minor="$(turn_expected_minor)"
    echo
    step "tarjeta por turnos: $TURN_NAME ($TURN_ADDR) es de la máquina $TURN_VM${TURN_VMNAME:+ ($TURN_VMNAME)} y también podrá usarla Veritmo (contenedor $ID), nunca los dos a la vez" \
         "card by turns: $TURN_NAME ($TURN_ADDR) belongs to machine $TURN_VM${TURN_VMNAME:+ ($TURN_VMNAME)} and Veritmo (container $ID) will be able to use it too, never both at once"
    echo "  - $(m "la máquina conserva la tarjeta en su configuración: arranca como siempre" "the machine keeps the card in its settings: it starts as always")"
    echo "  - $(m "un gancho en la máquina: al encenderla, Veritmo se PARA (lo que estuviera generando se corta) y la tarjeta pasa a ella" "a hook in the machine: when it is turned on, Veritmo STOPS (whatever it was generating is cut) and the card goes to it")"
    echo "  - $(m "un gancho en el contenedor: al arrancarlo, coge la tarjeta si la máquina está apagada; si no, arranca con las demás" "a hook in the container: when it starts it takes the card if the machine is off; if not, it starts with the others")"
    echo "  - $(m "los ganchos y el script ($TURN_BIN) van en el disco de este Proxmox ($VZ/snippets), nunca en una carpeta de red" "the hooks and the script ($TURN_BIN) go on this Proxmox's own disk ($VZ/snippets), never on a network folder")"
    case "$TURN_BOOT" in
        vm) echo "  - $(m "con Proxmox arranca la máquina $TURN_VM; Veritmo lo enciendes tú" "machine $TURN_VM starts with Proxmox; you start Veritmo")" ;;
        container) echo "  - $(m "con Proxmox arranca Veritmo; la máquina $TURN_VM la enciendes tú" "Veritmo starts with Proxmox; you start machine $TURN_VM")" ;;
    esac
    if [[ "$prep" == 1 ]]; then
        echo "  - $(m "el contenedor no tiene nada de NVIDIA: se prepara del todo. Con la máquina apagada se coge la tarjeta, se instalan dentro el userland de la versión del host (si no lo trae ya), los dispositivos y los permisos, y se comprueba nvidia-smi" "the container has nothing from NVIDIA: it is set up completely. With the machine off the card is taken, the userland of the host's version is installed inside (unless it brings it already), with the devices and permissions, and nvidia-smi is checked")"
        echo "  - $(m "los módulos nvidia y nvidia_uvm se cargan al arrancar Proxmox aunque la tarjeta la tenga la máquina" "the nvidia and nvidia_uvm modules are loaded when Proxmox starts even if the machine has the card")"
    fi
    echo "  - $(m "no se toca /etc/modprobe.d: al reiniciar Proxmox, todo queda como lo deja la máquina" "/etc/modprobe.d is not touched: when Proxmox restarts, everything is as the machine leaves it")"
    echo "  - $(m "para deshacerlo todo: bash $0 --stop-sharing-gpu --id $ID" "to undo it all: bash $0 --stop-sharing-gpu --id $ID")"
    if [[ "$DRY" == 0 && "$YES" == 0 && "${TURN_CONFIRMED:-0}" == 0 ]]; then
        [[ "$INTERACTIVE" == 1 ]] || die "no cambio tu sistema sin confirmación: ejecútalo en una terminal, o añade --yes" "I will not change your system without confirmation: run it in a terminal, or add --yes"
        ask_yes "¿Lo preparo?" "Shall I set it up?" n || { say "No se ha cambiado nada." "Nothing was changed."; exit 0; }
    fi
    if [[ "$prep" == 1 ]]; then turn_prepare_early; fi
    c="$(turn_snippets_content)"
    if [[ -z "$c" && "$DRY" == 0 ]]; then die "no encuentro el almacenamiento «local» de Proxmox ($ETC/pve/storage.cfg): sin él no hay dónde poner los ganchos" "I cannot find Proxmox's \"local\" storage ($ETC/pve/storage.cfg): there is nowhere to put the hooks"; fi
    run mkdir -p "$VZ/snippets"
    case ",$c," in *,snippets,*) ;; *) run pvesm set local --content "${c:+$c,}snippets"; added=1 ;; esac
    # these three are ours and are made again each time: no copies of them are kept (a copy in the snippets folder would be listed there as a hook)
    if [[ "$DRY" == 0 ]]; then rm -f "$TURN_BIN" "$VZ/snippets/$vmhook" "$VZ/snippets/$cthook"; fi
    if [[ "$DRY" == 1 ]]; then echo "+ write $TURN_BIN   (the script that hands the card over)"; else turn_helper | write_file "$TURN_BIN" 755; fi
    # with persistence mode on the driver would not let go of the card: it goes off now and out of the unit of the boot, and undoing puts it back
    local pm_was=0; pm_has "$TURN_ADDR" && pm_was=1
    if [[ "$TURN_DRV" == nvidia ]]; then run "$(pm_smi)" -i "0000$TURN_ADDR" -pm 0 || true; fi
    if [[ "$pm_was" == 1 ]]; then pm_drop "$TURN_ADDR"; fi
    vm_was="$(turn_onboot_of "$vmconf")"; ct_was="$(turn_onboot_of "$confct")"
    if [[ -r "$tc" ]]; then # done before: what it was before the first time is what undoing goes back to
        vm_was="$(turn_val VM_ONBOOT)"; ct_was="$(turn_val CT_ONBOOT)"; added="$(turn_val SNIPPETS_ADDED)"
        [[ "$vm_was" != unset ]] || vm_was=""; [[ "$ct_was" != unset ]] || ct_was=""
        [[ "$pm_was" == 1 || "$(turn_val PM_WAS)" != 1 ]] || pm_was=1
        prepared_was="$(turn_val PREPARED)"; uvm_was="$(turn_val UVM_CONF)"
        [[ "$TURN_BOOT" != keep ]] || TURN_BOOT="$(turn_val BOOT)"
    fi
    [[ "$DRY" == 1 ]] || rm -f "$tc"
    write_file "$tc" 600 <<EOF_CONF
VM=$TURN_VM
CT=$ID
GPU=$TURN_ADDR
LANG=$UI
LINES=$minor
BOOT=$TURN_BOOT
VM_ONBOOT=${vm_was:-unset}
CT_ONBOOT=${ct_was:-unset}
SNIPPETS_ADDED=$added
PM_WAS=$pm_was
PREPARED=${prepared_was:-0}
UVM_CONF=${uvm_was:-0}
VM_HOOK=$vmhook
CT_HOOK=$cthook
EOF_CONF
    local h
    for h in "$vmhook:hook-vm" "$cthook:hook-ct"; do
        write_file "$VZ/snippets/${h%%:*}" 700 <<EOF_HOOK
#!/bin/bash
# Written by veritmo-lxc.sh (--share-gpu-with-vm). Undo it all with: bash veritmo-lxc.sh --stop-sharing-gpu --id $ID
[ "\$2" = pre-start ] && exec $TURN_BIN $tc ${h##*:}
exit 0
EOF_HOOK
    done
    local vmset=(--hookscript "local:snippets/$vmhook") ctset=(--hookscript "local:snippets/$cthook")
    case "$TURN_BOOT" in
        vm) vmset+=(--onboot 1); ctset+=(--onboot 0) ;;
        container) vmset+=(--onboot 0); ctset+=(--onboot 1) ;;
    esac
    run qm set "$TURN_VM" "${vmset[@]}"
    run pct set "$ID" "${ctset[@]}"
    if [[ "$prep" == 1 ]]; then :  # the preparation writes the device lines, the card's among them
    elif [[ "$DRY" == 1 ]]; then echo "+ add to $confct: $(turn_line "$minor")"
    elif ! grep -qxF "$(turn_line "$minor")" "$confct" 2>/dev/null; then conf_add "$(turn_line "$minor")"; fi
    if [[ "$prep" == 1 ]]; then turn_prepare_late; TURN_PREPARED_NOW=1; fi
    TURN_DONE=1
    mem_mb="$(awk '/^\[/ {exit} $1 == "memory:" {print $2}' "$confct" 2>/dev/null || true)"
    echo
    say "Hecho. La tarjeta $TURN_NAME va por turnos entre la máquina $TURN_VM y Veritmo (contenedor $ID)." "Done. The card $TURN_NAME now goes by turns between machine $TURN_VM and Veritmo (container $ID)."
    if [[ "$prep" == 1 ]]; then
        echo "  $(m "El contenedor está preparado y Veritmo tiene la tarjeta ahora (la máquina está apagada). Al encender la máquina, Veritmo se para y la tarjeta pasa a ella; al arrancar Veritmo con la máquina apagada, la vuelve a coger." "The container is set up and Veritmo has the card now (the machine is off). When you turn the machine on, Veritmo stops and the card goes to it; when you start Veritmo with the machine off, it takes the card again.")"
    elif [[ "${TURN_INSTALL:-0}" == 1 ]]; then
        echo "  $(m "Veritmo la coge cada vez que arranca con la máquina apagada." "Veritmo takes it every time it starts with the machine off.")"
    else
        echo "  $(m "Veritmo la coge al arrancar, si la máquina está apagada. Si el contenedor ya estaba en marcha, páralo y vuélvelo a arrancar con la máquina apagada (pct stop $ID && pct start $ID)." "Veritmo takes it when it starts, if the machine is off. If the container was already running, stop it and start it again with the machine off (pct stop $ID && pct start $ID).")"
    fi
    echo "  $(m "OJO: al encender la máquina $TURN_VM, Veritmo se para y lo que estuviera generando se corta." "MIND: when machine $TURN_VM is turned on, Veritmo stops and whatever it was generating is cut.")"
    if [[ "$prep" == 1 ]]; then
        echo "  $(m "Recuerda: con una sola tarjeta bastan 8 GB de memoria en el contenedor; si le das otra tarjeta (--update-gpu), con dos hacen falta unos 20 GB para que trabajen a la vez." "Remember: with a single card 8 GB of memory in the container are enough; if you give it another card (--update-gpu), with two about 20 GB are needed for them to work at once.")"
    elif [[ -n "$mem_mb" && "$mem_mb" -lt 20480 ]] 2>/dev/null; then
        echo "  $(m "OJO: con dos tarjetas hacen falta unos 20 GB de memoria para que trabajen a la vez; el contenedor tiene $mem_mb MB. Súbela con: pct set $ID --memory 20480" "MIND: with two cards about 20 GB of memory are needed for them to work at once; the container has $mem_mb MB. Raise it with: pct set $ID --memory 20480")"
    else
        echo "  $(m "Recuerda: con dos tarjetas hacen falta unos 20 GB de memoria en el contenedor para que trabajen a la vez." "Remember: with two cards the container needs about 20 GB of memory for them to work at once.")"
    fi
    echo "  $(m "Quién tiene la tarjeta ahora:" "Who has the card now:")  $TURN_BIN $tc status"
    echo "  $(m "Deshacerlo todo:" "Undo it all:")  bash $0 --stop-sharing-gpu --id $ID"
}
turn_disable() { # undoes turn_enable for the container ID: it leaves the machine, the container and the host as they were before
    local tc vm confct vmconf vmhook cthook was_running=0 boot snippets vm_was ct_was l minors tmp f gpu pm_was cur prepared uvm
    tc="$(turn_conf)"
    [[ -r "$tc" ]] || die "el contenedor $ID no comparte ninguna tarjeta por turnos (no hay $tc)" "container $ID does not share a card by turns (there is no $tc)"
    vm="$(turn_val VM)"; vmhook="$(turn_val VM_HOOK)"; cthook="$(turn_val CT_HOOK)"; boot="$(turn_val BOOT)"; snippets="$(turn_val SNIPPETS_ADDED)"
    vm_was="$(turn_val VM_ONBOOT)"; ct_was="$(turn_val CT_ONBOOT)"; minors="$(turn_val LINES)"; gpu="$(turn_val GPU)"; pm_was="$(turn_val PM_WAS)"; prepared="$(turn_val PREPARED)"; uvm="$(turn_val UVM_CONF)"
    confct="$PVE_LXC_DIR/$ID.conf"; vmconf="$QEMU_DIR/$vm.conf"
    if [[ "$DRY" == 0 ]]; then pct status "$ID" >/dev/null 2>&1 || die "no existe el contenedor $ID" "there is no container $ID"; fi
    step "quitar la tarjeta por turnos del contenedor $ID y dejar la máquina $vm, el contenedor y el host como estaban" "take the card by turns out of container $ID and leave machine $vm, the container and the host as they were"
    echo "  - $(m "la tarjeta vuelve a la máquina $vm (si Veritmo la tenía, se para el contenedor un momento)" "the card goes back to machine $vm (if Veritmo had it, the container stops for a moment)")"
    echo "  - $(m "se quitan los ganchos de la máquina y del contenedor, la línea del dispositivo y el script de $SBIN" "the hooks of the machine and of the container, the device line and the script in $SBIN are removed")"
    [[ "$boot" == keep || -z "$boot" ]] || echo "  - $(m "el arranque con Proxmox de los dos vuelve a como estaba" "the start with Proxmox of both goes back to how it was")"
    if [[ "$DRY" == 0 && "$YES" == 0 ]]; then
        [[ "$INTERACTIVE" == 1 ]] || die "no cambio tu sistema sin confirmación: ejecútalo en una terminal, o añade --yes" "I will not change your system without confirmation: run it in a terminal, or add --yes"
        ask_yes "¿Lo quito?" "Shall I take it out?" n || { say "No se ha cambiado nada." "Nothing was changed."; exit 0; }
    fi
    if [[ "$DRY" == 0 ]] && pct status "$ID" 2>/dev/null | grep -q running; then was_running=1; fi
    # the card goes back to the machine first, while the hooks and the script are still there: if it cannot, nothing else is undone
    if [[ "$DRY" == 1 ]]; then echo "+ $TURN_BIN $tc to-vm"
    elif [[ -f "$vmconf" && -x "$TURN_BIN" ]] && ! qm status "$vm" 2>/dev/null | grep -q running; then
        run "$TURN_BIN" "$tc" to-vm || die "la tarjeta no se ha soltado: no he deshecho nada más. Mira el diario (journalctl -t veritmo-turn)" "the card did not let go: I have undone nothing else. See the journal (journalctl -t veritmo-turn)"
    fi
    [[ "$was_running" == 0 ]] || run pct stop "$ID" || true
    local list="" lf="$ETC/veritmo-lxc/turn-$ID.lines"
    for l in $minors; do list+="$(turn_line "$l")"$'\n'; done
    if [[ -r "$lf" ]]; then list+="$(cat "$lf")"$'\n'; fi # what the preparation wrote for this, and only that
    if [[ "$DRY" == 1 ]]; then while IFS= read -r l; do [[ -z "$l" ]] || echo "+ remove from $confct: $l"; done <<<"$list"
    elif [[ -f "$confct" ]]; then
        mkdir -p "$WORK"; cp "$confct" "$WORK/$ID.conf.bak-$(date +%Y%m%d%H%M%S)"; journal "saved a copy of $confct in $WORK"
        tmp="$(mktemp)"
        while IFS= read -r l; do [[ -z "$l" ]] || journal "removed from $ID.conf: $l"; done <<<"$list"
        LIST="$list" awk 'BEGIN {n = split(ENVIRON["LIST"], a, "\n"); for (i = 1; i <= n; i++) if (a[i] != "") gone[a[i]] = 1}
            /^\[/ {snap = 1} !snap && ($0 in gone) {next} {print}' "$confct" >"$tmp"
        cat "$tmp" >"$confct"; rm -f "$tmp"
    fi
    if [[ "$prepared" == 1 ]]; then
        run rm -f "$lf"
        [[ "$uvm" != 1 ]] || run rm -f "$ETC/modules-load.d/veritmo-nvidia-uvm.conf"
        majors_forget "$ID" # the container had nothing of NVIDIA before: the numbers written down for it go with its lines
    fi
    if [[ "$DRY" == 1 || -f "$vmconf" ]]; then
        [[ "$(turn_hookscript_of "$vmconf")" != "local:snippets/$vmhook" && "$DRY" == 0 ]] || run qm set "$vm" --delete hookscript
        case "$boot" in vm|container) if [[ "$vm_was" == unset ]]; then run qm set "$vm" --delete onboot; else run qm set "$vm" --onboot "$vm_was"; fi ;; esac
    fi
    [[ "$(turn_hookscript_of "$confct")" != "local:snippets/$cthook" && "$DRY" == 0 ]] || run pct set "$ID" --delete hookscript
    case "$boot" in vm|container) if [[ "$ct_was" == unset ]]; then run pct set "$ID" --delete onboot; else run pct set "$ID" --onboot "$ct_was"; fi ;; esac
    run rm -f "$VZ/snippets/$vmhook" "$VZ/snippets/$cthook" "$tc"
    if [[ "$DRY" == 1 ]] || ! ls "$ETC"/veritmo-lxc/turn-*.conf >/dev/null 2>&1; then run rm -f "$TURN_BIN"; fi
    if [[ "$snippets" == 1 && ( "$DRY" == 1 || -z "$(ls -A "$VZ/snippets" 2>/dev/null)" ) ]]; then
        f="$(turn_snippets_content | tr ',' '\n' | grep -vx snippets | tr '\n' ',' | sed 's/,$//' || true)"
        run pvesm set local --content "$f"
    fi
    if [[ "$pm_was" == 1 ]]; then # it had persistence mode before: back on at the boot, and now too if the host's driver has the card
        cur="$(pm_lines)"; pm_has "$gpu" || cur+="${cur:+$'\n'}$(pm_line "$gpu")"
        pm_write_unit "$cur"
        if [[ -L "$SYSFS_PCI/$gpu/driver" && "$(basename "$(readlink "$SYSFS_PCI/$gpu/driver")")" == nvidia ]]; then run "$(pm_smi)" -i "0000$gpu" -pm 1 || true; fi
    fi
    [[ "$was_running" == 0 ]] || run pct start "$ID" || true
    echo
    say "Hecho. La tarjeta $gpu ya no va por turnos: es de la máquina $vm, como antes." "Done. The card $gpu no longer goes by turns: it belongs to machine $vm, as before."
    if [[ "$prepared" == 1 ]]; then
        echo "  $(m "Se quitaron solo las líneas que se pusieron para esto en el contenedor y el fichero de módulos de arranque. El userland de NVIDIA que se instaló dentro y el driver del host se quedan (no hacen nada sin la tarjeta); para quitar el de dentro: pct exec $ID -- nvidia-installer --uninstall" "Only the lines written for this in the container and the boot modules file were removed. The NVIDIA userland installed inside and the host's driver stay (they do nothing without the card); to remove the one inside: pct exec $ID -- nvidia-installer --uninstall")"
    fi
}
turn_relines() { # after --update-gpu rewrote the container's device lines: the card by turns keeps its own
    local l
    [[ -r "$(turn_conf)" ]] || return 0
    for l in $(turn_val LINES); do
        [[ "$DRY" == 1 ]] || grep -qxF "$(turn_line "$l")" "$PVE_LXC_DIR/$ID.conf" 2>/dev/null || conf_add "$(turn_line "$l")"
    done
}

# --- update the userland of an existing container ---------------------------------------------------------------------------------------------------------------
cards_of_record() { # the cards written down when they were given: the ones that can still go
    local kind addr rec a name drv state vm devid vendor mem key picked=""
    CARDS="$(gpus)"
    [[ -z "$CARDS" ]] || list_cards
    while read -r kind addr; do
        [[ "$kind" == nvidia || "$kind" == dri ]] || continue
        rec="$(card_at "$addr")"
        if [[ -z "$rec" ]]; then note "la tarjeta $addr ya no está: se quita del contenedor" "the card $addr is not there any more: it is taken out of the container"; continue; fi
        IFS=$'\t' read -r a name drv state vm devid vendor mem key <<<"$rec"
        if can_give "$vendor" "$state"; then picked+="$rec"$'\n'
        else note "$name ya no se puede usar ($(state_text "$state" "$vm" "$vendor")): se quita del contenedor, sin tocarla" "$name cannot be used any more ($(state_text "$state" "$vm" "$vendor")): it is taken out of the container, and left as it is"; fi
    done <"$(cards_file)"
    split_cards "$picked"
}
# a container this script made and did not finish carries a tag until the last step is done: that is how a second run knows it
INCOMPLETE_TAG=veritmo-incomplete
unfinished_ct() { pct config "$1" 2>/dev/null | grep -q "^tags:.*$INCOMPLETE_TAG"; }
find_unfinished() { local id; while read -r id _; do [[ "$id" =~ ^[0-9]+$ ]] && unfinished_ct "$id" && echo "$id"; done < <(pct list 2>/dev/null) || true; }
discard_ct() { # id: stops and deletes a half-made container (the cards file of the record goes with it; the shared folders are never touched)
    run pct stop "$1" || true
    run pct destroy "$1"
    [[ "$DRY" == 1 ]] || rm -f "$ETC/veritmo-lxc/$1.cards"
    majors_forget "$1"
}
if [[ -n "$DISCARD" ]]; then
    if [[ "$DRY" == 0 ]]; then
        pct status "$DISCARD" >/dev/null 2>&1 || die "no existe el contenedor $DISCARD" "there is no container $DISCARD"
        unfinished_ct "$DISCARD" || die "el contenedor $DISCARD no está marcado como a medias por este guion ($INCOMPLETE_TAG): no lo borro. Si de verdad quieres borrarlo: pct stop $DISCARD && pct destroy $DISCARD" \
            "container $DISCARD is not marked as half-made by this script ($INCOMPLETE_TAG): I will not delete it. If you really want it gone: pct stop $DISCARD && pct destroy $DISCARD"
        if [[ "$YES" == 0 ]]; then ask_yes "¿Borro el contenedor $DISCARD, que quedó a medias? Las carpetas compartidas no se tocan." "Delete container $DISCARD, which was left half made? The shared folders are not touched." n || { say "No se ha cambiado nada." "Nothing was changed."; exit 0; }; fi
    fi
    discard_ct "$DISCARD"
    say "Borrado el contenedor $DISCARD. Vuelve a lanzar el guion para empezar de cero." "Container $DISCARD deleted. Run the script again to start from scratch."
    exit 0
fi

if [[ "$UPDATE_GPU" == 1 ]]; then
    if [[ "$DRY" == 0 ]]; then pct status "$ID" >/dev/null 2>&1 || die "no existe el contenedor $ID" "there is no container $ID"; fi
    [[ ! -r "$(turn_conf)" ]] || TURN_CARDS="$(turn_val GPU)" # a card shared by turns is not given for good: persistence mode stays off for it
    # rewrite: the device lines are made again (asked for, or known from the record). A container made before there was a record keeps the lines it has
    rewrite=0
    if (( ${#GPU_DEVICES[@]} )) || [[ "$GPU" != auto ]]; then rewrite=1; INTERACTIVE=0; choose_gpu
    elif [[ -r "$(cards_file)" ]]; then rewrite=1; cards_of_record
    fi
    ver=""
    if [[ "$rewrite" == 0 || -n "$SEL_NV" ]]; then
        if [[ "$rewrite" == 1 ]] && ! nvidia_loaded && [[ "$INSTALL_HOST_DRIVER" == 1 ]]; then
            ! secure_boot_on || { secure_boot_guide; die "no se cambió nada: con Secure Boot activo no se puede cargar el driver" "nothing was changed: with Secure Boot on the driver cannot be loaded"; }
            choose_driver_version; ver="$DRIVER_VERSION"; install_host_driver
        else
            [[ "$rewrite" == 0 ]] || ! nvidia_loaded || drop_unbound
            ver="$NVIDIA_DRIVER"; [[ -n "$ver" ]] || ver="$(host_driver_version)"
            [[ -n "$ver" ]] || die "el host no tiene un driver NVIDIA cargado (no hay con qué igualar)" "the host has no NVIDIA driver loaded (nothing to match)"
        fi
    fi
    if [[ "$DRY" == 0 ]]; then pct status "$ID" | grep -q running || run pct start "$ID"; fi
    if [[ "$rewrite" == 1 ]]; then
        drop_cards
        give_cards
        turn_relines
        [[ -z "$SEL_NV$SEL_DRI" ]] || apt_inside "$(gpu_packages)"
    fi
    if [[ -n "$ver" && ( "$rewrite" == 0 || -n "$SEL_NV" ) ]]; then
        step "el contenedor $ID recibe el userland del driver $ver del host" "the container $ID gets the NVIDIA userland of the host's driver $ver"
        install_userland "$ver"
    fi
    run pct reboot "$ID"
    check="nvidia-smi"; [[ -n "$SEL_NV" || "$rewrite" == 0 ]] || check="ls -l /dev/dri"
    say "Hecho: se ha pedido reiniciar $ID; comprueba con: pct exec $ID -- $check" "Done: restart of $ID requested; check with: pct exec $ID -- $check"
    exit 0
fi

if [[ "$UPDATE_BANNER" == 1 ]]; then
    if [[ "$DRY" == 0 ]]; then pct status "$ID" >/dev/null 2>&1 || die "no existe el contenedor $ID" "there is no container $ID"; pct status "$ID" | grep -q running || die "el contenedor $ID está parado: arráncalo (pct start $ID)" "the container $ID is stopped: start it (pct start $ID)"; fi
    install_motd
    say "Hecho: entra de nuevo en el contenedor y verás el cartel." "Done: log in to the container again and you will see the banner."
    exit 0
fi

if [[ "$STOP_SHARE" == 1 ]]; then turn_disable; exit 0; fi
if [[ -n "$TURN_VM" && -n "$ID" && "$RESUME" == 0 ]] && pct status "$ID" >/dev/null 2>&1; then turn_find_card; turn_enable; exit 0; fi

# --- the folders for the models and for what is generated -------------------------------------------------------------------------------------------------------
# pools: the LVM-thin pools of the host, "VG LV FREE-GB", the one with the most free first
pools() {
    command -v lvs >/dev/null 2>&1 || return 0
    lvs --noheadings --units g --nosuffix --separator ' ' -o vg_name,lv_name,lv_attr,lv_size,data_percent 2>/dev/null \
        | awk '$3 ~ /^t/ {printf "%s %s %.0f\n", $1, $2, $4 * (100 - $5) / 100}' | sort -k3 -nr | head -3 || true
}
size_gb() { local s="$1"; case "$s" in *[Tt]) echo $(( ${s%[Tt]} * 1024 )) ;; *) echo "${s%[Gg]}" ;; esac; }

pick_pool() { # the thin pool for the volume: the one chosen in the window, else the one with the most room
    if [[ -n "$POOL_PICK" ]]; then printf '%s\n' "$POOL_PICK"; else pools | head -1; fi
}
PLAN_HOST=()

# --- what Proxmox already has mounted ----------------------------------------------------------------------------------------------------------------------------
# Everything that touches a network folder goes through `guarded`: a NAS that does not answer must not hang the script.
mount_of() { # path → "TYPE MOUNTPOINT" of the mount it is in (read from the list of mounts: nothing of the folder itself is touched)
    awk -v p="$1" '{mp = $2; if (mp == "/" || p == mp || index(p, mp "/") == 1) if (length(mp) >= best) {best = length(mp); type = $3; at = mp}} END {if (best) print type, at}' "$PROC_MOUNTS" 2>/dev/null || true
}
is_net_type() { case "$1" in nfs*|cifs|smb*|fuse*|9p|ceph|glusterfs) return 0 ;; esac; return 1; }
is_share_root() { local type="" at=""; read -r type at <<<"$(mount_of "$1")" || true; is_net_type "$type" && [[ "$at" == "${1%/}" ]]; }
pve_storages() { # the NFS and SMB storages of Proxmox: MOUNTPOINT SOURCE KIND 0
    [[ -r "$ETC/pve/storage.cfg" ]] || return 0
    awk -v root="$MNT_PVE" '
        function out() { if (type != "" && !off) printf "%s\t%s\t%s\t0\n", (path != "" ? path : root "/" name), (type == "nfs" ? server ":" export_dir : "//" server "/" share), (type == "nfs" ? "nfs" : "smb"); type = "" }
        /^[^ \t]/ { out(); if ($1 == "nfs:" || $1 == "cifs:") { type = $1; sub(/:$/, "", type); name = $2; server = export_dir = share = path = ""; off = 0 } next }
        $1 == "server" { server = $2 } $1 == "export" { export_dir = $2 } $1 == "share" { share = $2 } $1 == "path" { path = $2 } $1 == "disable" { off = 1 }
        END { out() }' "$ETC/pve/storage.cfg"
}
network_folders() { # MOUNTPOINT SOURCE nfs|smb MOUNTED(1|0), from what is mounted, fstab and the storages of Proxmox
    {
        awk '$3 ~ /^nfs4?$/ {print $2 "\t" $1 "\tnfs\t1"} $3 ~ /^(cifs|smb3)$/ {print $2 "\t" $1 "\tsmb\t1"}' "$PROC_MOUNTS" 2>/dev/null || true
        awk '$1 ~ /^#/ {next} {sub(/\/$/, "", $2); up = ($4 ~ /x-systemd\.automount/) ? 1 : 0} $3 ~ /^nfs4?$/ {print $2 "\t" $1 "\tnfs\t" up} $3 ~ /^(cifs|smb3)$/ {print $2 "\t" $1 "\tsmb\t" up}' "$ETC/fstab" 2>/dev/null || true
        pve_storages
    } | awk -F'\t' '!seen[$1]++'
}
is_unmounted_share() { # a path of a network folder that is known and not mounted: writing there would fill the host's own disk
    local mp src kind mounted
    while IFS=$'\t' read -r mp src kind mounted; do
        [[ -n "$mp" && "$mounted" == 0 && ( "$1" == "$mp" || "$1" == "$mp"/* ) ]] && return 0
    done <<<"$(network_folders)"
    return 1
}
local_disks() { # the disks of this Proxmox mounted under /mnt/pve
    local d type at
    for d in "$MNT_PVE"/*; do
        type=""; at=""; read -r type at <<<"$(mount_of "$d")" || true
        [[ "$at" == "$d" ]] && ! is_net_type "$type" && echo "$d"
    done
    return 0
}
guarded() { # out-file command...: runs it and gives up after PROBE_SECONDS (124), leaving behind whatever is stuck
    local out="$1" pid i; shift
    "$@" >"$out" 2>/dev/null </dev/null &
    pid=$!
    for ((i = 0; i < PROBE_SECONDS * 10; i++)); do
        kill -0 "$pid" 2>/dev/null || { wait "$pid" 2>/dev/null || true; return 0; }
        sleep 0.1
    done
    disown "$pid" 2>/dev/null || true
    kill -9 "$pid" 2>/dev/null || true
    return 124
}
limited() { timeout -k 1 "$PROBE_SECONDS" "$@"; }
there() { # path: 0 when it is there, 1 when it is not, 124 when nobody answers
    local rc=0
    limited stat "$1" >/dev/null 2>&1 || rc=$?
    case "$rc" in 0) return 0 ;; 124|137) return 124 ;; *) return 1 ;; esac
}
AS_CT=()
set_as_ct() { # how to run something as the container's root is on the host (an unprivileged one is another user there)
    AS_CT=(); [[ "$PRIVILEGED" == 1 ]] || AS_CT=(setpriv "--reuid=$ROOT_UID" "--regid=$ROOT_GID" --clear-groups)
}
can_write() { # dir: a file is made there and removed, as the user the container is
    limited "${AS_CT[@]}" sh -c 'f="$1/.veritmo-write-test.$$"; : >"$f" && rm -f "$f"' sh "$1"
}
write_answer() { if can_write "$1"; then echo yes; else echo no; fi; }
probe_place() { # dir: what there is in a place, one "key=value" per line
    local p="$1" sub target write=yes models=0 free type="" at=""
    there "$p" || { [[ $? == 124 ]] && echo state=noanswer || echo state=missing; return 0; }
    free="$(limited df -Pk "$p" | awk 'NR == 2 {printf "%.0f", $4 / 1048576}')"
    if [[ -d "$p/$MODELS_SUB" ]]; then models="$(limited ls "$p/$MODELS_SUB" | grep -c . || true)"; fi
    read -r type at <<<"$(mount_of "$p")" || true
    for sub in "$MODELS_SUB" "$MEDIA_SUB"; do
        target="$p/$sub"
        if [[ ! -d "$target" ]]; then is_net_type "$type" || continue; target="$p"; fi # on a local disk the folder is made and given to the container
        if [[ "$DRY" == 1 ]]; then write=untested; elif ! can_write "$target"; then write=no; fi
    done
    printf 'state=ok\nfree=%s\nwrite=%s\nmodels=%s\n' "${free:-?}" "$write" "$models"
}
detect_folders() { # FOUND: MOUNTPOINT SOURCE KIND STATE FREE-GB WRITE MODELS, the ones with our models first
    local mp src kind mounted tmp state free write models key value rank list=""
    FOUND=""; tmp="$(mktemp)"; set_as_ct
    while IFS=$'\t' read -r mp src kind mounted; do
        [[ -n "$mp" ]] || continue
        state=unmounted; free="-"; write="-"; models=0
        if [[ "$mounted" == 1 ]]; then
            if guarded "$tmp" probe_place "$mp"; then
                state=noanswer # a probe that printed nothing was cut by its own time limits
                while IFS='=' read -r key value; do
                    case "$key" in state) state="$value" ;; free) free="$value" ;; write) write="$value" ;; models) models="$value" ;; esac
                done <"$tmp"
                [[ "$free" != "?" ]] || state=noanswer
            else state=noanswer; fi
        fi
        if [[ "$state" != ok ]]; then rank=4; elif [[ "$write" == no ]]; then rank=3; elif (( models > 0 )); then rank=1; else rank=2; fi
        list+="$rank"$'\t'"$mp"$'\t'"$src"$'\t'"$kind"$'\t'"$state"$'\t'"$free"$'\t'"$write"$'\t'"$models"$'\n'
    done <<<"$(network_folders)"
    rm -f "$tmp"
    FOUND="$(printf '%s' "$list" | sort -s -n -k1,1 | cut -f2-)"
}
folder_state() { # STATE FREE WRITE MODELS
    case "$1" in
        noanswer) m "no responde" "does not answer" ;;
        unmounted) m "no está montada" "not mounted" ;;
        missing) m "no está" "not there" ;;
        *) printf '%s GB %s · %s%s' "$2" "$(m "libres" "free")" \
            "$(case "$3" in yes) m "se puede escribir" "can be written" ;; no) m "NO se puede escribir con el usuario del contenedor" "CANNOT be written by the container's user" ;; *) m "escritura sin probar (simulación)" "writing not tested (dry run)" ;; esac)" \
            "$( (( $4 > 0 )) && m " · ya tiene nuestros modelos" " · our models are already there")" ;;
    esac
}
folder_short() { # STATE FREE WRITE MODELS, to fit in a line of a window
    case "$1" in
        ok) if [[ "$3" == no ]]; then m "sin permiso de escritura" "cannot be written"
            else printf '%s GB %s%s' "$2" "$(m "libres" "free")" "$( (( $4 > 0 )) && m " · con nuestros modelos" " · has our models")"; fi ;;
        *) folder_state "$@" ;;
    esac
}
show_folders() {
    local mp src kind state free write models server path
    [[ -n "$FOUND" ]] || return 0
    step "las carpetas de red que Proxmox ya tiene" "the network folders Proxmox already has"
    while IFS=$'\t' read -r mp src kind state free write models; do
        if [[ "$kind" == nfs ]]; then server="${src%%:/*}"; path="/${src#*:/}"; else server="${src#//}"; path="/${server#*/}"; server="${server%%/*}"; fi
        echo "  $mp — $(m "servidor" "server") $server, $(m "ruta" "path") $path (${kind^^}) · $(folder_state "$state" "$free" "$write" "$models")"
    done <<<"$FOUND"
}
network_fix() { # path type: what to do when the container's user cannot write in a network folder
    m "Arréglalo en el NAS (NFS: exporta con all_squash,anonuid=$ROOT_UID,anongid=$ROOT_GID o deja escribir al uid $ROOT_UID). Si es SMB montado por Proxmox, sus ficheros son del root del host: deja que este guion monte el recurso (--mount-models smb://SERVIDOR/recurso --mount-media smb://SERVIDOR/recurso), sin tocar el montaje de Proxmox. O usa --privileged." \
      "Fix it on the NAS (NFS: export with all_squash,anonuid=$ROOT_UID,anongid=$ROOT_GID, or let uid $ROOT_UID write). For SMB mounted by Proxmox its files belong to the host's root: let this script mount the share (--mount-models smb://SERVER/share --mount-media smb://SERVER/share), without touching Proxmox's mount. Or use --privileged."
}

existing_share() { # the volume this script made on an earlier run: it is used again, never made twice
    command -v lvs >/dev/null 2>&1 || return 1
    lvs --noheadings -o vg_name,lv_name 2>/dev/null | awk '$2 == "veritmo-share" {found = 1} END {exit !found}'
}
is_mounted() { awk -v m="$1" '$2 == m {found = 1} END {exit !found}' "$PROC_MOUNTS" 2>/dev/null; }
share_mounted() { is_mounted "$SHARE_MOUNT"; }
fill_volume() { # the folders that live in the volume of its own
    VOL_DIRS=()
    if [[ "$VOL_MODELS" == 1 ]]; then SM_HOST="$SHARE_MOUNT/models"; SM_CT=/mnt/veritmo-models; VOL_DIRS+=("$SM_HOST"); fi
    if [[ "$VOL_MEDIA" == 1 ]]; then SD_HOST="$SHARE_MOUNT/media"; SD_CT=/mnt/veritmo-media; VOL_DIRS+=("$SD_HOST"); fi
}
reuse_share() {
    if ! share_mounted && ! grep -qs "[[:space:]]$SHARE_MOUNT[[:space:]]" "$ETC/fstab"; then
        die "el volumen veritmo-share ya existe pero no está montado en $SHARE_MOUNT ni está en fstab: móntalo (mount /dev/<vg>/veritmo-share $SHARE_MOUNT) o bórralo si ya no lo quieres (lvremove)" \
            "the volume veritmo-share exists but is not mounted at $SHARE_MOUNT nor in fstab: mount it (mount /dev/<vg>/veritmo-share $SHARE_MOUNT) or remove it if you no longer want it (lvremove)"
    fi
    REUSE=1; fill_volume
    note "ya existe el volumen veritmo-share (de la vez anterior): lo uso, que yo no duplico cosas por deporte" "the volume veritmo-share already exists (from an earlier run): I use it, I do not make another one for sport"
    PLAN_HOST+=("$(m "usar el volumen veritmo-share que ya existe, en $SHARE_MOUNT (sin crear otro ni borrar nada)" "use the volume veritmo-share that already exists, at $SHARE_MOUNT (no new one, nothing removed)")")
}
decide_shares() {
    if [[ "$SHARE_ASKED" == 0 ]]; then [[ -z "$SM_HOST$SD_HOST" ]] || return 0; fi
    if [[ -z "$MAKE_VOLUME" ]] && existing_share; then
        # with no windows nobody chose between the old volume and a network folder that Proxmox has mounted: the old one is not used behind their back
        if [[ "$SHARE_ASKED" == 0 && "$WANT_REUSE" == 0 ]]; then
            detect_folders
            if [[ -n "$FOUND" ]]; then
                note "Proxmox tiene carpetas de red montadas y también está el volumen veritmo-share de otra vez: sin ventanas no elijo yo entre las dos. No uso ninguna y los modelos irán dentro del contenedor. Para el volumen: --reuse-share-volume. Para una carpeta de red: --share-models y --share-media (o --mount-models y --mount-media)" \
                     "Proxmox has network folders mounted and the volume veritmo-share from an earlier run is there too: with no windows I do not choose between them. I use neither, and the models go inside the container. For the volume: --reuse-share-volume. For a network folder: --share-models and --share-media (or --mount-models and --mount-media)"
                return 0
            fi
        fi
        if [[ "$SHARE_ASKED" == 0 || "$WANT_REUSE" == 1 ]]; then reuse_share; return 0; fi
    fi
    [[ "$SHARE_ASKED" == 1 && "$WANT_VOLUME" == 0 && -z "$MAKE_VOLUME" ]] && return 0
    local pool vg lv free want
    if [[ -z "$MAKE_VOLUME" ]]; then
        # nothing was said about folders: if there is room, offer a volume of their own; else the container keeps everything (and has to be big)
        pool="$(pick_pool)"
        if [[ -z "$pool" ]]; then
            note "no hay carpetas compartidas ni LVM-thin donde crear un volumen: el contenedor guardará los modelos dentro (necesita más disco: --disk)" \
                 "no shared folders and no LVM-thin to make a volume in: the container will keep the models inside (it needs more disk: --disk)"
            return 0
        fi
        read -r vg lv free <<<"$pool"
        want=$(( free * 70 / 100 )); (( want > 400 )) && want=400
        if (( want < 20 )); then return 0; fi
        if [[ "$WANT_VOLUME" == 1 ]]; then
            local sz
            while :; do
                sz="$(ask_text "$(m "Volumen" "Volume")" "Tamaño máximo del volumen en $vg/$lv (hay unos ${free}G libres). Solo ocupa lo que se escribe, pero el pool no debe llenarse." "Maximum size of the volume in $vg/$lv (about ${free}G are free). It takes only what is written, but the pool must not fill up." "${want}G")" || cancelled
                [[ "$sz" =~ ^[0-9]+[GgTt]$ ]] && (( $(size_gb "$sz") < free )) && break
            done
            MAKE_VOLUME="$sz"
        fi
        # making a volume is a change of the host: it is offered in a terminal, and without one it has to be asked for (--make-share-volume)
        if [[ -n "$MAKE_VOLUME" ]]; then :
        elif [[ "$INTERACTIVE" == 0 ]]; then
            note "hay sitio para un volumen de ${want}G en $vg/$lv para los modelos: en una terminal te lo ofrecería; sin ella, pídelo con --make-share-volume ${want}G (ahora los modelos irán dentro del contenedor)" \
                 "there is room for a ${want}G volume in $vg/$lv for the models: in a terminal it would offer it; without one, ask for it with --make-share-volume ${want}G (for now the models go inside the container)"
            return 0
        fi
        if [[ -n "$MAKE_VOLUME" ]]; then :
        elif ask_yes "¿Creo un volumen de ${want}G en $vg/$lv para los modelos y lo que se genera, montado en $SHARE_MOUNT? (los modelos pesan decenas de GB)" \
                   "Make a ${want}G volume in $vg/$lv for the models and what is generated, mounted at $SHARE_MOUNT? (models weigh tens of GB)" y; then MAKE_VOLUME="${want}G"; else return 0; fi
    fi
    fill_volume
    PLAN_HOST+=("$(m "crear un volumen LVM-thin de $MAKE_VOLUME, formatearlo (ext4) y montarlo en $SHARE_MOUNT (con una entrada en fstab)" "make an LVM-thin volume of $MAKE_VOLUME, format it (ext4) and mount it at $SHARE_MOUNT (with an fstab entry)")")
}
make_share_volume() {
    [[ -n "$MAKE_VOLUME" ]] || return 0
    existing_share && die "el volumen veritmo-share ya existe: no lo creo otra vez. Vuelve a ejecutar sin --make-share-volume (lo reutilizo)" "the volume veritmo-share already exists: I do not make it again. Run it again without --make-share-volume (I will use it)"
    local pool vg lv free gb
    pool="$(pick_pool)"; [[ -n "$pool" ]] || die "no hay ningún almacenamiento LVM-thin donde crear el volumen" "there is no LVM-thin storage to make the volume in"
    read -r vg lv free <<<"$pool"; gb="$(size_gb "$MAKE_VOLUME")"
    (( gb < free )) || die "el volumen pedido (${gb}G) no cabe en $vg/$lv (libres: ${free}G)" "the volume asked for (${gb}G) does not fit in $vg/$lv (free: ${free}G)"
    step "el volumen para los modelos y lo generado (un volumen thin solo ocupa lo que se escribe, pero si el pool se llena se caen más cosas: por eso el tamaño es un máximo y se programa fstrim)" \
         "the volume for the models and what is generated (a thin volume takes only what is written, but a full pool takes other things down: that is why the size is a cap and fstrim is scheduled)"
    run lvcreate -V "${gb}G" -T "$vg/$lv" -n veritmo-share
    run mkfs.ext4 -q -m 0 -L veritmo-share "/dev/$vg/veritmo-share"
    run mkdir -p "$SHARE_MOUNT"
    if [[ "$DRY" == 1 ]]; then echo "+ append to $ETC/fstab: /dev/$vg/veritmo-share $SHARE_MOUNT ext4 defaults,nofail,discard 0 2"
    else
        cp -p "$ETC/fstab" "$ETC/fstab.veritmo-bak-$(date +%Y%m%d%H%M%S)"; journal "saved a copy of $ETC/fstab"
        printf '%s\n' "/dev/$vg/veritmo-share $SHARE_MOUNT ext4 defaults,nofail,discard 0 2 # veritmo-lxc.sh" >>"$ETC/fstab"; journal "added the volume to fstab"
    fi
    [[ "$DRY" == 1 ]] || systemctl daemon-reload 2>/dev/null || true
    run mount "$SHARE_MOUNT"
    run mkdir -p "${VOL_DIRS[@]}"
    run systemctl enable --now fstrim.timer
}

mount_network() { # what spec host-dir: a network folder, mounted on the host (fstab) for the container to use
    local what="$1" spec="$2" dir="$3" type src pkg opts u g cred
    case "$spec" in
        nfs:*) type=nfs; src="${spec#nfs:}"; pkg=nfs-common; opts="defaults,_netdev,nofail" ;;
        smb://*) type=cifs; src="//${spec#smb://}"; pkg=cifs-utils; cred="${SMB_CRED:-$ETC/veritmo-smb.cred}"
            u="$ROOT_UID"; g="$ROOT_GID"; if [[ "$PRIVILEGED" == 1 ]]; then u=0; g=0; fi
            opts="credentials=$cred,uid=$u,gid=$g,file_mode=0664,dir_mode=0775,_netdev,nofail" ;;
    esac
    step "la carpeta de red $src ($what) se monta en el host, en $dir" "the network folder $src ($what) is mounted on the host, at $dir"
    local there; there="$(awk -v d="$dir" '$1 !~ /^#/ && $2 == d {print $1; exit}' "$ETC/fstab" 2>/dev/null || true)"
    if [[ -n "$there" ]]; then
        [[ "$there" == "$src" ]] || die "$dir ya es de otra carpeta de red ($there, en fstab): no la cambio. Quita esa línea o usa esa carpeta con --folder $dir" \
            "$dir already belongs to another network folder ($there, in fstab): I do not change it. Delete that line, or use that one with --folder $dir"
        note "ya estaba en fstab: la uso tal cual" "it was in fstab already: I use it as it is"
        is_mounted "$dir" || run mount "$dir"
        return 0
    fi
    if [[ "$DRY" == 1 ]]; then echo "+ apt-get install -y $pkg   (only if it is not there)"; elif ! dpkg -s "$pkg" >/dev/null 2>&1; then apt_host install -y -qq "$pkg"; fi
    if [[ "$type" == cifs && -z "$SMB_CRED" ]]; then
        if [[ "$DRY" == 1 ]]; then echo "+ write $cred (the user and password of the share; only root can read it)"
        else ( umask 077; printf 'username=%s\npassword=%s\n' "$SMB_USER" "$SMB_PASS" >"$cred" ); journal "wrote $cred"; fi
    fi
    run mkdir -p "$dir"
    if [[ "$DRY" == 1 ]]; then echo "+ append to $ETC/fstab: $src $dir $type $opts 0 0"
    else
        cp -p "$ETC/fstab" "$ETC/fstab.veritmo-bak-$(date +%Y%m%d%H%M%S)"; journal "saved a copy of $ETC/fstab"
        printf '%s\n' "$src $dir $type $opts 0 0 # veritmo-lxc.sh" >>"$ETC/fstab"; journal "added $src to fstab"
        systemctl daemon-reload 2>/dev/null || true
    fi
    run mount "$dir"
}

look_at() { # dir: dir, parent (only the one above is a folder), none, or noanswer
    local rc=0
    there "$1" || rc=$?
    [[ "$rc" != 124 ]] || { echo noanswer; return 0; }
    [[ "$rc" != 0 || ! -d "$1" ]] || { echo dir; return 0; }
    there "$(dirname "$1")" && [[ -d "$(dirname "$1")" ]] && { echo parent; return 0; }
    echo none
}
check_share() { # what host [1: a subfolder of ours, that may not be there yet]
    local what="$1" host="$2" sub="${3:-0}" target="$2" fstype="" at="" owner mode tmp answer
    if [[ "$DRY" == 1 ]]; then step "$what: $host se comprobaría en el host (existe y el contenedor puede escribir en ella)" "$what: $host would be checked on the host (it exists and the container can write in it)"; return 0; fi
    ! is_unmounted_share "$host" || die "$what: $host es una carpeta de red que ahora no está montada: escribir ahí llenaría el disco de Proxmox. Móntala (o actívala en Datacenter > Storage) y vuelve a ejecutar. No se cambió nada." \
        "$what: $host is a network folder that is not mounted now: writing there would fill Proxmox's own disk. Mount it (or enable it in Datacenter > Storage) and run this again. Nothing was changed."
    tmp="$(mktemp)"; set_as_ct
    answer=noanswer
    if guarded "$tmp" look_at "$host"; then answer="$(cat "$tmp")"; fi
    [[ -n "$answer" && "$answer" != noanswer ]] || { rm -f "$tmp"; die "$what: $host no responde (¿el NAS está apagado?). No se cambió nada." "$what: $host does not answer (is the NAS off?). Nothing was changed."; }
    if [[ "$answer" == parent && "$sub" == 1 ]]; then target="$(dirname "$host")"
    elif [[ "$answer" != dir ]]; then
        rm -f "$tmp"
        die "$what: $host no es una carpeta de este host (móntala o créala antes: Veritmo nunca crea una carpeta compartida)" "$what: $host is not a folder on this host (mount or create it first: Veritmo never makes a shared folder)"
    fi
    read -r fstype at <<<"$(mount_of "$target")" || true
    if is_net_type "$fstype"; then
        # a network share decides itself who may write: only trying says it. Nothing there is ever chown'ed or chmod'ed
        guarded "$tmp" write_answer "$target" || { rm -f "$tmp"; die "$what: $host no responde. No se cambió nada." "$what: $host does not answer. Nothing was changed."; }
        answer="$(cat "$tmp")"; rm -f "$tmp"
        [[ "$answer" == yes ]] || die "$what: $target es una carpeta de red ($fstype) y el root del contenedor (uid $ROOT_UID en el host) no puede escribir en ella. $(network_fix) No se ha creado ningún contenedor." \
            "$what: $target is a network folder ($fstype) and the root of the container (uid $ROOT_UID on the host) cannot write in it. $(network_fix) No container was made."
        return 0
    fi
    rm -f "$tmp"
    [[ "$PRIVILEGED" == 1 || "$target" != "$host" ]] && return 0 # our own subfolder on a local disk is made later and given to the container
    owner="$(stat -c %u "$host")"; mode="$(stat -c %a "$host")"
    if [[ "$owner" == "$ROOT_UID" ]] || (( (8#$mode & 2) != 0 )); then return 0; fi
    if [[ "$FIX_PERMISSIONS" == 1 ]]; then
        step "$what: $host pasa a ser del uid $ROOT_UID (el root del contenedor); lo que hay dentro no se toca" "$what: $host becomes owned by uid $ROOT_UID (the container's root); what is inside is left as it is"
        journal "chown $ROOT_UID:$ROOT_GID $host"; chown "$ROOT_UID:$ROOT_GID" "$host"
    else
        die "$what: $host es del uid $owner y el root de un contenedor sin privilegios es el uid $ROOT_UID del host, así que no podría escribir. Arréglalo con: chown $ROOT_UID:$ROOT_GID $host   (o vuelve a ejecutar con --fix-permissions, o usa --privileged). No se cambió nada." \
            "$what: $host is owned by uid $owner and the root of an unprivileged container is uid $ROOT_UID on the host, so it could not write there. Fix it with: chown $ROOT_UID:$ROOT_GID $host   (or run again with --fix-permissions, or use --privileged). Nothing was changed."
    fi
}
ensure_subfolder() { # host network(0|1): makes our own folder, when it is not there. On a network folder it is made as the container's user and nothing is chown'ed
    local host="$1" net="$2" fstype="" at=""
    [[ "$DRY" == 1 || ! -d "$host" ]] || return 0
    read -r fstype at <<<"$(mount_of "$(dirname "$host")")" || true
    if [[ "$net" == 1 ]] || is_net_type "$fstype"; then
        set_as_ct
        run "${AS_CT[@]}" mkdir -p "$host" || die "no pude crear $host con el usuario del contenedor. $(network_fix) No se ha creado ningún contenedor." \
            "I could not make $host as the container's user. $(network_fix) No container was made."
    else
        run mkdir -p "$host"
        [[ "$PRIVILEGED" == 1 ]] || run chown "$ROOT_UID:$ROOT_GID" "$host"
    fi
}

# --- the questions: password, user, network, and (in the custom mode) name, resources and isolation ------------------------------------------------------------
wizard() {
    [[ "$INTERACTIVE" == 1 ]] || return 0
    local mode ans c m2 d ssh_user=0 ssh_key=0
    if [[ "$HAVE_UI" == 1 ]]; then
        ui --title "Veritmo" --msgbox "$(m "¡Hola! Voy a montarte un contenedor ligero de Proxmox con Veritmo dentro, y a darle una tarjeta gráfica si hay una libre.\n\nTe haré unas preguntas; con Intro aceptas lo que propongo (suele ser lo sensato, no somos buenos pero sí unos cachondos, de graciosos, ¿eh? Y algo raros, también). No toco nada hasta que veas el plan completo y digas que sí.\n\nLas tarjetas de las máquinas virtuales ni las miro: lo prometo." "Hi! I am going to build you a light Proxmox container with Veritmo inside, and give it a graphics card if one is free.\n\nI will ask a few questions; Enter takes what I suggest (usually the sensible thing: we are not good, but we are funny: \"cachondos\" in Spanish, which sounds better there. And a bit weird, too). Nothing is touched until you have seen the whole plan and said yes.\n\nThe cards of virtual machines I will not even look at: promise.")" 18 74 || cancelled
    fi
    WIZ_MODE=quick
    mode="$(ask_choice "Veritmo" "¿Cómo quieres instalarlo?" "How do you want to install it?" quick \
        quick "$(m "Rápida: contraseña, red, tarjeta y carpetas" "Quick: password, network, card and folders")" \
        custom "$(m "Personalizada: también nombre, recursos y aislamiento" "Custom: also name, resources and isolation")")" || cancelled
    WIZ_MODE="$mode"
    if [[ -z "$STORAGE" ]] && command -v pvesm >/dev/null 2>&1; then
        local st_opts=() st_n=0 st_first="" sname stype sstatus stotal sused savail
        while read -r sname stype sstatus stotal sused savail _; do
            [[ "$sstatus" == active ]] || continue
            st_opts+=("$sname" "$sname ($stype, $(( ${savail:-0} / 1048576 )) GB $(m "libres" "free"))"); st_n=$((st_n + 1)); [[ -n "$st_first" ]] || st_first="$sname"
        done < <(pvesm status --content rootdir 2>/dev/null | awk 'NR > 1')
        if (( st_n > 1 )); then
            STORAGE="$(ask_choice "$(m "Almacenamiento" "Storage")" "¿En qué almacenamiento va el disco del contenedor? Aquí solo van el sistema y el programa (unos $DISK GB). Los modelos pesan decenas de GB y los vídeos, imágenes y música que generes no paran de crecer: eso va aparte, en las carpetas que eliges después." "Which storage holds the container's disk? Only the system and the program go here (about $DISK GB). The models weigh tens of GB and the videos, pictures and music you generate keep growing: those go apart, in the folders you choose next." "$st_first" "${st_opts[@]}")" || cancelled
        fi
    fi
    if [[ "$mode" == custom ]]; then
        if [[ "$NAME_GIVEN" == 0 ]]; then CT_HOSTNAME="$(ask_text "$(m "Nombre" "Name")" "Nombre del contenedor (el hostname):" "Name of the container (its hostname):" "$CT_HOSTNAME")" || cancelled; fi
        while :; do CORES="$(ask_text "$(m "Procesador" "Processor")" "¿Cuántos núcleos?" "How many cores?" "$CORES")" || cancelled; [[ "$CORES" =~ ^[0-9]+$ && "$CORES" -ge 1 ]] && break; done
        # the memory is asked once the cards are known: it depends on them (decide_memory)
        while :; do DISK="$(ask_text "$(m "Disco" "Disk")" "¿Cuántos GB de disco para el sistema y el programa? (los modelos van aparte)" "How many GB of disk for the system and the program? (the models are separate)" "$DISK")" || cancelled; [[ "$DISK" =~ ^[0-9]+$ && "$DISK" -ge 4 ]] && break; done
        BRIDGE="$(ask_text "$(m "Red" "Network")" "¿A qué puente de red lo conecto? (el normal es vmbr0)" "Which network bridge do I connect it to? (the usual one is vmbr0)" "$BRIDGE")" || cancelled
        if [[ "$PRIVILEGED" == 0 ]]; then
            c="$(ask_choice "$(m "Aislamiento" "Isolation")" \
                "En Proxmox un contenedor puede ser «sin privilegios» (su root no es el root del host: si alguien se escapa del contenedor no manda en el servidor) o «privilegiado» (más cómodo con las carpetas compartidas, pero sin ese aislamiento). Para casi todo, sin privilegios." \
                "In Proxmox a container can be \\"unprivileged\\" (its root is not the host's root: someone escaping the container does not rule the server) or \\"privileged\\" (easier with shared folders, but without that isolation). For almost everything, unprivileged." unpriv \
                unpriv "$(m "Sin privilegios (recomendado)" "Unprivileged (recommended)")" priv "$(m "Privilegiado" "Privileged")")" || cancelled
            [[ "$c" == priv ]] && PRIVILEGED=1
        fi
    fi
    if [[ -z "$ROOT_PASSWORD" ]]; then
        ROOT_PASSWORD="$(ask_secret "$(m "Contraseña" "Password")" "Contraseña de root del contenedor (prometo no apuntarla en ningún sitio). Si la dejas vacía, genero una y te la digo al final." "Root password of the container (I promise not to write it down anywhere). Leave it empty and I will make one and tell you at the end.")" || cancelled
    fi
    if [[ "$SSH_GIVEN" == 0 ]]; then
        c="$(ask_choice "SSH" "¿Cómo quieres entrar al contenedor desde otro equipo (con «ssh»)? Para un servidor es lo normal. Ubuntu no deja entrar a root con contraseña por SSH, así que lo cómodo es un usuario con sudo, o una clave pública." \
            "How do you want to log in to the container from another machine (with \"ssh\")? For a server that is the normal thing. Ubuntu does not let root in over SSH with a password, so the easy ways are a user with sudo, or a public key." user \
            user "$(m "SSH con un usuario con sudo y contraseña (recomendado)" "SSH with a user with sudo and a password (recommended)")" \
            key "$(m "SSH con una clave pública, sin contraseña (más seguro)" "SSH with a public key, no password (safer)")" \
            root "$(m "SSH y root con contraseña (menos seguro)" "SSH and root with a password (less safe)")" \
            none "$(m "Sin SSH: solo la consola de Proxmox" "No SSH: only the Proxmox console")")" || cancelled
        case "$c" in
            user) SSH=1; ssh_user=1 ;;
            key) SSH=1; ssh_key=1 ;;
            root) SSH=1; ROOT_SSH_PW=1 ;;
        esac
    fi
    if [[ -z "$SUDO_NAME" && ( "${ssh_user:-0}" == 1 || "$SSH" == 0 ) ]] && { [[ "${ssh_user:-0}" == 1 ]] || ask_yes "¿Creo también un usuario con sudo? Con él podrás entrar por SSH con contraseña (root no puede). Para solo usar la consola de Proxmox no hace falta." \
        "Make a user with sudo as well? With it you can log in by SSH with a password (root cannot). To only use the Proxmox console you do not need it." n; }; then
        while :; do SUDO_NAME="$(ask_text "$(m "Usuario" "User")" "Nombre del usuario (minúsculas, como ana):" "Name of the user (lowercase, like ana):" "")" || cancelled; [[ "$SUDO_NAME" =~ ^[a-z][a-z0-9_-]{0,30}$ && "$SUDO_NAME" != root ]] && break; done
        SUDO_PASSWORD="$(ask_secret "$(m "Contraseña" "Password")" "Contraseña de $SUDO_NAME. Si la dejas vacía, genero una." "Password of $SUDO_NAME. Leave it empty and I will make one.")" || cancelled
    fi
    if [[ "$ssh_key" == 1 && -z "$SSH_KEY" ]]; then
        while :; do SSH_KEY="$(ask_text "SSH" "Pega la clave pública (una línea; empieza por ssh-ed25519 o ssh-rsa):" "Paste the public key (one line; it starts with ssh-ed25519 or ssh-rsa):" "")" || cancelled; [[ "$SSH_KEY" =~ ^(ssh-|ecdsa-|sk-)[^[:space:]]+ ]] && break; done
    fi
    if [[ "$NET_GIVEN" == 0 ]]; then
        local gwhint nethint; gwhint="$(ip route 2>/dev/null | awk '/^default/ {print $3; exit}' || true)"; nethint="$(ip -4 -o addr show "$BRIDGE" 2>/dev/null | awk '{print $4; exit}' || true)"
        c="$(ask_choice "$(m "Dirección IP" "IP address")" \
            "¿Qué dirección IP quiere el contenedor?${nethint:+$'\n\n'Este Proxmox está en $nethint.}" "Which IP address should the container have?${nethint:+$'\n\n'This Proxmox is at $nethint.}" dhcp \
            dhcp "$(m "Automática (DHCP): la da tu router" "Automatic (DHCP): your router gives it")" static "$(m "Fija: la elijo yo" "Fixed: I choose it")")" || cancelled
        if [[ "$c" == static ]]; then
            while :; do IP="$(ask_text "$(m "Dirección IP" "IP address")" "La dirección con su prefijo, por ejemplo 192.168.1.50/24:" "The address with its prefix, for example 192.168.1.50/24:" "")" || cancelled; [[ "$IP" =~ ^[0-9a-fA-F:.]+/[0-9]+$ ]] && break; done
            while :; do GW="$(ask_text "$(m "Puerta de enlace" "Gateway")" "La puerta de enlace (normalmente tu router):" "The gateway (usually your router):" "$gwhint")" || cancelled; [[ -n "$GW" ]] && break; done
            if [[ "$mode" == custom ]]; then DNS="$(ask_text "DNS" "Servidor DNS:" "DNS server:" "${DNS:-$GW}")" || cancelled; fi
        fi
    fi
    if [[ "$ONBOOT_GIVEN" == 0 ]] && ! ask_yes "¿Lo arranco solo cada vez que arranque este Proxmox? Es lo normal para un servicio. Si este equipo lo enciendes para otras cosas (juegos, otras máquinas virtuales) y no quieres que Veritmo use la tarjeta y la memoria desde el principio, di que no y lo arrancas tú con «pct start <id>»." \
        "Start it by itself every time this Proxmox starts? That is the normal thing for a service. If you switch this machine on for other things (games, other virtual machines) and do not want Veritmo to use the card and the memory from the start, say no and start it yourself with \"pct start <id>\"." y; then ONBOOT=0; fi
    if [[ "$PROGRAM_ONLY" == 0 && -z "$FEATURES" ]]; then
        c="$(ask_choice "$(m "Qué instalo" "What to install")" \
            "¿Instalo solo el programa? Lo demás (qué funciones, las licencias y las descargas) se elige después en su página, /setup/." \
            "Install only the program? The rest (which features, the licences and the downloads) is chosen afterwards on its page, /setup/." program \
            program "$(m "Solo el programa: lo demás en /setup/ (recomendado)" "Only the program: the rest in /setup/ (recommended)")" \
            essential "$(m "Instalar ya el paquete esencial desde aquí" "Install the essential package from here now")")" || cancelled
        [[ "$c" != essential ]] || FEATURES=essential
    fi
    wizard_folders
}

PLACE=""
pick_place() { # models|media → PLACE: volume, reuse, inside, dir:/path or net:SPEC
    local which="$1" label c srv path mp src kind state free write models pool def="" d opts=()
    if [[ "$which" == models ]]; then label="$(m "los modelos (decenas de GB: lo que más pesa)" "the models (tens of GB: the heaviest thing)")"; else label="$(m "lo que Veritmo genera (vídeos, imágenes y música: crece sin parar)" "what Veritmo generates (videos, pictures and music: it never stops growing)")"; fi
    if [[ "$which" == media ]]; then opts+=(same "$(m "En el mismo sitio que los modelos, en su propia carpeta" "The same place as the models, in a folder of its own")"); def=same; fi
    while IFS=$'\t' read -r mp src kind state free write models; do
        [[ -n "$mp" ]] || continue
        opts+=("share:$mp" "$mp · $(folder_short "$state" "$free" "$write" "$models")")
        [[ -n "$def" || "$state" != ok || "$write" == no ]] || def="share:$mp"
    done <<<"$FOUND"
    pool="$(pools | head -1)"
    if existing_share; then opts+=(reuse "$(m "Disco de Proxmox: el volumen que ya creé (veritmo-share)" "Proxmox disk: the volume I already made (veritmo-share)")"); def="${def:-reuse}"
    elif [[ -n "$pool" ]]; then opts+=(volume "$(m "Disco de Proxmox: un volumen nuevo" "Proxmox disk: a new volume")"); def="${def:-volume}"; fi
    for d in $(local_disks); do opts+=("share:$d" "$(m "Disco de Proxmox:" "Proxmox disk:") $d"); done
    opts+=(folder "$(m "Una carpeta de este Proxmox que yo escribo" "A folder of this Proxmox that I type")" \
           nfs "$(m "Montar otro NAS por NFS" "Mount another NAS over NFS")" \
           smb "$(m "Montar otra carpeta de red Samba/SMB" "Mount another Samba/SMB network folder")" \
           inside "$(m "Dentro del contenedor (necesita más disco)" "Inside the container (needs more disk)")")
    def="${def:-inside}"
    while :; do
        c="$(ask_choice "$(m "Carpeta" "Folder")" "¿Dónde guardo $label? Allí uso una carpeta mía: lo que ya haya no se toca." "Where do I keep $label? I use a folder of my own there: what is in it already is left alone." "$def" "${opts[@]}")" || cancelled
        [[ "$c" == share:* ]] || break
        state=""; write=""
        while IFS=$'\t' read -r mp src kind state free write models; do [[ "$mp" == "${c#share:}" ]] && break; state=""; write=""; done <<<"$FOUND"
        [[ ( -z "$state" || "$state" == ok ) && "$write" != no ]] && break
        if [[ "$write" == no ]]; then srv="$(m "El contenedor no puede escribir en ${c#share:}." "The container cannot write in ${c#share:}.") $(network_fix)"
        else srv="$(m "${c#share:}: no responde o no está montada." "${c#share:}: it does not answer or is not mounted.")"; fi
        if [[ "$HAVE_UI" == 1 ]]; then ui --msgbox "$srv" 16 74 || true; else echo "$srv"; fi
    done
    case "$c" in
        same) PLACE=same ;;
        share:*) PLACE="dir:${c#share:}" ;;
        folder)
            while :; do
                path="$(ask_text "$(m "Carpeta" "Folder")" "Ruta de la carpeta en este Proxmox (tiene que existir), por ejemplo /mnt/disco:" "Path of the folder on this Proxmox (it must exist), for example /mnt/disk:" "")" || cancelled
                [[ "$path" == /* && "$path" != *[,\ ]* && -d "$path" ]] && break
                if [[ "$HAVE_UI" == 1 ]]; then ui --msgbox "$(m "$path no es una carpeta que exista aquí (sin comas ni espacios en la ruta)." "$path is not a folder that exists here (no commas or spaces in the path).")" 9 70 || true; else say "$path no existe." "$path does not exist."; fi
            done
            PLACE="dir:$path" ;;
        nfs)
            srv="$(ask_text "NFS" "Servidor NFS (nombre o IP del NAS):" "NFS server (name or IP of the NAS):" "")" || cancelled
            path="$(ask_text "NFS" "Carpeta exportada, por ejemplo /volume1/veritmo:" "Exported folder, for example /volume1/veritmo:" "/")" || cancelled
            PLACE="net:nfs:$srv:$path" ;;
        smb)
            srv="$(ask_text "SMB" "Recurso de red, por ejemplo //192.0.2.10/veritmo:" "Network share, for example //192.0.2.10/veritmo:" "//")" || cancelled
            if [[ -z "$SMB_CRED$SMB_USER" ]]; then
                SMB_USER="$(ask_text "SMB" "Usuario del recurso:" "User of the share:" "")" || cancelled
                SMB_PASS="$(ask_secret "SMB" "Contraseña de ese usuario:" "Password of that user:")" || cancelled
            fi
            PLACE="net:smb://${srv#//}" ;;
        *) PLACE="$c" ;;
    esac
}
apply_place() { # models|media PLACE
    local which="$1" place="$2" host="" ct="" sub=0 net="" vol=0
    case "$place" in
        volume) WANT_VOLUME=1; vol=1 ;;
        reuse) WANT_REUSE=1; vol=1 ;;
        dir:*) host="${place#dir:}"; host="${host%/}/$([[ "$which" == models ]] && echo "$MODELS_SUB" || echo "$MEDIA_SUB")"; sub=1 ;;
        net:*) net="${place#net:}" ;;
    esac
    [[ -z "$host" ]] || ct="/mnt/veritmo-$which"
    if [[ "$which" == models ]]; then SM_HOST="$host"; SM_CT="$ct"; SM_SUB="$sub"; NET_MODELS="$net"; VOL_MODELS="$vol"
    else SD_HOST="$host"; SD_CT="$ct"; SD_SUB="$sub"; NET_MEDIA="$net"; VOL_MEDIA="$vol"; fi
}
wizard_folders() {
    if [[ -n "$SM_HOST$SD_HOST$MAKE_VOLUME" ]]; then SHARE_ASKED=1; return 0; fi
    local models_place p_opts=() pv pl pf
    detect_folders
    SHARE_ASKED=1
    if [[ -n "$FOUND" ]]; then
        if [[ "$HAVE_UI" == 1 ]]; then ui --title "$(m "Carpetas de red" "Network folders")" --scrolltext --msgbox "$(show_folders)" 20 78 || true; else show_folders; fi
    fi
    pick_place models; models_place="$PLACE"
    pick_place media; [[ "$PLACE" != same ]] || PLACE="$models_place"
    apply_place models "$models_place"; apply_place media "$PLACE"
    net_paths
    if [[ "$WANT_VOLUME" == 1 && "$(pools | grep -c .)" -gt 1 ]]; then
        while read -r pv pl pf; do p_opts+=("$pv $pl $pf" "$pv/$pl ($pf GB $(m "libres" "free"))"); done < <(pools)
        POOL_PICK="$(ask_choice "$(m "Volumen" "Volume")" "¿En qué almacenamiento LVM-thin creo el volumen? Los modelos y lo generado pueden ocupar cientos de GB: elige el que tenga más espacio." "In which LVM-thin storage do I make the volume? The models and what is generated can take hundreds of GB: pick the one with the most room." "$(pools | head -1)" "${p_opts[@]}")" || cancelled
    fi
}

# --- the plan: what was found, what would be done, and the question ----------------------------------------------------------------------------------------------
echo "# $(m "Veritmo en un contenedor de Proxmox" "Veritmo in a Proxmox container")$([[ "$DRY" == 1 ]] && m " (simulación: no se hace nada)" " (dry run: nothing is done)" || true)"
if [[ "$INTERACTIVE" == 0 ]]; then
    note "sin ventanas ($([[ "$DRY" == 1 ]] && echo "--dry-run" || echo "--yes")) no se pregunta nada: se usa lo que has dado y lo habitual. Las ventanas con preguntas (carpetas, red, tarjeta) solo salen sin --dry-run ni --yes, en una terminal" \
         "with no windows ($([[ "$DRY" == 1 ]] && echo "--dry-run" || echo "--yes")) nothing is asked: what you gave and the usual defaults are used. The windows with questions (folders, network, card) only appear without --dry-run or --yes, in a terminal"
fi

# an earlier run that was cut leaves a container half made: offer to go on with it or to delete it, before asking anything else
if [[ "$DRY" == 0 && "$RESUME" == 0 ]]; then
    UNFINISHED="$(find_unfinished | tr '\n' ' ')"; UNFINISHED="${UNFINISHED% }"
    if [[ -n "$UNFINISHED" ]]; then
        first="${UNFINISHED%% *}"
        if [[ "$INTERACTIVE" == 1 ]]; then
            c="$(ask_choice "Veritmo" "Una vez anterior se cortó y dejó el contenedor $first a medias (marcado «$INCOMPLETE_TAG»). ¿Qué hago?" "An earlier run was cut and left container $first half made (tagged \"$INCOMPLETE_TAG\"). What do I do?" resume \
                resume "$(m "Seguir con él donde se quedó" "Go on with it where it stopped")" \
                discard "$(m "Borrarlo y empezar de cero (las carpetas compartidas no se tocan)" "Delete it and start from scratch (the shared folders are not touched)")" \
                new "$(m "Dejarlo y crear otro contenedor" "Leave it and make another container")")" || cancelled
            case "$c" in
                resume) RESUME=1; ID="$first" ;;
                discard) discard_ct "$first" ;;
            esac
        else
            die "hay un contenedor a medias de una vez anterior: $UNFINISHED. Para seguir con él: bash $0 --resume $first (con las mismas opciones). Para borrarlo: bash $0 --discard $first" \
                "there is a container left half made by an earlier run: $UNFINISHED. To go on with it: bash $0 --resume $first (with the same options). To delete it: bash $0 --discard $first"
        fi
    fi
fi
if [[ "$RESUME" == 1 && "$DRY" == 0 ]]; then
    pct status "$ID" >/dev/null 2>&1 || die "no existe el contenedor $ID" "there is no container $ID"
    unfinished_ct "$ID" || die "el contenedor $ID no quedó a medias por este guion (no lleva la etiqueta $INCOMPLETE_TAG): no lo toco" "container $ID was not left half made by this script (it has no $INCOMPLETE_TAG tag): I will not touch it"
    note "sigo con el contenedor $ID, que quedó a medias" "going on with container $ID, which was left half made"
fi

# the package is looked at before anything is made, in a few seconds: a host that cannot reach it (or a server that is off) says so now, not after a driver
package_url() { # the address of the package: the one given, or the latest release's
    local tag
    if [[ -n "$ARCHIVE_URL" ]]; then printf '%s' "$ARCHIVE_URL"; return 0; fi
    if [[ "$RELEASE" == latest ]]; then tag="$(curl -fsSL --connect-timeout 4 -m "$PKG_SECONDS" -o /dev/null -w '%{url_effective}' "$BASE_URL/latest" 2>/dev/null | sed 's|.*/||')" || tag=""
    else tag="$RELEASE"; fi
    [[ -n "$tag" && "$tag" != latest ]] || return 1
    printf '%s/download/%s/veritmo-%s-linux-x64.tar.gz' "$BASE_URL" "$tag" "${tag#v}"
}
# One byte is enough to know, and the moment it arrives the transfer is cut: a server that ignores ranges (python3 -m http.server) answers 200 with the whole file,
# and waiting for it to end is what used to make curl time out (28) after hundreds of MB, on a package that was there. No byte (a 4xx, a timeout, nobody) = not reachable.
reachable() { [[ "$(curl -fsSL -r 0-0 --connect-timeout 4 -m "$PKG_SECONDS" "$1" 2>/dev/null | head -c 1 | wc -c)" -gt 0 ]]; }
check_package() {
    local u bad=""
    if ! PKG_URL="$(package_url)"; then PKG_URL=""; bad="$BASE_URL/latest"
    else for u in "$PKG_URL" "$PKG_URL.sha256"; do reachable "$u" || { bad="$u"; break; }; done; fi
    [[ -n "$bad" ]] || return 0
    if [[ "$DRY" == 1 ]]; then
        note "OJO: no llego a $bad en $PKG_SECONDS s. Una instalación de verdad se pararía aquí, antes de cambiar nada" "MIND: I cannot reach $bad in $PKG_SECONDS s. A real run would stop here, before changing anything"
        return 0
    fi
    die "no llego a $bad en $PKG_SECONDS s: no he cambiado nada. Mira la red de este host; si el paquete lo sirve otra máquina (--archive-url), comprueba que está encendida" \
        "I cannot reach $bad in $PKG_SECONDS s: nothing was changed. Check this host's network; if another machine serves the package (--archive-url), check it is on"
}
check_package

wizard
gen_pw() { LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 16 || true; }
if [[ -z "$ROOT_PASSWORD" ]]; then GEN_ROOT=1; if [[ "$DRY" == 1 ]]; then ROOT_PASSWORD="<a password>"; else ROOT_PASSWORD="$(gen_pw)"; fi; fi
if [[ -n "$SUDO_NAME" && -z "$SUDO_PASSWORD" ]]; then GEN_SUDO=1; if [[ "$DRY" == 1 ]]; then SUDO_PASSWORD="<a password>"; else SUDO_PASSWORD="$(gen_pw)"; fi; fi
choose_gpu
if [[ -n "$SEL_NV" ]]; then
    if nvidia_loaded; then
        drop_unbound
        if [[ -n "$SEL_NV" ]]; then
            HOST_DRIVER_VERSION="$(host_driver_version)"
            note "el host ya tiene el driver NVIDIA $HOST_DRIVER_VERSION: el contenedor recibirá el userland de esa versión" "the host already has NVIDIA driver $HOST_DRIVER_VERSION: the container will get the userland of that version"
        fi
    elif secure_boot_on; then
        secure_boot_guide
        if [[ "$GPU" == nvidia ]]; then
            die "no se cambió nada: has pedido la tarjeta (--gpu nvidia) y con Secure Boot activo no se puede" "nothing was changed: you asked for the card (--gpu nvidia) and with Secure Boot on it cannot be done"
        fi
        # a card that was wanted is not quietly left out: in a terminal the container without it has to be asked for
        if [[ "$INTERACTIVE" == 1 ]] && ! ask_yes "¿Creo ahora el contenedor sin la tarjeta NVIDIA?" "Create the container now without the NVIDIA card?" n; then
            say "No se ha cambiado nada. Desactiva Secure Boot y vuelve a ejecutar el script." "Nothing was changed. Turn Secure Boot off and run the script again."
            exit 0
        fi
        SKIPPED_CARD="$(names_of "$SEL_NV")"
        note "Secure Boot está activo: no se puede instalar el driver; el contenedor irá sin tarjeta NVIDIA" "Secure Boot is on: the driver cannot be installed; the container goes with no card from NVIDIA"
        SEL_NV=""
    else
        # a free card and no driver on the host: installing one is the most invasive thing this does, so it needs a yes
        if [[ "$INSTALL_HOST_DRIVER" == 1 ]]; then NEED_DRIVER=1
        elif [[ "$INTERACTIVE" == 1 ]]; then
            say "El host no tiene el driver de NVIDIA y está libre: $(names_of "$SEL_NV"). Instalarlo compila un módulo del kernel (unos minutos), no toca la tarjeta de ninguna máquina virtual y se puede deshacer." \
                "The host has no NVIDIA driver and this is free: $(names_of "$SEL_NV"). Installing it compiles a kernel module (a few minutes), does not touch any virtual machine's card and can be undone."
            if ask_yes "¿Lo instalo ahora?" "Install it now?" n; then NEED_DRIVER=1; fi
        fi
        if [[ "$NEED_DRIVER" == 1 ]]; then
            choose_driver_version
            HOST_DRIVER_VERSION="$DRIVER_VERSION"
            PLAN_HOST+=("$(m "instalar el driver NVIDIA $DRIVER_VERSION en el host (módulos abiertos, DKMS), bloquear nouveau y dejar cargado el módulo al arrancar" "install NVIDIA driver $DRIVER_VERSION on the host (open modules, DKMS), block nouveau and load the module at boot")")
            # a card of a virtual machine that vfio does not hold from the boot would be taken by the new driver until that machine starts
            while IFS=$'\t' read -r _ name drv state vm _ vendor _; do
                [[ "$vendor" == nvidia && "$state" == vm && "$drv" != vfio-pci ]] || continue
                note "OJO: $name es de la máquina virtual $vm pero no está reservada con vfio-pci al arrancar: con el driver en el host, este la cogerá hasta que arranques esa máquina. Resérvala antes (ProxMenux o /etc/modprobe.d) si no quieres eso." \
                     "MIND: $name belongs to virtual machine $vm but vfio-pci does not hold it from the boot: with the driver on the host, the host takes it until you start that machine. Reserve it first (ProxMenux or /etc/modprobe.d) if you do not want that."
            done <<<"$CARDS"
        else
            note "el host no tiene driver NVIDIA y no se ha pedido instalarlo (--install-host-driver): el contenedor irá sin tarjeta" "the host has no NVIDIA driver and installing one was not asked for (--install-host-driver): the container goes with no card"
            SEL_NV=""
        fi
    fi
fi
while IFS=$'\t' read -r addr name _; do [[ -z "$addr" ]] || note "se usará: $addr $name" "it will use: $addr $name"; done <<<"$SEL_NV"$'\n'"$SEL_DRI"
if [[ -n "$SEL_DRI" ]]; then
    note "$(names_of "$SEL_DRI"): es lenta para esto y, si es integrada, usa la memoria del equipo (dale más al contenedor con --memory)" "$(names_of "$SEL_DRI"): it is slow for this and, when integrated, it uses the machine's memory (give the container more with --memory)"
    [[ -z "$SEL_NV" ]] || note "con las dos, los motores usan la NVIDIA: la integrada llega al contenedor pero no trabaja, y en /setup/ no se puede elegir" "with both, the engines use the NVIDIA one: the integrated card reaches the container but does no work, and /setup/ cannot choose it"
fi

# the memory of the container: the system, and room for what each card runs. With less, the cards take turns instead of working together (a four-scene video
# took 2:51 with 8 GB and 1:35 with 20 GB, two cards). The host keeps a quarter of its RAM, 4 GB at least.
host_ram_mb() { awk '/^MemTotal:/ {printf "%d", $2 / 1024}' "$PROC_MEMINFO" 2>/dev/null || true; }
decide_memory() {
    local nv dri want cap host margin why_es why_en
    if [[ "$MEMORY_GIVEN" == 0 ]]; then
        nv="$(grep -c . <<<"$SEL_NV" || true)"; dri="$(grep -c . <<<"$SEL_DRI" || true)"
        want=$(( 4096 + 8192 * nv + 4096 * dri )); (( want >= 8192 )) || want=8192
        MEMORY="$want"; host="$(host_ram_mb)"
        why_es="4 GB para el sistema"; why_en="4 GB for the system"
        if (( nv > 0 )); then why_es+=", $(( 8 * nv )) GB para $nv tarjeta(s) NVIDIA"; why_en+=", $(( 8 * nv )) GB for $nv NVIDIA card(s)"; fi
        if (( dri > 0 )); then why_es+=", $(( 4 * dri )) GB para la integrada, que usa la memoria del equipo"; why_en+=", $(( 4 * dri )) GB for the integrated one, which uses the machine's memory"; fi
        if (( nv + dri == 0 )); then why_es+=" y lo que necesita Veritmo en la CPU"; why_en+=" and what Veritmo needs on the CPU"; fi
        if (( nv > 1 )); then why_es+=": con menos, las tarjetas trabajan de una en una"; why_en+=": with less, the cards take turns"; fi
        if [[ "$host" =~ ^[0-9]+$ && "$host" -gt 0 ]]; then
            margin=$(( host / 4 )); (( margin >= 4096 )) || margin=4096
            cap=$(( (host - margin) / 512 * 512 )); (( cap >= 4096 )) || cap=4096
            if (( want > cap )); then
                MEMORY="$cap"
                why_es="este servidor tiene $(( host / 1024 )) GB y Proxmox necesita $(( margin / 1024 )) GB para él: con $(( cap / 1024 )) GB las tarjetas trabajarán de una en una; para que trabajen a la vez harían falta $(( want / 1024 )) GB"
                why_en="this server has $(( host / 1024 )) GB and Proxmox needs $(( margin / 1024 )) GB for itself: with $(( cap / 1024 )) GB the cards will take turns; to work at the same time they need $(( want / 1024 )) GB"
            fi
        fi
        note "memoria del contenedor: $MEMORY MB ($why_es)" "memory of the container: $MEMORY MB ($why_en)"
    fi
    if [[ "$INTERACTIVE" == 1 && "$WIZ_MODE" == custom && "$MEMORY_GIVEN" == 0 ]]; then
        while :; do MEMORY="$(ask_text "$(m "Memoria" "Memory")" "¿Cuánta memoria (MB)? Te propongo $MEMORY: $why_es. Veritmo se limita al 85 % de esto." "How much memory (MB)? I suggest $MEMORY: $why_en. Veritmo keeps itself within 85% of it." "$MEMORY")" || cancelled; [[ "$MEMORY" =~ ^[0-9]+$ && "$MEMORY" -ge 1024 ]] && break; done
    fi
}
decide_memory

# with nothing said about the folders (or only half), what is already mounted is shown: it is the first thing to use
if [[ "$INTERACTIVE" == 0 && -z "$MAKE_VOLUME" && ( -z "$SM_HOST" || -z "$SD_HOST" ) ]]; then
    detect_folders
    if [[ -n "$FOUND" ]]; then show_folders; note "para usar una: --folder <ruta> (dentro uso $MODELS_SUB y $MEDIA_SUB)" "to use one: --folder <path> (I use $MODELS_SUB and $MEDIA_SUB inside it)"; fi
fi
# the root of a NAS is never used as it is: our folder goes inside
if [[ -n "$SM_HOST" && "$SM_SUB" == 0 ]] && is_share_root "$SM_HOST"; then SM_HOST="${SM_HOST%/}/$MODELS_SUB"; SM_SUB=1; note "es la raíz de una carpeta de red: los modelos van en $SM_HOST" "it is the root of a network folder: the models go in $SM_HOST"; fi
if [[ -n "$SD_HOST" && "$SD_SUB" == 0 ]] && is_share_root "$SD_HOST"; then SD_HOST="${SD_HOST%/}/$MEDIA_SUB"; SD_SUB=1; note "es la raíz de una carpeta de red: lo generado va en $SD_HOST" "it is the root of a network folder: what is generated goes in $SD_HOST"; fi

[[ -z "$TURN_VM" ]] || { turn_find_card; turn_ask_boot; } # a container to make: its card by turns is looked for before anything is made
decide_shares
in_volume() { [[ ( -n "$MAKE_VOLUME" || "$REUSE" == 1 ) && "$1" == 1 ]]; } # models or media: whether it lives in the volume of its own
if [[ -n "$SM_HOST" && -z "$NET_MODELS" ]] && ! in_volume "$VOL_MODELS"; then check_share "$(m "modelos" "models")" "$SM_HOST" "$SM_SUB"; [[ "$SM_SUB" == 0 ]] || PLAN_HOST+=("$(m "usar la carpeta $SM_HOST (la creo si no está; lo demás no se toca)" "use the folder $SM_HOST (made when it is not there; nothing else is touched)")"); fi
if [[ -n "$SD_HOST" && -z "$NET_MEDIA" ]] && ! in_volume "$VOL_MEDIA"; then check_share "$(m "lo generado" "media")" "$SD_HOST" "$SD_SUB"; [[ "$SD_SUB" == 0 ]] || PLAN_HOST+=("$(m "usar la carpeta $SD_HOST (la creo si no está; lo demás no se toca)" "use the folder $SD_HOST (made when it is not there; nothing else is touched)")"); fi
[[ -z "$NET_MODELS" ]] || PLAN_HOST+=("$(m "montar la carpeta de red ${NET_MODELS#*:} en el host y dársela al contenedor para los modelos" "mount the network folder ${NET_MODELS#*:} on the host and give it to the container for the models")")
[[ -z "$NET_MEDIA" ]] || PLAN_HOST+=("$(m "montar la carpeta de red ${NET_MEDIA#*:} en el host y dársela al contenedor para lo generado" "mount the network folder ${NET_MEDIA#*:} on the host and give it to the container for what is generated")")

if [[ -z "$ID" ]]; then
    if command -v pvesh >/dev/null 2>&1; then ID="$(pvesh get /cluster/nextid 2>/dev/null || true)"; fi
    if [[ -z "$ID" ]]; then if [[ "$DRY" == 1 ]]; then ID="<next free id>"; else die "no pude saber el siguiente id libre: da --id" "I could not find the next free id: give --id"; fi; fi
fi
if [[ "$DRY" == 0 && "$RESUME" == 0 ]] && pct status "$ID" >/dev/null 2>&1; then die "el contenedor $ID ya existe: elige otro --id (o --update-gpu para actualizar este)" "the container $ID already exists: choose another --id (or --update-gpu to update this one)"; fi
if [[ -z "$STORAGE" ]]; then
    if command -v pvesm >/dev/null 2>&1; then STORAGE="$(pvesm status --content rootdir 2>/dev/null | awk 'NR > 1 {print $1; exit}')"; fi
    if [[ -z "$STORAGE" ]]; then if [[ "$DRY" == 1 ]]; then STORAGE="<a storage that holds containers>"; else die "ningún almacenamiento admite contenedores: da --storage" "no storage holds containers: give --storage"; fi; fi
fi
if [[ "$RESUME" == 1 ]]; then PLAN_HOST+=("$(m "seguir con el contenedor $ID, que quedó a medias (no se crea otro; se repiten sus pasos hasta el final)" "go on with container $ID, which was left half made (no new one is made; its steps are repeated to the end)")")
else PLAN_HOST+=("$(m "crear el contenedor $ID ($DISK GB de disco, $CORES núcleos, $MEMORY MB) $([[ "$ONBOOT" == 1 ]] && echo "y arrancarlo con el host" || echo "(no arranca con el host: lo arrancas tú con pct start $ID)")" "create container $ID ($DISK GB disk, $CORES cores, $MEMORY MB)$([[ "$ONBOOT" == 1 ]] && echo " and start it with the host" || echo " (it does not start with the host: you start it with pct start $ID)")")")
fi
if [[ "$IP" == dhcp ]]; then PLAN_HOST+=("$(m "red: dirección automática (DHCP) en $BRIDGE" "network: automatic address (DHCP) on $BRIDGE")"); else PLAN_HOST+=("$(m "red: dirección fija $IP, puerta $GW, en $BRIDGE" "network: fixed address $IP, gateway $GW, on $BRIDGE")"); fi
if [[ "$GEN_ROOT" == 1 ]]; then PLAN_HOST+=("$(m "ponerle una contraseña de root generada (te la diré al final)" "give it a generated root password (I will tell you at the end)")"); else PLAN_HOST+=("$(m "ponerle la contraseña de root que has elegido" "give it the root password you chose")"); fi
if [[ "$SSH" == 1 ]]; then PLAN_HOST+=("$(m "activar SSH$([[ -n "$SSH_KEY" ]] && echo " (con tu clave pública)")$([[ "$ROOT_SSH_PW" == 1 ]] && echo ", y root podrá entrar con contraseña (menos seguro)")" "turn on SSH$([[ -n "$SSH_KEY" ]] && echo " (with your public key)")$([[ "$ROOT_SSH_PW" == 1 ]] && echo ", and root will be able to log in with a password (less safe)")")"); fi
if [[ -n "$SUDO_NAME" ]]; then PLAN_HOST+=("$(m "crear el usuario $SUDO_NAME con sudo" "make the user $SUDO_NAME, with sudo")"); fi
only_es=""; only_en=""; [[ "$(grep -c . <<<"$SEL_NV")" != 1 || -n "$SEL_DRI" ]] || { only_es=" (solo esa)"; only_en=" (that one only)"; }
while IFS=$'\t' read -r addr name _; do [[ -z "$addr" ]] || PLAN_HOST+=("$(m "pasarle la tarjeta $name$only_es" "give it the card $name$only_en")"); done <<<"$SEL_NV"
while IFS=$'\t' read -r addr name _; do [[ -z "$addr" ]] || PLAN_HOST+=("$(m "compartir con él $name por /dev/dri (Proxmox conserva su pantalla)" "share $name with it through /dev/dri (Proxmox keeps its screen)")"); done <<<"$SEL_DRI"
[[ -z "$TURN_VM" ]] || PLAN_HOST+=("$(m "compartir por turnos con la máquina $TURN_VM su tarjeta $TURN_NAME (solo con la máquina apagada; al encenderla, Veritmo se para)" "share by turns with machine $TURN_VM its card $TURN_NAME (only while the machine is off; turning it on stops Veritmo)")")
if [[ -n "$SM_HOST" ]]; then PLAN_HOST+=("$(m "montar $SM_HOST (modelos) en el contenedor" "mount $SM_HOST (models) in the container")"); fi
if [[ -n "$SD_HOST" ]]; then PLAN_HOST+=("$(m "montar $SD_HOST (lo generado) en el contenedor" "mount $SD_HOST (what is generated) in the container")"); fi

echo
step "esto es lo que voy a hacer en el host" "this is what I will do on the host"
for p in "${PLAN_HOST[@]}"; do echo "  - $p"; done
what_installs="$(if [[ -n "$FEATURES" ]]; then m "instalar Veritmo dentro ($FEATURES), sin pantalla, y dejarlo como servicio" "install Veritmo inside ($FEATURES), with no screen, and run it as a service"
    else m "poner dentro solo el programa, como servicio: lo demás se instala en su página /setup/" "put only the program inside, as a service: the rest is installed on its /setup/ page"; fi)"
echo "  - $what_installs"
echo
if [[ "$DRY" == 0 && "$YES" == 0 ]]; then
    if [[ "$INTERACTIVE" == 0 ]]; then die "no cambio tu sistema sin confirmación: ejecútalo en una terminal, o añade --yes" "I will not change your system without confirmation: run it in a terminal, or add --yes"; fi
    if [[ "$HAVE_UI" == 1 ]]; then
        plan_text="$(m "Esto es lo que voy a hacer en el host:" "This is what I will do on the host:")"$'\n'; for p in "${PLAN_HOST[@]}"; do plan_text+="  - $p"$'\n'; done
        plan_text+="  - $what_installs"$'\n\n'"$(m "¿Le damos?" "Shall we?")"
        ui --title "Veritmo" --scrolltext --defaultno $([[ "$UI" == es ]] && echo '--yes-button Sí --no-button No') --yesno "$plan_text" 24 80 || cancelled
    else
        ask_yes "¿Le damos?" "Shall we?" n || { say "No se ha cambiado nada." "Nothing was changed."; exit 0; }
    fi
fi

# --- doing it -----------------------------------------------------------------------------------------------------------------------------------------------------
doing_it() {
make_share_volume
if [[ "$REUSE" == 1 ]]; then
    share_mounted || run mount "$SHARE_MOUNT"
    run mkdir -p "${VOL_DIRS[@]}"
    if [[ "$PRIVILEGED" == 0 ]]; then run chown "$ROOT_UID:$ROOT_GID" "${VOL_DIRS[@]}"; fi
fi
[[ -z "$NET_MODELS" ]] || mount_network models "$NET_MODELS" "$(dirname "$SM_HOST")"
[[ -z "$NET_MEDIA" || "$NET_MEDIA" == "$NET_MODELS" ]] || mount_network media "$NET_MEDIA" "$(dirname "$SD_HOST")"
if [[ -n "$MAKE_VOLUME" && "$PRIVILEGED" == 0 ]]; then run chown "$ROOT_UID:$ROOT_GID" "${VOL_DIRS[@]}"; fi
# the folders of our own, before anything else is done: what cannot be written stops it here, with the fix
for which in models media; do
    if [[ "$which" == models ]]; then host="$SM_HOST"; sub="$SM_SUB"; spec="$NET_MODELS"; else host="$SD_HOST"; sub="$SD_SUB"; spec="$NET_MEDIA"; fi
    [[ -n "$host" && "$sub" == 1 ]] || continue
    if [[ -n "$spec" ]]; then [[ "$DRY" == 1 ]] || check_share "$which" "$host" 1; ensure_subfolder "$host" 1; else ensure_subfolder "$host" 0; fi
done
if [[ "$NEED_DRIVER" == 1 ]]; then install_host_driver; fi

if [[ -z "$TEMPLATE" && "$RESUME" == 0 ]]; then
    if [[ "$DRY" == 1 ]]; then TEMPLATE="ubuntu-24.04-standard_24.04-2_amd64.tar.zst"
    else
        TEMPLATE="$(pveam list "$TEMPLATE_STORAGE" 2>/dev/null | awk '/ubuntu-24.04-standard/ {sub(".*/", "", $1); print $1}' | sort -V | tail -1)"
        if [[ -z "$TEMPLATE" ]]; then
            pveam update >/dev/null
            TEMPLATE="$(pveam available --section system | awk '/ubuntu-24.04-standard/ {print $2}' | sort -V | tail -1)"
            [[ -n "$TEMPLATE" ]] || die "pveam no ofrece ninguna plantilla de Ubuntu 24.04: da --template" "no Ubuntu 24.04 template is offered by pveam: give --template"
        fi
    fi
fi
if [[ "$RESUME" == 0 ]]; then
step "la plantilla $TEMPLATE, solo se descarga si $TEMPLATE_STORAGE no la tiene (pesa más de 100 MB: tarda un poco; no está colgado)" "the template $TEMPLATE, downloaded only if $TEMPLATE_STORAGE does not have it (it weighs over 100 MB: it takes a while; it is not stuck)"
if [[ "$DRY" == 1 ]]; then run pveam download "$TEMPLATE_STORAGE" "$TEMPLATE"
elif ! pveam list "$TEMPLATE_STORAGE" | grep -q "$TEMPLATE"; then run pveam download "$TEMPLATE_STORAGE" "$TEMPLATE"; fi

fi
net="name=eth0,bridge=$BRIDGE,ip=$IP"; [[ -n "$GW" ]] && net+=",gw=$GW"; [[ -n "$VLAN" ]] && net+=",tag=$VLAN"
unpriv=1; kind="$(m "sin privilegios" "unprivileged")"; if [[ "$PRIVILEGED" == 1 ]]; then unpriv=0; kind="$(m "privilegiado" "privileged")"; fi
step "el contenedor: ligero ($DISK GB de disco), $kind$([[ "$ONBOOT" == 1 ]] && echo ", arranca con el host" || echo ", no arranca con el host")" "the container: light ($DISK GB disk), $kind$([[ "$ONBOOT" == 1 ]] && echo ", starts with the host" || echo ", does not start with the host")"
create=(pct create "$ID" "$TEMPLATE_STORAGE:vztmpl/$TEMPLATE" --hostname "$CT_HOSTNAME" --cores "$CORES" --memory "$MEMORY" --swap 0
    --rootfs "$STORAGE:$DISK" --net0 "$net" --unprivileged "$unpriv" --features nesting=1 --onboot "$ONBOOT" --ostype ubuntu)
[[ -n "$DNS" ]] && create+=(--nameserver "$DNS")
# from here on a cut leaves the container half made: it says so, and how to go on or to start again
on_exit() {
    local code="$1" args=""
    [[ "$code" != 0 && "$CREATED" == 1 && "$FINISHED" == 0 && "$DRY" == 0 ]] || return 0
    local a; for a in "${ORIG_ARGS[@]}"; do [[ "$a" == --resume || "$a" == --discard ]] && break; args+=" $(q "$a")"; done
    echo >&2
    say "SE CORTÓ: el contenedor $ID quedó a medias${LAST_STEP:+ (iba por: $LAST_STEP)}. No se ha borrado nada." "CUT SHORT: container $ID was left half made${LAST_STEP:+ (it was at: $LAST_STEP)}. Nothing was deleted." >&2
    say "  Para seguir donde se quedó:  bash $0$args --resume $ID" "  To go on where it stopped:   bash $0$args --resume $ID" >&2
    say "  Para borrarlo y empezar de cero:  bash $0 --discard $ID   (o: pct stop $ID && pct destroy $ID)" "  To delete it and start from scratch:  bash $0 --discard $ID   (or: pct stop $ID && pct destroy $ID)" >&2
    say "  Las carpetas compartidas y lo que ya estaba en el host no se tocan. Registro: $LOG_FILE" "  The shared folders and what was already on the host are not touched. Log: $LOG_FILE" >&2
}
[[ "${COUNTING:-0}" == 1 ]] || trap 'on_exit $?' EXIT
if [[ "$RESUME" == 0 ]]; then
    run "${create[@]}"
    CREATED=1
    run pct set "$ID" --tags "$INCOMPLETE_TAG" || true # until the last step is done a second run finds it by this
else
    CREATED=1
    drop_cards # the lines of the cards given the first time: they are made again below, not added twice
fi

give_cards

n=0
if [[ -n "$SM_HOST" ]]; then step "la carpeta de modelos del host, montada en el contenedor" "the models folder of the host, mounted in the container"; run pct set "$ID" "-mp$n" "$SM_HOST,mp=$SM_CT,backup=0"; n=$((n + 1)); fi
if [[ -n "$SD_HOST" ]]; then step "la carpeta de lo generado, montada en el contenedor" "the folder for what is generated, mounted in the container"; run pct set "$ID" "-mp$n" "$SD_HOST,mp=$SD_CT,backup=0"; n=$((n + 1)); fi

if [[ "$DRY" == 1 ]] || ! pct status "$ID" | grep -q running; then run pct start "$ID"; fi
step "dándole un café al contenedor mientras espera a que le llegue la red" "giving the container a coffee while it waits for its network"
inside 'for i in $(seq 1 60); do getent hosts github.com >/dev/null 2>&1 && exit 0; sleep 1; done; echo "the container has no network (bridge, gateway or DNS)" >&2; exit 1'
# The Ubuntu template ships without curl and without certificates, and apt is the only thing that works in it: they go in first (waiting for apt as every other step),
# so the check below, the download and the check that the server answers have what they need. The big install further down names them again: it is a no-op there.
step "curl y los certificados dentro del contenedor (la plantilla de Ubuntu no los trae y sin ellos no se puede comprobar ni bajar nada)" "curl and the certificates inside the container (the Ubuntu template does not carry them, and without them nothing can be checked or downloaded)"
apt_inside "ca-certificates curl"
# the package from inside too: the Proxmox firewall can cut the container alone, and the host's own check would not have seen it
if [[ -n "$PKG_URL" ]]; then
    step "compruebo desde dentro del contenedor que el paquete llega (el cortafuegos de Proxmox puede cortar solo ahí)" "checking from inside the container that the package arrives (the Proxmox firewall can cut only there)"
    # the same rule as reachable(): the first byte answers, and the rest is not waited for. 127 is "no curl here": that is never the firewall's fault
    inside "command -v curl >/dev/null 2>&1 || { echo 'curl is not installed in the container' >&2; exit 127; }; [ \"\$(curl -fsSL -r 0-0 --connect-timeout 5 -m $PKG_SECONDS '$PKG_URL' 2>/dev/null | head -c 1 | wc -c)\" -gt 0 ]" && PKG_RC=0 || PKG_RC=$?
    if [[ "$PKG_RC" == 127 ]]; then die \
        "al contenedor $ID le falta curl y no he podido instalarlo (no es el cortafuegos): mira si apt funciona dentro (pct exec $ID -- apt-get update) y sigue con --resume $ID" \
        "container $ID has no curl and I could not install it (this is not the firewall): see whether apt works inside (pct exec $ID -- apt-get update) and go on with --resume $ID"
    elif [[ "$PKG_RC" != 0 ]]; then die \
        "el contenedor $ID tiene red pero no llega al paquete ($PKG_URL): suele ser el cortafuegos de Proxmox (Datacenter o contenedor, pestaña Firewall) o el DNS. Arréglalo y sigue con --resume $ID" \
        "container $ID has a network but cannot reach the package ($PKG_URL): it is usually the Proxmox firewall (Datacenter or container, Firewall tab) or the DNS. Fix it and go on with --resume $ID"
    fi
fi
set_passwords() {
    step "la contraseña de root$([[ -n "$SUDO_NAME" ]] && echo " y el usuario $SUDO_NAME con sudo")" "the root password$([[ -n "$SUDO_NAME" ]] && echo " and the user $SUDO_NAME with sudo")"
    if [[ "$DRY" == 1 ]]; then
        [[ -z "$SUDO_NAME" ]] || echo "+ pct exec $ID -- useradd -m -s /bin/bash -G sudo $SUDO_NAME"
        echo "+ pct push $ID <a file only root can read, with the password(s)> /root/.veritmo-pw --perms 600"; echo "+ pct exec $ID -- chpasswd < /root/.veritmo-pw   (and the file is removed)"; return 0
    fi
    local f="$WORK/pw.$$"
    mkdir -p "$WORK"; ( umask 077; { printf 'root:%s\n' "$ROOT_PASSWORD"; [[ -z "$SUDO_NAME" ]] || printf '%s:%s\n' "$SUDO_NAME" "$SUDO_PASSWORD"; } >"$f" )
    [[ -z "$SUDO_NAME" ]] || inside "id '$SUDO_NAME' >/dev/null 2>&1 || useradd -m -s /bin/bash -G sudo '$SUDO_NAME'"
    run pct push "$ID" "$f" /root/.veritmo-pw --perms 600
    rm -f "$f"
    inside 'chpasswd < /root/.veritmo-pw; rm -f /root/.veritmo-pw'
}
setup_ssh() {
    [[ "$SSH" == 1 ]] || return 0
    step "SSH: el servidor de acceso remoto del contenedor" "SSH: the container's remote access server"
    inside 'export DEBIAN_FRONTEND=noninteractive LC_ALL=C; for i in $(seq 1 60); do apt-get -o DPkg::Lock::Timeout=300 update -qq && break; [ "$i" = 60 ] && exit 1; sleep 5; done; apt-get -o DPkg::Lock::Timeout=300 install -y -qq openssh-server >/dev/null'
    if [[ "$ROOT_SSH_PW" == 1 ]]; then
        inside "printf 'PermitRootLogin yes\nPasswordAuthentication yes\n' > /etc/ssh/sshd_config.d/10-veritmo.conf"
    fi
    if [[ -n "$SSH_KEY" ]]; then
        if [[ "$DRY" == 1 ]]; then echo "+ pct push $ID <your public key> /root/.veritmo-key --perms 600"
        else local kf="$WORK/key.$$"; mkdir -p "$WORK"; ( umask 077; printf '%s\n' "$SSH_KEY" >"$kf" ); run pct push "$ID" "$kf" /root/.veritmo-key --perms 600; rm -f "$kf"; fi
        inside "install -d -m 700 /root/.ssh && cat /root/.veritmo-key >> /root/.ssh/authorized_keys && chmod 600 /root/.ssh/authorized_keys$([[ -n "$SUDO_NAME" ]] && echo " && install -d -m 700 -o $SUDO_NAME -g $SUDO_NAME /home/$SUDO_NAME/.ssh && cat /root/.veritmo-key >> /home/$SUDO_NAME/.ssh/authorized_keys && chown $SUDO_NAME:$SUDO_NAME /home/$SUDO_NAME/.ssh/authorized_keys && chmod 600 /home/$SUDO_NAME/.ssh/authorized_keys"); rm -f /root/.veritmo-key"
    fi
    inside 'systemctl enable ssh >/dev/null 2>&1; systemctl restart ssh'
}
set_passwords
setup_ssh
for pair in "$SM_CT" "$SD_CT"; do
    [[ -n "$pair" ]] || continue
    inside "test -w '$pair' || { echo 'the container cannot write in $pair: the folder of the host belongs to another user (an unprivileged container maps its root to a high uid of the host: chown that uid on the host folder, or use --fix-permissions or --privileged)' >&2; exit 1; }"
done

step "lo que el contenedor necesita para correr Veritmo (y Chrome y Blender, para los gráficos animados y las escenas 3D): poco, sin compilador" "what the container needs to run Veritmo (and Chrome and Blender, for the motion graphics and the 3D scenes): small, no compiler"
inside 'export DEBIAN_FRONTEND=noninteractive LC_ALL=C; for i in $(seq 1 60); do apt-get -o DPkg::Lock::Timeout=300 update -qq && break; [ "$i" = 60 ] && exit 1; sleep 5; done; apt-get -o DPkg::Lock::Timeout=300 install -y -qq --no-install-recommends ca-certificates curl tar xz-utils ffmpeg fonts-liberation fonts-noto-color-emoji libnss3 libatk-bridge2.0-0 libcups2 libdrm2 libxkbcommon0 libxcomposite1 libxdamage1 libxfixes3 libxrandr2 libgbm1 libpango-1.0-0 libcairo2 libasound2t64 libsm6 '"$(gpu_packages)"' >/dev/null'
step "sin rsyslog: el registro está en journald, y rsyslog solo llenaba de avisos de AppArmor el registro del host" "without rsyslog: the log is in journald, and rsyslog only filled the host's log with AppArmor warnings"
inside 'systemctl disable --now rsyslog 2>/dev/null || true'
if [[ -n "$SEL_NV" ]]; then install_userland "$HOST_DRIVER_VERSION"; fi

what_release="$RELEASE"; [[ -n "$ARCHIVE_URL" ]] && what_release="$ARCHIVE_URL"
step "Veritmo ($what_release), comprobado con su SHA-256 (pesa lo suyo: unos minutos y una barra de descarga; no está colgado, está pensando en sus cosas)" "Veritmo ($what_release), checked against its SHA-256 (it is chunky: a few minutes and a download bar; it is not stuck, it is just thinking about life)"
if [[ -n "$ARCHIVE_URL" ]]; then
    inside "mkdir -p $PROGRAM_DIR && cd /tmp && curl -fSL --connect-timeout 20 --progress-bar -o veritmo.tar.gz '$ARCHIVE_URL' && curl -fsSL -o veritmo.tar.gz.sha256 '$ARCHIVE_URL.sha256' && echo \"\$(cut -d' ' -f1 veritmo.tar.gz.sha256)  veritmo.tar.gz\" | sha256sum -c - && tar -xz --no-same-owner -C $PROGRAM_DIR --strip-components=1 -f veritmo.tar.gz && rm -f veritmo.tar.gz veritmo.tar.gz.sha256"
else
    if [[ "$RELEASE" == latest ]]; then tagexpr="\$(curl -fsSL -o /dev/null -w '%{url_effective}' $BASE_URL/latest | sed 's|.*/||')"; else tagexpr="$RELEASE"; fi
    inside "TAG=$tagexpr; VER=\${TAG#v}; URL=$BASE_URL/download/\$TAG/veritmo-\$VER-linux-x64.tar.gz; mkdir -p $PROGRAM_DIR && cd /tmp && curl -fSL --connect-timeout 20 --progress-bar -o veritmo.tar.gz \"\$URL\" && curl -fsSL -o veritmo.tar.gz.sha256 \"\$URL.sha256\" && echo \"\$(cut -d' ' -f1 veritmo.tar.gz.sha256)  veritmo.tar.gz\" | sha256sum -c - && tar -xz --no-same-owner -C $PROGRAM_DIR --strip-components=1 -f veritmo.tar.gz && rm -f veritmo.tar.gz veritmo.tar.gz.sha256"
fi

if [[ -n "$FEATURES" ]]; then
    step "la instalación, sin página (los modelos van a la carpeta compartida si la hay)" "the install, without a page (the models go to the shared folder when there is one)"
    setup="$PROGRAM_DIR/veritmo setup --unattended --dir $INSTALL_DIR --features $FEATURES --lang $UI"
    [[ -n "$SM_CT" ]] && setup+=" --share-models $SM_CT"
    inside "$setup"
else
    step "nada más que instalar aquí: la carpeta de la instalación, con sus modelos apuntando fuera si elegiste dónde" "nothing else to install here: the install folder, with its models pointing outside when you chose where"
    link=""
    # the unit of the service names models/ of the install: the link is what takes them out of the container
    [[ -z "$SM_CT" ]] || link=" && { [ -e $INSTALL_DIR/models ] || [ -L $INSTALL_DIR/models ] || ln -s $SM_CT $INSTALL_DIR/models; }"
    inside "mkdir -p $INSTALL_DIR$link"
fi

step "el servicio: arranca con el contenedor, pide un token de acceso y guarda lo generado donde dijiste" "the service: it starts with the container, asks for an access token, keeps what is generated where you said"
service="$PROGRAM_DIR/veritmo service install --dir $INSTALL_DIR --addr $ADDR --generate-token"
[[ -n "$SD_CT" ]] && service+=" --media-dir $SD_CT"
[[ -n "$SM_CT" ]] && service+=" --models-dir $SM_CT"
if [[ "$DRY" == 1 ]]; then inside "$service"; install_motd; step "y al final imprime la dirección, el token y la página de la instalación (/setup/)" "then it prints the address, the token and the page of the install (/setup/)"
    # the card by turns comes last, as in a real run: its steps are in the total (counted here, shown in a dry run)
    if [[ -n "$TURN_VM" ]]; then TURN_CONFIRMED=1; TURN_INSTALL=1; turn_enable; turn_take_now || true; fi
    exit 0; fi

out="$(pct exec "$ID" -- bash -c "$service")"
token="$(printf '%s\n' "$out" | sed -n 's/^Access token: \([0-9a-f]*\).*/\1/p' | head -1)"
install_motd
ip="$(pct exec "$ID" -- hostname -I | awk '{print $1}')"; port="${ADDR##*:}"
# does it answer? any answer will do (a 401 is one)
step "compruebo que el servidor contesta" "checking that the server answers"
up=1; server_answers || up=0
# the card by turns: with the machine off the container is restarted to take it (an install or a --resume: nobody is using this container yet), and the
# server has to answer again before the install is called done
if [[ -n "$TURN_VM" ]]; then TURN_CONFIRMED=1; TURN_INSTALL=1; turn_enable; turn_take_now || up=0; fi
FINISHED=1; run pct set "$ID" --delete tags || true # done: it is no longer "half made"
echo
if [[ "$up" == 0 ]]; then
    say "OJO: el contenedor $ID está hecho, pero Veritmo aún no contesta. Mira por qué: pct exec $ID -- journalctl -u veritmo -n 30" "MIND: the container $ID is made, but Veritmo does not answer yet. See why: pct exec $ID -- journalctl -u veritmo -n 30"
elif [[ -n "$FEATURES" ]]; then say "¡Listo! Veritmo ya está currando en el contenedor $ID." "Done! Veritmo is up and working in the container $ID."
else say "¡Listo! El programa está en marcha en el contenedor $ID. Lo demás (elegir, aceptar licencias y descargar) se hace en su página:" "Done! The program is running in the container $ID. The rest (choosing, accepting licences, downloading) is done on its page:"; fi
if [[ -n "$FEATURES" ]]; then
    echo "  Veritmo $(m "(la aplicación):" "(the app):")        http://$ip:$port/"
    echo "  $(m "Instalación y gestión:" "Install and manage:")   http://$ip:$port/setup/"
else
    echo "  $(m "Instalación y gestión:" "Install and manage:")   http://$ip:$port/setup/"
    echo "  Veritmo $(m "(la aplicación, al acabar):" "(the app, once done):") http://$ip:$port/"
fi
echo "  $(m "(Ctrl+clic, o ⌘+clic en Mac, sobre un enlace lo abre en el navegador)" "(Ctrl+click, or ⌘+click on a Mac, on a link opens it in the browser)")"
# the key is shown once, apart from the addresses: an address with the key in it gets pasted into chats and tickets
echo
say "  CLAVE DE ACCESO (no la compartas: da entrada completa a Veritmo; la página la pide la primera vez):" "  ACCESS KEY (do not share it: it gives full access to Veritmo; the page asks for it the first time):"
echo "      $token"
say "  Queda en /etc/veritmo/env del contenedor, si la pierdes." "  It stays in /etc/veritmo/env of the container, in case you lose it."
echo
[[ -n "$SEL_NV$SEL_DRI" ]] && echo "  $(m "Tarjetas:   " "Cards:      ")$(names_of "$SEL_NV"$'\n'"$SEL_DRI")"
if [[ "$GEN_ROOT" == 1 ]]; then echo "  $(m "Entrar:      " "Log in:     ")root / $ROOT_PASSWORD   $(m "(la generé yo; cámbiala con passwd; solo se muestra ahora)" "(I made it; change it with passwd; it is shown only now)")"
else echo "  $(m "Entrar:      " "Log in:     ")root   $(m "(con la contraseña que elegiste)" "(with the password you chose)")"; fi
if [[ "$SSH" == 1 && ( -n "$SUDO_NAME" || -n "$SSH_KEY" || "$ROOT_SSH_PW" == 1 ) ]]; then echo "  SSH:        ssh $([[ -n "$SUDO_NAME" ]] && echo "$SUDO_NAME" || echo root)@$ip$([[ -n "$SSH_KEY" ]] && echo "   $(m "(con tu clave)" "(with your key)")")"; fi
if [[ -n "$SUDO_NAME" ]]; then
    echo "  $(m "Con sudo:    " "With sudo:   ")$SUDO_NAME$([[ "$GEN_SUDO" == 1 ]] && echo " / $SUDO_PASSWORD")   $(m "(SSH con contraseña: ssh $SUDO_NAME@$ip)" "(SSH with a password: ssh $SUDO_NAME@$ip)")"
else echo "  $(m "Consola:     " "Console:     ")pct enter $ID   $(m "(o la consola de Proxmox; root no puede entrar por SSH con contraseña: crea un usuario con --user)" "(or the Proxmox console; root cannot log in by SSH with a password: make a user with --user)")"; fi
[[ -n "$SM_HOST" ]] && echo "  $(m "Modelos en: " "Models in:  ")$SM_HOST $(m "(carpeta del host)" "(the host's folder)")"
[[ -n "$SM_HOST" ]] || echo "  $(m "Modelos:    dentro del contenedor, que necesita sitio para ellos (pct resize $ID rootfs +100G)" "Models:     inside the container, which needs room for them (pct resize $ID rootfs +100G)")"
[[ -n "$SD_HOST" ]] && echo "  $(m "Generado en:" "Made in:    ")$SD_HOST $(m "(carpeta del host)" "(the host's folder)")"
[[ -n "$SM_HOST$SD_HOST" ]] && echo "  $(m "OJO: la copia de seguridad del contenedor NO incluye esas carpetas: cópialas tú." "MIND: the backup of the container does NOT include those folders: back them up yourself.")"
if [[ -n "$SKIPPED_CARD" ]]; then
    echo
    say "La tarjeta $SKIPPED_CARD NO está en el contenedor (Secure Boot estaba activo). Para añadirla: desactiva Secure Boot y vuelve a ejecutar el script con --install-host-driver (crea otro contenedor: borra este con pct destroy $ID si ya no lo quieres)." \
        "The card $SKIPPED_CARD is NOT in the container (Secure Boot was on). To add it: turn Secure Boot off and run the script again with --install-host-driver (it makes another container: delete this one with pct destroy $ID if you no longer want it)."
fi
echo
say "Para deshacerlo:" "To undo it:"
echo "  $(m "el contenedor:   " "the container:  ")pct stop $ID && pct destroy $ID   $(m "(las carpetas compartidas NO se borran)" "(the shared folders are NOT deleted)")"
[[ -n "$MAKE_VOLUME" ]] && echo "  $(m "el volumen:      " "the volume:     ")umount $SHARE_MOUNT; $(m "borra su línea de" "delete its line in") /etc/fstab; lvremove /dev/*/veritmo-share"
[[ "$NEED_DRIVER" == 1 ]] && echo "  $(m "el driver:       " "the driver:     ")nvidia-installer --uninstall; rm $ETC/modprobe.d/veritmo-nvidia.conf $ETC/modules-load.d/veritmo-nvidia.conf $ETC/udev/rules.d/70-veritmo-nvidia.rules; update-initramfs -u -k all"
echo "  $(m "Gracias a ProxMenux (github.com/MacRimi/ProxMenux) y a Jonatan Castro (jonatancastro.com), que nos enseñó a usarlo." "Thanks to ProxMenux (github.com/MacRimi/ProxMenux) and to Jonatan Castro (jonatancastro.com), who taught us to use it.")"
echo "  $(m "registro de lo hecho en el host:" "log of what was done on the host:") $LOG_FILE"
[[ -n "$SEL_NV" ]] && echo "  $(m "tras actualizar el driver del host:" "after a driver upgrade of the host:") bash $0 --update-gpu --id $ID"
[[ "$GPU" != none ]] && echo "  $(m "para cambiar sus tarjetas:" "to change its cards:") bash $0 --update-gpu --id $ID --gpu all"
true
}
# how many steps the doing part has: the same part, run once as a dry run in a subshell that only counts them (nothing is changed, nothing is shown)
count_steps() { ( DRY=1; COUNTING=1; doing_it ) 2>/dev/null | grep -c '^@@STEP$' || true; }
STEP_TOTAL="$(count_steps)"; STEP_TOTAL="${STEP_TOTAL:-0}"; STEP_N=0
doing_it
