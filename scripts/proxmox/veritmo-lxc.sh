#!/usr/bin/env bash
# scripts/proxmox/veritmo-lxc.sh
#
# Veritmo in a Proxmox container, for someone who knows nothing about GPUs, drivers or LVM. Run it on the Proxmox VE host, as root, in a terminal:
#
#   bash veritmo-lxc.sh                 # guided, in coloured windows: looks at the machine, asks (password, network, card...), shows the plan, and only then changes anything
#   bash veritmo-lxc.sh --dry-run       # the same, and it only prints what it would do
#   bash veritmo-lxc.sh --yes           # no questions: the defaults, for scripts (it still never installs a host driver without --install-host-driver)
#
# It makes a light Ubuntu 24.04 container (the system, the program and the engines: a few GB) and installs Veritmo in it with no screen. The heavy things live
# outside it, in folders of the host mounted into the container: the models and what Veritmo generates. If you have none, it offers to make a volume for them.
# If the host has an NVIDIA card that no virtual machine uses, it offers to install the driver on the host and gives the card to the container. A card that
# belongs to a virtual machine (passed through with vfio) is never touched.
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
#   --id N / --hostname NAME / --storage NAME / --disk GB (16) / --cores N (4) / --memory MB (8192)
#   --bridge NAME / --vlan TAG / --ip CIDR|dhcp / --gw ADDRESS / --dns ADDRESS
#   --gpu auto|nvidia|none  (default auto: a free NVIDIA card if there is one, else no card)     --gpu-device PCI   a given card, like 0000:81:00.0
#   --install-host-driver   allow installing the NVIDIA driver on the host when the free card has none
#   --nvidia-driver VER     the driver version to install on the host (default: one that supports your card and your kernel, checked first)
#   --share-models HOST[:CT]  / --share-media HOST[:CT]    folders of the host for the models and for what is generated (CT defaults to /mnt/veritmo-models, /mnt/veritmo-media)
#   --mount-models SPEC / --mount-media SPEC   a network folder, mounted on the host for you: nfs:SERVER:/export  or  smb://SERVER/share[/sub]   (smb: --smb-credentials FILE, with username= and password= lines)
#   --make-share-volume SIZE  make an LVM-thin volume of SIZE (400G) for both, mounted at --share-mount (default /mnt/veritmo)
#   --root-password-file F  the file whose first line is the root password of the container (or VERITMO_ROOT_PASSWORD); with none, you are asked, and with --yes one is made
#   --user NAME             also make this user, with sudo (SSH with a password only works for such a user: root cannot log in by SSH with one)   --user-password-file F
#   --ssh                   turn on SSH in the container (a server you reach from another machine); --no-ssh does not
#   --ssh-key-file FILE     a public key (id_ed25519.pub) that may log in, as root and as the --user
#   --ssh-root-password     also let root log in by SSH with a password (less safe; Ubuntu blocks it by default)
#   --no-onboot             do not start the container when the host starts (--onboot, the default, does)
#   --plain                 no coloured windows: questions in plain text (it also falls back to that when whiptail is not there)
#   --fix-permissions       make the container's root own the shared folders (the folder itself, never what is in it)
#   --privileged            a privileged container: its root is the host's root (no ownership to fix; less isolation)
#   --release vX.Y.Z|latest / --archive-url URL / --features essential|all|ids
#   --addr HOST:PORT        where the server listens inside (default 0.0.0.0:4666)
#   --update-banner --id N  put the login banner (the two pages, the card, the IP) in an existing container
#   --update-gpu --id N     after a driver upgrade of the host: bring the container's NVIDIA userland to the same version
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
step() { printf '# %s\n' "$(m "$1" "$2")"; }
note() { printf '  %s\n' "$(m "$1" "$2")"; }
die() { printf 'veritmo-lxc: %s\n' "$(m "$1" "$2")" >&2; exit 1; }
usage_error() { printf 'veritmo-lxc: %s\n' "$(m "$1" "$2")" >&2; printf '%s\n' "$(m "mira: bash $0 --help" "see: bash $0 --help")" >&2; exit 2; }
usage() { sed -n '2,/^set -euo/p' "${BASH_SOURCE[0]}" | sed '$d; s/^# \{0,1\}//'; }

# --- the options ------------------------------------------------------------------------------------------------------------------------------------------
ID=""; CT_HOSTNAME=veritmo; STORAGE=""; TEMPLATE_STORAGE=local; TEMPLATE=""; DISK=16; CORES=4; MEMORY=8192
BRIDGE=vmbr0; VLAN=""; IP=dhcp; GW=""; DNS=""; GPU=auto; GPU_DEVICE=""; RELEASE=latest; ARCHIVE_URL=""; FEATURES=essential; ADDR=0.0.0.0:4666
SHARE_MODELS=""; SHARE_MEDIA=""; MAKE_VOLUME=""; SHARE_MOUNT=/mnt/veritmo; FIX_PERMISSIONS=0; PRIVILEGED=0; UPDATE_GPU=0
INSTALL_HOST_DRIVER=0; NVIDIA_DRIVER=""; DRY=0; YES=0
ROOT_PW_FILE=""; SUDO_NAME=""; SUDO_PW_FILE=""; PLAIN=0; UPDATE_BANNER=0; ONBOOT=1; ONBOOT_GIVEN=0; SSH=0; SSH_GIVEN=0; SSH_KEY_FILE=""; SSH_KEY=""; ROOT_SSH_PW=0; ROOT_PASSWORD="${VERITMO_ROOT_PASSWORD:-}"; SUDO_PASSWORD="${VERITMO_USER_PASSWORD:-}"; GEN_ROOT=0; GEN_SUDO=0
NET_GIVEN=0; NAME_GIVEN=0
REUSE=0; WANT_REUSE=0; POOL_PICK=""; NET_MODELS=""; NET_MEDIA=""; SMB_CRED=""; SMB_USER=""; SMB_PASS=""; NAS_MOUNT=/mnt/veritmo-nas; WANT_VOLUME=0; SHARE_ASKED=0
BASE_URL="${VERITMO_RELEASES_URL:-https://github.com/privadosIA/veritmo/releases}"
NVIDIA_URL="${VERITMO_NVIDIA_URL:-https://download.nvidia.com/XFree86/Linux-x86_64}"
PROGRAM_DIR=/opt/veritmo-program; INSTALL_DIR=/opt/veritmo
# where the host keeps what this touches (variables, so that the tests use a folder of their own)
ETC="${VERITMO_ETC:-/etc}"; PVE_LXC_DIR="${VERITMO_PVE_LXC:-/etc/pve/lxc}"; QEMU_DIR="${VERITMO_QEMU_DIR:-/etc/pve/qemu-server}"
SYSFS_PCI="${VERITMO_SYSFS_PCI:-/sys/bus/pci/devices}"; PROC_NVIDIA="${VERITMO_PROC_NVIDIA:-/proc/driver/nvidia/gpus}"
EFIVAR_DIR="${VERITMO_EFIVAR_DIR:-/sys/firmware/efi/efivars}"; OS_RELEASE="${VERITMO_OS_RELEASE:-/etc/os-release}"; APT_DIR="${VERITMO_APT_DIR:-/etc/apt}"
DEV="${VERITMO_DEV:-/dev}"; LOG_FILE="${VERITMO_LXC_LOG:-/var/log/veritmo-lxc.log}"; WORK="${VERITMO_WORKDIR:-/var/tmp/veritmo-nvidia}"; KERNEL="${VERITMO_KERNEL:-$(uname -r)}"

need() { [[ $# -ge 2 && -n "${2:-}" ]] || usage_error "$1 necesita un valor" "$1 needs a value"; }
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
        --memory) need "$@"; MEMORY="$2"; shift ;;
        --bridge) need "$@"; BRIDGE="$2"; shift ;;
        --vlan) need "$@"; VLAN="$2"; shift ;;
        --ip) need "$@"; IP="$2"; NET_GIVEN=1; shift ;;
        --gw) need "$@"; GW="$2"; shift ;;
        --dns) need "$@"; DNS="$2"; shift ;;
        --gpu) need "$@"; GPU="$2"; shift ;;
        --gpu-device) need "$@"; GPU_DEVICE="$2"; shift ;;
        --release) need "$@"; RELEASE="$2"; shift ;;
        --archive-url) need "$@"; ARCHIVE_URL="$2"; shift ;;
        --features) need "$@"; FEATURES="$2"; shift ;;
        --addr) need "$@"; ADDR="$2"; shift ;;
        --share-models) need "$@"; SHARE_MODELS="$2"; shift ;;
        --share-media) need "$@"; SHARE_MEDIA="$2"; shift ;;
        --mount-models) need "$@"; NET_MODELS="$2"; shift ;;
        --mount-media) need "$@"; NET_MEDIA="$2"; shift ;;
        --smb-credentials) need "$@"; SMB_CRED="$2"; shift ;;
        --make-share-volume) need "$@"; MAKE_VOLUME="$2"; shift ;;
        --share-mount) need "$@"; SHARE_MOUNT="$2"; shift ;;
        --nvidia-driver) need "$@"; NVIDIA_DRIVER="$2"; shift ;;
        *) usage_error "opción desconocida $1" "unknown option $1" ;;
    esac
    shift
done

[[ "$GPU" == auto || "$GPU" == nvidia || "$GPU" == none ]] || usage_error "--gpu es auto, nvidia o none, no '$GPU'" "--gpu is auto, nvidia or none, not '$GPU'"
[[ "$DISK" =~ ^[0-9]+$ && "$DISK" -ge 4 ]] || usage_error "--disk son GB, 4 o más" "--disk is a number of GB, 4 or more"
[[ "$CORES" =~ ^[0-9]+$ && "$CORES" -ge 1 ]] || usage_error "--cores es un número" "--cores is a number"
[[ "$MEMORY" =~ ^[0-9]+$ && "$MEMORY" -ge 1024 ]] || usage_error "--memory son MB, 1024 o más" "--memory is a number of MB, 1024 or more"
[[ "$RELEASE" == latest || "$RELEASE" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || usage_error "--release es latest o como v0.2.0" "--release is latest or like v0.2.0"
[[ -z "$ID" || "$ID" =~ ^[0-9]+$ ]] || usage_error "--id es un número" "--id is a number"
[[ "$ADDR" =~ ^[^:]*:[0-9]+$ || "$ADDR" =~ ^\[.*\]:[0-9]+$ ]] || usage_error "--addr es HOST:PUERTO" "--addr is HOST:PORT"
[[ "$IP" == dhcp || "$IP" =~ ^[0-9a-fA-F:.]+/[0-9]+$ ]] || usage_error "--ip es dhcp o una dirección con su prefijo, como 192.168.1.50/24" "--ip is dhcp or an address with its prefix, like 192.168.1.50/24"
if [[ "$IP" != dhcp && -z "$GW" ]]; then usage_error "--ip fija necesita --gw" "--ip with a fixed address needs --gw"; fi
[[ "$PRIVILEGED" == 0 || "$FIX_PERMISSIONS" == 0 ]] || usage_error "--fix-permissions es para un contenedor sin privilegios" "--fix-permissions is for an unprivileged container: a privileged one needs no ownership change"
[[ "$UPDATE_BANNER" == 0 || -n "$ID" ]] || usage_error "--update-banner necesita --id: qué contenedor" "--update-banner needs --id: which container"
[[ "$UPDATE_GPU" == 0 || -n "$ID" ]] || usage_error "--update-gpu necesita --id: qué contenedor" "--update-gpu needs --id: which container"
[[ -z "$MAKE_VOLUME" || "$MAKE_VOLUME" =~ ^[0-9]+[GgTt]$ ]] || usage_error "--make-share-volume es un tamaño como 400G" "--make-share-volume is a size like 400G"
[[ -z "$MAKE_VOLUME" || ( -z "$SHARE_MODELS" && -z "$SHARE_MEDIA" ) ]] || usage_error "--make-share-volume ya decide las carpetas: no lo mezcles con --share-models/--share-media" "--make-share-volume already decides the folders: do not mix it with --share-models/--share-media"
[[ "$SHARE_MOUNT" == /* && "$SHARE_MOUNT" != *[,\ ]* ]] || usage_error "--share-mount es una ruta absoluta sin comas ni espacios" "--share-mount is an absolute path with no commas or spaces"
[[ -z "$GPU_DEVICE" || "$GPU_DEVICE" =~ ^[0-9a-fA-F]{4}:[0-9a-fA-F]{2}:[0-9a-fA-F]{2}\.[0-7]$ ]] || usage_error "--gpu-device es una dirección PCI como 0000:81:00.0" "--gpu-device is a PCI address like 0000:81:00.0"
[[ "$GPU" != none || -z "$GPU_DEVICE" ]] || usage_error "--gpu none y --gpu-device se contradicen" "--gpu none and --gpu-device contradict each other"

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
if [[ -n "$NET_MODELS" ]]; then SM_HOST="$NAS_MOUNT/models"; SM_CT=/mnt/veritmo-models; fi
if [[ -n "$NET_MEDIA" ]]; then SD_HOST="$NAS_MOUNT/media"; SD_CT=/mnt/veritmo-media; fi
if [[ -n "$SHARE_MODELS" ]]; then parse_share --share-models "$SHARE_MODELS" /mnt/veritmo-models SM_HOST SM_CT; fi
if [[ -n "$SHARE_MEDIA" ]]; then parse_share --share-media "$SHARE_MEDIA" /mnt/veritmo-media SD_HOST SD_CT; fi
if [[ -n "$SM_HOST" && "$SM_HOST" == "$SD_HOST" ]]; then usage_error "los modelos y lo que se genera necesitan dos carpetas distintas" "the models and what is generated need two different folders"; fi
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
        ui --title "$title" --notags --radiolist "$text" $((12 + n * 2)) 78 "$n" "${args[@]}" || return 1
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

# gpus: one line per NVIDIA graphics card: ADDRESS<TAB>NAME<TAB>DRIVER<TAB>STATE<TAB>VM<TAB>DEVICE-ID
# STATE: vm (a virtual machine has it), vfio (reserved for passthrough), host (the host's NVIDIA driver has it), free (nobody has it)
gpus() {
    command -v lspci >/dev/null 2>&1 || return 0
    local line addr name drv vm state short conf devid
    while IFS= read -r line; do
        addr="${line%% *}"
        name="$(sed -E 's/.*NVIDIA Corporation [^[]*\[([^]]*)\].*/\1/' <<<"$line")"
        devid="$(sed -E 's/.*\[10de:([0-9a-fA-F]{4})\].*/\1/' <<<"$line" | tr 'A-F' 'a-f')"
        drv="-"; [[ -L "$SYSFS_PCI/$addr/driver" ]] && drv="$(basename "$(readlink "$SYSFS_PCI/$addr/driver")")"
        vm=""; short="${addr#0000:}"; short="${short%.*}"
        for conf in "$QEMU_DIR"/*.conf; do
            [[ -e "$conf" ]] || continue
            if grep -qE "^hostpci[0-9]+:.*(0000:)?${short}(\.[0-7])?([,[:space:]]|$)" "$conf"; then vm="$(basename "$conf" .conf)"; break; fi
        done
        if [[ -n "$vm" ]]; then state=vm; elif [[ "$drv" == vfio-pci ]]; then state=vfio; elif [[ "$drv" == nvidia ]]; then state=host; else state=free; fi
        # an empty field would vanish when read splits on a tab (a tab is blank space to it) and shift the rest: an empty one is written as "-"
        printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$addr" "$name" "$drv" "$state" "${vm:--}" "$devid"
    done < <(lspci -D -nn 2>/dev/null | grep -E '\[(0300|0302)\]: NVIDIA' || true)
}
state_text() { # state vm
    case "$1" in
        vm) m "es de la máquina virtual $2: no se toca" "belongs to virtual machine $2: left alone" ;;
        vfio) m "reservada para pasarla a una máquina virtual: no se toca" "reserved to pass to a virtual machine: left alone" ;;
        host) m "la usa el driver NVIDIA del host: disponible" "used by the host's NVIDIA driver: available" ;;
        free) m "libre: nadie la usa" "free: nobody uses it" ;;
    esac
}

# --- the card -----------------------------------------------------------------------------------------------------------------------------------------------
GPU_ADDR=""; GPU_NAME=""; GPU_STATE=""; GPU_DEVID=""; HOST_DRIVER_VERSION=""; GPU_MINOR=""; DRIVER_VERSION=""; SKIPPED_CARD=""
host_driver_version() { # the version of the NVIDIA driver loaded in the host, "" when there is none
    command -v nvidia-smi >/dev/null 2>&1 || return 0
    nvidia-smi --query-gpu=driver_version --format=csv,noheader 2>/dev/null | head -1 || true
}
choose_gpu() {
    [[ "$GPU" == none ]] && return 0
    local all eligible addr name drv state vm devid n first
    all="$(gpus)"; eligible=""
    if [[ -n "$all" ]]; then
        step "las tarjetas NVIDIA de este equipo" "the NVIDIA cards of this machine"
        while IFS=$'\t' read -r addr name drv state vm devid; do
            echo "  $addr  $name — $(state_text "$state" "$vm")"
            if [[ "$state" == host || "$state" == free ]]; then
                if [[ -z "$GPU_DEVICE" || "${GPU_DEVICE,,}" == "${addr,,}" ]]; then eligible+="$addr"$'\t'"$name"$'\t'"$state"$'\t'"$devid"$'\n'; fi
            fi
        done <<<"$all"
    fi
    if [[ -n "$GPU_DEVICE" && -z "$eligible" ]]; then
        die "la tarjeta $GPU_DEVICE no está disponible: no existe, o es de una máquina virtual (no la toco)" "the card $GPU_DEVICE is not available: it does not exist, or a virtual machine has it (I leave it alone)"
    fi
    if [[ -z "$eligible" ]]; then
        if [[ "$GPU" == nvidia ]]; then die "no hay ninguna tarjeta NVIDIA libre para el contenedor (las que hay son de máquinas virtuales o están reservadas)" "there is no free NVIDIA card for the container (the ones there are belong to virtual machines or are reserved)"; fi
        note "ninguna libre: el contenedor irá sin tarjeta (CPU)" "none is free: the container goes with no card (CPU)"
        return 0
    fi
    # the one the host driver already serves first; then the free ones
    first="$(awk -F'\t' '$3 == "host" {print; exit}' <<<"$eligible")"; [[ -n "$first" ]] || first="$(head -1 <<<"$eligible")"
    n="$(grep -c . <<<"$eligible")"
    if [[ "$INTERACTIVE" == 1 && -z "$GPU_DEVICE" && "$GPU" == auto ]]; then
        local args=() i=1 pick left=""
        while IFS=$'\t' read -r addr name state devid; do args+=("$i" "$addr  $name"); i=$((i + 1)); done <<<"$eligible"
        args+=(0 "$(m "Ninguna: el contenedor irá en CPU" "None: the container will run on the CPU")")
        while IFS=$'\t' read -r addr name drv state vm devid; do
            [[ "$state" == vm || "$state" == vfio ]] && left+="  - $name: $(state_text "$state" "$vm")"$'\n'
        done <<<"$all"
        pick="$(ask_choice "$(m "Tarjeta gráfica" "Graphics card")" \
            "¿Qué tarjeta le doy al contenedor?${left:+$'\n\n'Estas no se pueden elegir:$'\n'$left}" \
            "Which card do I give the container?${left:+$'\n\n'These cannot be chosen:$'\n'$left}" 1 "${args[@]}")" || cancelled
        if [[ "$pick" == 0 ]]; then note "sin tarjeta: el contenedor irá en CPU" "no card: the container will run on the CPU"; return 0; fi
        first="$(sed -n "${pick}p" <<<"$eligible")"; [[ -n "$first" ]] || die "elección no válida" "not a valid choice"
    fi
    IFS=$'\t' read -r GPU_ADDR GPU_NAME GPU_STATE GPU_DEVID <<<"$first"
    note "se usará: $GPU_ADDR $GPU_NAME" "it will use: $GPU_ADDR $GPU_NAME"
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
choose_driver_version() { # sets DRIVER_VERSION or dies, before anything is installed
    DRIVER_VERSION=""
    local want="$NVIDIA_DRIVER" floor v rc cands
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
        rc=0; nvidia_supports "$v" "$GPU_DEVID" || rc=$?
        if [[ "$rc" == 0 ]]; then DRIVER_VERSION="$v"; return 0; fi
        if [[ "$rc" == 2 && -n "$want" ]]; then DRIVER_VERSION="$v"; return 0; fi
    done
    die "ninguna versión de NVIDIA de la rama $floor soporta tu tarjeta ($GPU_NAME, 10de:$GPU_DEVID) y compila con tu kernel ($KERNEL): no instalo nada. Prueba otra con --nvidia-driver" \
        "no NVIDIA version of the $floor branch supports your card ($GPU_NAME, 10de:$GPU_DEVID) and builds with your kernel ($KERNEL): I install nothing. Try another with --nvidia-driver"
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
        run apt-get install -y build-essential dkms "proxmox-headers-$KERNEL"
    fi
    run mkdir -p "$WORK"
    if [[ "$DRY" == 1 || ! -s "$run" ]]; then run curl -fsSL -o "$run" "$NVIDIA_URL/$ver/NVIDIA-Linux-x86_64-$ver.run"; fi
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
    run sh "$run" --silent --dkms --kernel-module-type=open --no-opengl-files
    run update-initramfs -u -k all
    run modprobe nvidia
    run modprobe nvidia_uvm
    run nvidia-modprobe -c0 -u
    if [[ "$DRY" == 0 ]]; then
        nvidia-smi -L >/dev/null 2>&1 || die "el driver se instaló pero nvidia-smi no ve ninguna tarjeta. Para deshacerlo: nvidia-installer --uninstall (y borra /etc/modprobe.d/veritmo-nvidia.conf)" \
            "the driver installed but nvidia-smi sees no card. To undo it: nvidia-installer --uninstall (and delete /etc/modprobe.d/veritmo-nvidia.conf)"
    fi
}

# the number of the device file of the chosen card (its "minor"), which is not always the index nvidia-smi shows
gpu_minor() {
    local info="$PROC_NVIDIA/${GPU_ADDR,,}/information"
    if [[ -r "$info" ]]; then sed -n 's/^Device Minor:[[:space:]]*//p' "$info" | head -1; fi
    return 0
}
is_node() { if [[ -n "${VERITMO_DEV:-}" ]]; then [[ -e "$1" ]]; else [[ -c "$1" ]]; fi; }  # a device file (a plain file stands for one in the tests)
nvidia_nodes() { # the device files to give the container
    local d
    for d in "$DEV/nvidia$GPU_MINOR" "$DEV/nvidiactl" "$DEV/nvidia-uvm" "$DEV/nvidia-uvm-tools" "$DEV/nvidia-modeset"; do if is_node "$d"; then echo "$d"; fi; done
    return 0
}
nvidia_majors() {
    local d; for d in $(nvidia_nodes); do printf '%d\n' "0x$(stat -c %t "$d")"; done | sort -un | tr '\n' ' '
    return 0
}

# the userland of the host's driver in the container: the installer is unpacked on the host and copied in, so the container needs neither the download nor the memory
install_userland() {
    local ver="$1" run="$WORK/NVIDIA-Linux-x86_64-$1.run" dir="$WORK/extracted-$1"
    step "NVIDIA: el contenedor necesita el userland exactamente de la versión del driver del host ($ver); otra versión detiene CUDA con 'Driver/library version mismatch'" \
         "NVIDIA: the container needs the userland of exactly the host's driver version ($ver); another version stops CUDA with 'Driver/library version mismatch'"
    run mkdir -p "$WORK"
    if [[ "$DRY" == 1 || ! -s "$run" ]]; then run curl -fsSL -o "$run" "$NVIDIA_URL/$ver/NVIDIA-Linux-x86_64-$ver.run"; fi
    run rm -rf "$dir"
    run sh "$run" --extract-only --target "$dir"
    run tar -czf "$WORK/nvidia-$ver.tar.gz" -C "$dir" .
    run pct push "$ID" "$WORK/nvidia-$ver.tar.gz" /tmp/nvidia.tar.gz
    inside 'mkdir -p /tmp/nvidia-install && tar -xzf /tmp/nvidia.tar.gz -C /tmp/nvidia-install && /tmp/nvidia-install/nvidia-installer --no-kernel-modules --no-questions --ui=none --no-nouveau-check --no-dkms --no-install-compat32-libs; rc=$?; rm -rf /tmp/nvidia-install /tmp/nvidia.tar.gz; exit $rc'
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
card="\$(nvidia-smi --query-gpu=name,memory.total --format=csv,noheader 2>/dev/null | head -1)"
echo
echo "    Veritmo LXC Container"
echo "    🌐   Veritmo $(m "(la aplicación)" "(the app)"):   http://\${ip}:\${port}/\${token:+?t=\$token}"
echo "    ⚙️   $(m "Instalación y gestión" "Install and manage"):   http://\${ip}:\${port}/setup/\${token:+?t=\$token}"
echo "    👆   $(m "Ctrl+clic (⌘+clic en Mac) sobre un enlace lo abre: copiar tantos caracteres es de otro siglo." "Ctrl+click (⌘+click on a Mac) on a link opens it: copying that many characters is so last century.")"
[ -n "\$token" ] && echo "    🔑   Token: \$token   $(m "(la aplicación lo pide; deja la dirección en blanco)" "(the app asks for it; leave the address empty)")"
if systemctl is-active --quiet veritmo; then echo "    ✅   $(m "Servicio en marcha" "Service running")"; else echo "    ⚠️   $(m "El servicio está parado: journalctl -u veritmo -n 30" "The service is stopped: journalctl -u veritmo -n 30")"; fi
[ -n "\$card" ] && echo "    🎮   $(m "Tarjeta" "Card"): \$card"
echo "    🖥️   OS: \${PRETTY_NAME:-Linux}"
echo "    🏠   Hostname: \$(hostname)"
echo "    💡   IP: \${ip}"
systemctl is-active --quiet ssh && echo "    🔐   SSH: ssh $([[ -n "$SUDO_NAME" ]] && echo "$SUDO_NAME" || echo root)@\${ip}"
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

# --- update the userland of an existing container ---------------------------------------------------------------------------------------------------------------
if [[ "$UPDATE_GPU" == 1 ]]; then
    ver="$NVIDIA_DRIVER"; [[ -n "$ver" ]] || ver="$(host_driver_version)"
    [[ -n "$ver" ]] || die "el host no tiene un driver NVIDIA cargado (no hay con qué igualar)" "the host has no NVIDIA driver loaded (nothing to match)"
    step "el contenedor $ID recibe el userland del driver $ver del host" "the container $ID gets the NVIDIA userland of the host's driver $ver"
    if [[ "$DRY" == 0 ]]; then pct status "$ID" >/dev/null 2>&1 || die "no existe el contenedor $ID" "there is no container $ID"; pct status "$ID" | grep -q running || run pct start "$ID"; fi
    install_userland "$ver"
    run pct reboot "$ID"
    say "Hecho: se ha pedido reiniciar $ID; comprueba con: pct exec $ID -- nvidia-smi" "Done: restart of $ID requested; check with: pct exec $ID -- nvidia-smi"
    exit 0
fi

if [[ "$UPDATE_BANNER" == 1 ]]; then
    if [[ "$DRY" == 0 ]]; then pct status "$ID" >/dev/null 2>&1 || die "no existe el contenedor $ID" "there is no container $ID"; pct status "$ID" | grep -q running || die "el contenedor $ID está parado: arráncalo (pct start $ID)" "the container $ID is stopped: start it (pct start $ID)"; fi
    install_motd
    say "Hecho: entra de nuevo en el contenedor y verás el cartel." "Done: log in to the container again and you will see the banner."
    exit 0
fi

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
existing_share() { # the volume this script made on an earlier run: it is used again, never made twice
    command -v lvs >/dev/null 2>&1 || return 1
    lvs --noheadings -o vg_name,lv_name 2>/dev/null | awk '$2 == "veritmo-share" {found = 1} END {exit !found}'
}
share_mounted() { awk -v m="$SHARE_MOUNT" '$2 == m {found = 1} END {exit !found}' "${VERITMO_PROC_MOUNTS:-/proc/mounts}" 2>/dev/null; }
reuse_share() {
    if ! share_mounted && ! grep -qs "[[:space:]]$SHARE_MOUNT[[:space:]]" "$ETC/fstab"; then
        die "el volumen veritmo-share ya existe pero no está montado en $SHARE_MOUNT ni está en fstab: móntalo (mount /dev/<vg>/veritmo-share $SHARE_MOUNT) o bórralo si ya no lo quieres (lvremove)" \
            "the volume veritmo-share exists but is not mounted at $SHARE_MOUNT nor in fstab: mount it (mount /dev/<vg>/veritmo-share $SHARE_MOUNT) or remove it if you no longer want it (lvremove)"
    fi
    REUSE=1; SM_HOST="$SHARE_MOUNT/models"; SM_CT=/mnt/veritmo-models; SD_HOST="$SHARE_MOUNT/media"; SD_CT=/mnt/veritmo-media
    note "ya existe el volumen veritmo-share (de la vez anterior): lo uso, que yo no duplico cosas por deporte" "the volume veritmo-share already exists (from an earlier run): I use it, I do not make another one for sport"
    PLAN_HOST+=("$(m "usar el volumen veritmo-share que ya existe, en $SHARE_MOUNT (sin crear otro ni borrar nada)" "use the volume veritmo-share that already exists, at $SHARE_MOUNT (no new one, nothing removed)")")
}
decide_shares() {
    [[ -n "$SM_HOST$SD_HOST" ]] && return 0
    if [[ -z "$MAKE_VOLUME" ]] && existing_share && { [[ "$SHARE_ASKED" == 0 ]] || [[ "$WANT_REUSE" == 1 ]]; }; then reuse_share; return 0; fi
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
    SM_HOST="$SHARE_MOUNT/models"; SM_CT=/mnt/veritmo-models; SD_HOST="$SHARE_MOUNT/media"; SD_CT=/mnt/veritmo-media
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
    run mkdir -p "$SM_HOST" "$SD_HOST"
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
    if [[ "$DRY" == 1 ]]; then echo "+ apt-get install -y $pkg   (only if it is not there)"; elif ! dpkg -s "$pkg" >/dev/null 2>&1; then run apt-get install -y -qq "$pkg"; fi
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
    [[ "$DRY" == 1 ]] || check_share "$what" "$dir"
}

check_share() { # what host
    local what="$1" host="$2" fstype owner mode
    if [[ "$DRY" == 1 ]]; then step "$what: $host se comprobaría en el host (existe y el contenedor puede escribir en ella)" "$what: $host would be checked on the host (it exists and the container can write in it)"; return 0; fi
    [[ -d "$host" ]] || die "$what: $host no es una carpeta de este host (móntala o créala antes: Veritmo nunca crea una carpeta compartida)" "$what: $host is not a folder on this host (mount or create it first: Veritmo never makes a shared folder)"
    [[ "$PRIVILEGED" == 1 ]] && return 0
    fstype="$(stat -f -c %T "$host" 2>/dev/null || echo unknown)"; owner="$(stat -c %u "$host")"; mode="$(stat -c %a "$host")"
    if [[ "$owner" == "$ROOT_UID" ]] || (( (8#$mode & 2) != 0 )); then return 0; fi
    case "$fstype" in
        nfs*|cifs|smb*|fuse*)
            die "$what: $host es una carpeta de red ($fstype) de uid $owner. El root de un contenedor sin privilegios es el uid $ROOT_UID del host y un recurso de red decide él quién escribe: mapéalo en el servidor (NFS: all_squash,anonuid=$ROOT_UID,anongid=$ROOT_GID) o usa --privileged. No se cambió nada." \
                "$what: $host is a network folder ($fstype) owned by uid $owner. The root of an unprivileged container is uid $ROOT_UID on the host, and a network share decides itself who may write: map it on the server (NFS: all_squash,anonuid=$ROOT_UID,anongid=$ROOT_GID), or use --privileged. Nothing was changed." ;;
    esac
    if [[ "$FIX_PERMISSIONS" == 1 ]]; then
        step "$what: $host pasa a ser del uid $ROOT_UID (el root del contenedor); lo que hay dentro no se toca" "$what: $host becomes owned by uid $ROOT_UID (the container's root); what is inside is left as it is"
        journal "chown $ROOT_UID:$ROOT_GID $host"; chown "$ROOT_UID:$ROOT_GID" "$host"
    else
        die "$what: $host es del uid $owner y el root de un contenedor sin privilegios es el uid $ROOT_UID del host, así que no podría escribir. Arréglalo con: chown $ROOT_UID:$ROOT_GID $host   (o vuelve a ejecutar con --fix-permissions, o usa --privileged). No se cambió nada." \
            "$what: $host is owned by uid $owner and the root of an unprivileged container is uid $ROOT_UID on the host, so it could not write there. Fix it with: chown $ROOT_UID:$ROOT_GID $host   (or run again with --fix-permissions, or use --privileged). Nothing was changed."
    fi
}


# --- the questions: password, user, network, and (in the custom mode) name, resources and isolation ------------------------------------------------------------
wizard() {
    [[ "$INTERACTIVE" == 1 ]] || return 0
    local mode ans c m2 d ssh_user=0 ssh_key=0
    if [[ "$HAVE_UI" == 1 ]]; then
        ui --title "Veritmo" --msgbox "$(m "¡Hola! Voy a montarte un contenedor ligero de Proxmox con Veritmo dentro, y a darle una tarjeta gráfica si hay una libre.\n\nTe haré unas preguntas; con Intro aceptas lo que propongo (suele ser lo sensato, no somos buenos pero sí unos cachondos, de graciosos, ¿eh? Y algo raros, también). No toco nada hasta que veas el plan completo y digas que sí.\n\nLas tarjetas de las máquinas virtuales ni las miro: lo prometo." "Hi! I am going to build you a light Proxmox container with Veritmo inside, and give it a graphics card if one is free.\n\nI will ask a few questions; Enter takes what I suggest (usually the sensible thing: we are not good, but we are funny: \"cachondos\" in Spanish, which sounds better there. And a bit weird, too). Nothing is touched until you have seen the whole plan and said yes.\n\nThe cards of virtual machines I will not even look at: promise.")" 18 74 || cancelled
    fi
    mode="$(ask_choice "Veritmo" "¿Cómo quieres instalarlo?" "How do you want to install it?" quick \
        quick "$(m "Rápida: contraseña, red, tarjeta y carpetas" "Quick: password, network, card and folders")" \
        custom "$(m "Personalizada: también nombre, recursos y aislamiento" "Custom: also name, resources and isolation")")" || cancelled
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
        while :; do MEMORY="$(ask_text "$(m "Memoria" "Memory")" "¿Cuánta memoria (MB)? Veritmo se limita al 85 % de esto." "How much memory (MB)? Veritmo keeps itself within 85% of it." "$MEMORY")" || cancelled; [[ "$MEMORY" =~ ^[0-9]+$ && "$MEMORY" -ge 1024 ]] && break; done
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
    wizard_folders
}

pick_folder() { # models|media: where it goes
    local which="$1" label c srv path host ct var net
    if [[ "$which" == models ]]; then label="$(m "los modelos (decenas de GB: lo que más pesa)" "the models (tens of GB: the heaviest thing)")"; else label="$(m "lo que Veritmo genera (vídeos, imágenes y música: crece sin parar)" "what Veritmo generates (videos, pictures and music: it never stops growing)")"; fi
    c="$(ask_choice "$(m "Carpeta" "Folder")" "¿Dónde guardo $label?" "Where do I keep $label?" local \
        local "$(m "Una carpeta de este Proxmox (disco o NAS ya montado)" "A folder on this Proxmox (a disk or a mounted NAS)")" \
        nfs "$(m "Un NAS por NFS (lo monto yo)" "A NAS over NFS (I mount it)")" \
        smb "$(m "Una carpeta de red Samba/SMB (la monto yo)" "A Samba/SMB network folder (I mount it)")" \
        inside "$(m "Dentro del contenedor (necesita más disco)" "Inside the container (needs more disk)")")" || cancelled
    if [[ "$which" == models ]]; then host=SM_HOST; ct=SM_CT; net=NET_MODELS; ct_val=/mnt/veritmo-models; else host=SD_HOST; ct=SD_CT; net=NET_MEDIA; ct_val=/mnt/veritmo-media; fi
    case "$c" in
        local)
            while :; do
                path="$(ask_text "$(m "Carpeta" "Folder")" "Ruta de la carpeta en este Proxmox (tiene que existir), por ejemplo /mnt/disco/veritmo:" "Path of the folder on this Proxmox (it must exist), for example /mnt/disk/veritmo:" "")" || cancelled
                [[ "$path" == /* && "$path" != *[,\ ]* && -d "$path" ]] && break
                if [[ "$HAVE_UI" == 1 ]]; then ui --msgbox "$(m "$path no es una carpeta que exista aquí (sin comas ni espacios en la ruta)." "$path is not a folder that exists here (no commas or spaces in the path).")" 9 70 || true; else say "$path no existe." "$path does not exist."; fi
            done
            printf -v "$host" '%s' "$path"; printf -v "$ct" '%s' "$ct_val" ;;
        nfs)
            srv="$(ask_text "NFS" "Servidor NFS (nombre o IP del NAS):" "NFS server (name or IP of the NAS):" "")" || cancelled
            path="$(ask_text "NFS" "Carpeta exportada, por ejemplo /volume1/veritmo:" "Exported folder, for example /volume1/veritmo:" "/")" || cancelled
            printf -v "$net" '%s' "nfs:$srv:$path"; printf -v "$host" '%s' "$NAS_MOUNT/$which"; printf -v "$ct" '%s' "$ct_val" ;;
        smb)
            srv="$(ask_text "SMB" "Recurso de red, por ejemplo //192.168.1.20/veritmo o //nas/veritmo/modelos:" "Network share, for example //192.168.1.20/veritmo or //nas/veritmo/models:" "//")" || cancelled
            if [[ -z "$SMB_CRED$SMB_USER" ]]; then
                SMB_USER="$(ask_text "SMB" "Usuario del recurso:" "User of the share:" "")" || cancelled
                SMB_PASS="$(ask_secret "SMB" "Contraseña de ese usuario:" "Password of that user:")" || cancelled
            fi
            printf -v "$net" '%s' "smb:${srv}"; printf -v "$host" '%s' "$NAS_MOUNT/$which"; printf -v "$ct" '%s' "$ct_val" ;;
        inside) : ;;
    esac
}
wizard_folders() {
    if [[ -n "$SM_HOST$SD_HOST$MAKE_VOLUME" ]]; then SHARE_ASKED=1; return 0; fi
    local c pool opts=()
    pool="$(pools | head -1)"
    if existing_share; then opts+=(reuse "$(m "Usar el volumen que ya creé (veritmo-share, en $SHARE_MOUNT)" "Use the volume I already made (veritmo-share, at $SHARE_MOUNT)")")
    elif [[ -n "$pool" ]]; then opts+=(volume "$(m "Todo en un volumen nuevo de este Proxmox (recomendado)" "All in a new volume of this Proxmox (recommended)")"); fi
    opts+=(choose "$(m "Elegir dónde va cada cosa (carpeta, NAS, Samba)" "Choose where each thing goes (folder, NAS, Samba)")" \
           inside "$(m "Todo dentro del contenedor (necesita más disco)" "All inside the container (needs more disk)")")
    c="$(ask_choice "$(m "Modelos y lo generado" "Models and what is generated")" \
        "Los modelos pesan bastante (decenas de GB, y bastante más si instalas todo) y lo que Veritmo genera (vídeos, imágenes y música) no deja de crecer. Conviene guardarlos fuera del contenedor, en un sitio con mucho espacio, donde tú quieras." \
        "The models weigh a lot (tens of GB, and quite a bit more if you install everything) and what Veritmo generates (videos, pictures and music) never stops growing. It is better to keep them outside the container, in a place with plenty of room, wherever you want." "$(existing_share && echo reuse || { [[ -n "$pool" ]] && echo volume || echo inside; })" "${opts[@]}")" || cancelled
    SHARE_ASKED=1
    case "$c" in
        volume)
            WANT_VOLUME=1
            if [[ "$(pools | grep -c .)" -gt 1 ]]; then
                local p_opts=() pv pl pf
                while read -r pv pl pf; do p_opts+=("$pv $pl $pf" "$pv/$pl ($pf GB $(m "libres" "free"))"); done < <(pools)
                POOL_PICK="$(ask_choice "$(m "Volumen" "Volume")" "¿En qué almacenamiento LVM-thin creo el volumen? Los modelos y lo generado pueden ocupar cientos de GB: elige el que tenga más espacio." "In which LVM-thin storage do I make the volume? The models and what is generated can take hundreds of GB: pick the one with the most room." "$(pools | head -1)" "${p_opts[@]}")" || cancelled
            fi ;;
        reuse) WANT_REUSE=1 ;;
        choose) pick_folder models; pick_folder media ;;
        *) : ;;
    esac
    if [[ -n "$SM_HOST" && "$SM_HOST" == "$SD_HOST" ]] || [[ -n "$NET_MODELS" && "$NET_MODELS" == "$NET_MEDIA" ]]; then
        say "Los modelos y lo generado necesitan dos carpetas distintas." "The models and what is generated need two different folders." >&2; exit 2
    fi
}

# --- the plan: what was found, what would be done, and the question ----------------------------------------------------------------------------------------------
echo "# $(m "Veritmo en un contenedor de Proxmox" "Veritmo in a Proxmox container")$([[ "$DRY" == 1 ]] && m " (simulación: no se hace nada)" " (dry run: nothing is done)" || true)"

wizard
gen_pw() { LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 16 || true; }
if [[ -z "$ROOT_PASSWORD" ]]; then GEN_ROOT=1; if [[ "$DRY" == 1 ]]; then ROOT_PASSWORD="<a password>"; else ROOT_PASSWORD="$(gen_pw)"; fi; fi
if [[ -n "$SUDO_NAME" && -z "$SUDO_PASSWORD" ]]; then GEN_SUDO=1; if [[ "$DRY" == 1 ]]; then SUDO_PASSWORD="<a password>"; else SUDO_PASSWORD="$(gen_pw)"; fi; fi
choose_gpu
if [[ -n "$GPU_ADDR" ]]; then
    if [[ "$GPU_STATE" == host ]]; then
        HOST_DRIVER_VERSION="$(host_driver_version)"
        note "el host ya tiene el driver NVIDIA $HOST_DRIVER_VERSION: el contenedor recibirá el userland de esa versión" "the host already has NVIDIA driver $HOST_DRIVER_VERSION: the container will get the userland of that version"
    elif secure_boot_on; then
        secure_boot_guide
        if [[ "$GPU" == nvidia ]]; then
            die "no se cambió nada: has pedido la tarjeta (--gpu nvidia) y con Secure Boot activo no se puede" "nothing was changed: you asked for the card (--gpu nvidia) and with Secure Boot on it cannot be done"
        fi
        # a card that was wanted is not quietly left out: in a terminal the container without it has to be asked for
        if [[ "$INTERACTIVE" == 1 ]] && ! ask_yes "¿Creo ahora el contenedor sin la tarjeta (en CPU)?" "Create the container now without the card (on the CPU)?" n; then
            say "No se ha cambiado nada. Desactiva Secure Boot y vuelve a ejecutar el script." "Nothing was changed. Turn Secure Boot off and run the script again."
            exit 0
        fi
        SKIPPED_CARD="$GPU_NAME"
        note "Secure Boot está activo: no se puede instalar el driver; el contenedor irá sin tarjeta" "Secure Boot is on: the driver cannot be installed; the container goes with no card"
        GPU_ADDR=""
    else
        # a free card and no driver on the host: installing one is the most invasive thing this does, so it needs a yes
        want_driver=0
        if [[ "$INSTALL_HOST_DRIVER" == 1 ]]; then want_driver=1
        elif [[ "$INTERACTIVE" == 1 ]]; then
            say "El host no tiene el driver de NVIDIA y la tarjeta $GPU_NAME está libre. Instalarlo compila un módulo del kernel (unos minutos), no toca la tarjeta de ninguna máquina virtual y se puede deshacer." \
                "The host has no NVIDIA driver and the card $GPU_NAME is free. Installing it compiles a kernel module (a few minutes), does not touch any virtual machine's card and can be undone."
            if ask_yes "¿Lo instalo ahora?" "Install it now?" n; then want_driver=1; fi
        fi
        if [[ "$want_driver" == 1 ]]; then
            choose_driver_version
            HOST_DRIVER_VERSION="$DRIVER_VERSION"
            PLAN_HOST+=("$(m "instalar el driver NVIDIA $DRIVER_VERSION en el host (módulos abiertos, DKMS), bloquear nouveau y dejar cargado el módulo al arrancar" "install NVIDIA driver $DRIVER_VERSION on the host (open modules, DKMS), block nouveau and load the module at boot")")
        else
            note "el host no tiene driver NVIDIA y no se ha pedido instalarlo (--install-host-driver): el contenedor irá sin tarjeta" "the host has no NVIDIA driver and installing one was not asked for (--install-host-driver): the container goes with no card"
            GPU_ADDR=""
        fi
    fi
fi

decide_shares
if [[ -n "$SM_HOST" && -z "$MAKE_VOLUME" && -z "$NET_MODELS" && "$REUSE" == 0 ]]; then check_share --share-models "$SM_HOST"; fi
if [[ -n "$SD_HOST" && -z "$MAKE_VOLUME" && -z "$NET_MEDIA" && "$REUSE" == 0 ]]; then check_share --share-media "$SD_HOST"; fi
[[ -z "$NET_MODELS" ]] || PLAN_HOST+=("$(m "montar la carpeta de red ${NET_MODELS#*:} en el host y dársela al contenedor para los modelos" "mount the network folder ${NET_MODELS#*:} on the host and give it to the container for the models")")
[[ -z "$NET_MEDIA" ]] || PLAN_HOST+=("$(m "montar la carpeta de red ${NET_MEDIA#*:} en el host y dársela al contenedor para lo generado" "mount the network folder ${NET_MEDIA#*:} on the host and give it to the container for what is generated")")

if [[ -z "$ID" ]]; then
    if command -v pvesh >/dev/null 2>&1; then ID="$(pvesh get /cluster/nextid 2>/dev/null || true)"; fi
    if [[ -z "$ID" ]]; then if [[ "$DRY" == 1 ]]; then ID="<next free id>"; else die "no pude saber el siguiente id libre: da --id" "I could not find the next free id: give --id"; fi; fi
fi
if [[ "$DRY" == 0 ]] && pct status "$ID" >/dev/null 2>&1; then die "el contenedor $ID ya existe: elige otro --id (o --update-gpu para actualizar este)" "the container $ID already exists: choose another --id (or --update-gpu to update this one)"; fi
if [[ -z "$STORAGE" ]]; then
    if command -v pvesm >/dev/null 2>&1; then STORAGE="$(pvesm status --content rootdir 2>/dev/null | awk 'NR > 1 {print $1; exit}')"; fi
    if [[ -z "$STORAGE" ]]; then if [[ "$DRY" == 1 ]]; then STORAGE="<a storage that holds containers>"; else die "ningún almacenamiento admite contenedores: da --storage" "no storage holds containers: give --storage"; fi; fi
fi
PLAN_HOST+=("$(m "crear el contenedor $ID ($DISK GB de disco, $CORES núcleos, $MEMORY MB) $([[ "$ONBOOT" == 1 ]] && echo "y arrancarlo con el host" || echo "(no arranca con el host: lo arrancas tú con pct start $ID)")" "create container $ID ($DISK GB disk, $CORES cores, $MEMORY MB)$([[ "$ONBOOT" == 1 ]] && echo " and start it with the host" || echo " (it does not start with the host: you start it with pct start $ID)")")")
if [[ "$IP" == dhcp ]]; then PLAN_HOST+=("$(m "red: dirección automática (DHCP) en $BRIDGE" "network: automatic address (DHCP) on $BRIDGE")"); else PLAN_HOST+=("$(m "red: dirección fija $IP, puerta $GW, en $BRIDGE" "network: fixed address $IP, gateway $GW, on $BRIDGE")"); fi
if [[ "$GEN_ROOT" == 1 ]]; then PLAN_HOST+=("$(m "ponerle una contraseña de root generada (te la diré al final)" "give it a generated root password (I will tell you at the end)")"); else PLAN_HOST+=("$(m "ponerle la contraseña de root que has elegido" "give it the root password you chose")"); fi
if [[ "$SSH" == 1 ]]; then PLAN_HOST+=("$(m "activar SSH$([[ -n "$SSH_KEY" ]] && echo " (con tu clave pública)")$([[ "$ROOT_SSH_PW" == 1 ]] && echo ", y root podrá entrar con contraseña (menos seguro)")" "turn on SSH$([[ -n "$SSH_KEY" ]] && echo " (with your public key)")$([[ "$ROOT_SSH_PW" == 1 ]] && echo ", and root will be able to log in with a password (less safe)")")"); fi
if [[ -n "$SUDO_NAME" ]]; then PLAN_HOST+=("$(m "crear el usuario $SUDO_NAME con sudo" "make the user $SUDO_NAME, with sudo")"); fi
if [[ -n "$GPU_ADDR" ]]; then PLAN_HOST+=("$(m "pasarle la tarjeta $GPU_NAME (solo esa)" "give it the card $GPU_NAME (that one only)")"); fi
if [[ -n "$SM_HOST" ]]; then PLAN_HOST+=("$(m "montar $SM_HOST (modelos) en el contenedor" "mount $SM_HOST (models) in the container")"); fi
if [[ -n "$SD_HOST" ]]; then PLAN_HOST+=("$(m "montar $SD_HOST (lo generado) en el contenedor" "mount $SD_HOST (what is generated) in the container")"); fi

echo
step "esto es lo que voy a hacer en el host" "this is what I will do on the host"
for p in "${PLAN_HOST[@]}"; do echo "  - $p"; done
echo "  - $(m "instalar Veritmo dentro, sin pantalla, y dejarlo como servicio" "install Veritmo inside, with no screen, and run it as a service")"
echo
if [[ "$DRY" == 0 && "$YES" == 0 ]]; then
    if [[ "$INTERACTIVE" == 0 ]]; then die "no cambio tu sistema sin confirmación: ejecútalo en una terminal, o añade --yes" "I will not change your system without confirmation: run it in a terminal, or add --yes"; fi
    if [[ "$HAVE_UI" == 1 ]]; then
        plan_text="$(m "Esto es lo que voy a hacer en el host:" "This is what I will do on the host:")"$'\n'; for p in "${PLAN_HOST[@]}"; do plan_text+="  - $p"$'\n'; done
        plan_text+="  - $(m "instalar Veritmo dentro, sin pantalla, y dejarlo como servicio" "install Veritmo inside, with no screen, and run it as a service")"$'\n\n'"$(m "¿Le damos?" "Shall we?")"
        ui --title "Veritmo" --scrolltext --defaultno $([[ "$UI" == es ]] && echo '--yes-button Sí --no-button No') --yesno "$plan_text" 24 80 || cancelled
    else
        ask_yes "¿Le damos?" "Shall we?" n || { say "No se ha cambiado nada." "Nothing was changed."; exit 0; }
    fi
fi

# --- doing it -----------------------------------------------------------------------------------------------------------------------------------------------------
make_share_volume
if [[ "$REUSE" == 1 ]]; then
    share_mounted || run mount "$SHARE_MOUNT"
    run mkdir -p "$SM_HOST" "$SD_HOST"
    if [[ "$PRIVILEGED" == 0 ]]; then run chown "$ROOT_UID:$ROOT_GID" "$SM_HOST" "$SD_HOST"; fi
fi
[[ -z "$NET_MODELS" ]] || mount_network models "$NET_MODELS" "$SM_HOST"
[[ -z "$NET_MEDIA" ]] || mount_network media "$NET_MEDIA" "$SD_HOST"
if [[ -n "$MAKE_VOLUME" && "$PRIVILEGED" == 0 ]]; then run chown "$ROOT_UID:$ROOT_GID" "$SM_HOST" "$SD_HOST"; fi
if [[ -n "$GPU_ADDR" && "$GPU_STATE" == free ]]; then install_host_driver; fi

if [[ -z "$TEMPLATE" ]]; then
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
step "la plantilla $TEMPLATE, solo se descarga si $TEMPLATE_STORAGE no la tiene (pesa más de 100 MB: tarda un poco; no está colgado)" "the template $TEMPLATE, downloaded only if $TEMPLATE_STORAGE does not have it (it weighs over 100 MB: it takes a while; it is not stuck)"
if [[ "$DRY" == 1 ]]; then run pveam download "$TEMPLATE_STORAGE" "$TEMPLATE"
elif ! pveam list "$TEMPLATE_STORAGE" | grep -q "$TEMPLATE"; then run pveam download "$TEMPLATE_STORAGE" "$TEMPLATE"; fi

net="name=eth0,bridge=$BRIDGE,ip=$IP"; [[ -n "$GW" ]] && net+=",gw=$GW"; [[ -n "$VLAN" ]] && net+=",tag=$VLAN"
unpriv=1; kind="$(m "sin privilegios" "unprivileged")"; if [[ "$PRIVILEGED" == 1 ]]; then unpriv=0; kind="$(m "privilegiado" "privileged")"; fi
step "el contenedor: ligero ($DISK GB de disco), $kind$([[ "$ONBOOT" == 1 ]] && echo ", arranca con el host" || echo ", no arranca con el host")" "the container: light ($DISK GB disk), $kind$([[ "$ONBOOT" == 1 ]] && echo ", starts with the host" || echo ", does not start with the host")"
create=(pct create "$ID" "$TEMPLATE_STORAGE:vztmpl/$TEMPLATE" --hostname "$CT_HOSTNAME" --cores "$CORES" --memory "$MEMORY" --swap 0
    --rootfs "$STORAGE:$DISK" --net0 "$net" --unprivileged "$unpriv" --features nesting=1 --onboot "$ONBOOT" --ostype ubuntu)
[[ -n "$DNS" ]] && create+=(--nameserver "$DNS")
run "${create[@]}"

if [[ -n "$GPU_ADDR" ]]; then
    GPU_MINOR="$(gpu_minor)"
    if [[ -z "$GPU_MINOR" ]]; then
        if [[ "$DRY" == 1 ]]; then GPU_MINOR="<minor>"; else die "no pude saber el número de dispositivo de la tarjeta $GPU_ADDR" "I could not find the device number of the card $GPU_ADDR"; fi
    fi
    majors="$(nvidia_majors)"; devices="$(nvidia_nodes)"
    if [[ "$DRY" == 1 && -z "$devices" ]]; then devices="$DEV/nvidia$GPU_MINOR $DEV/nvidiactl $DEV/nvidia-uvm $DEV/nvidia-uvm-tools"; majors="<majors>"; fi
    [[ "$DRY" == 1 || -n "$devices" ]] || die "no hay /dev/nvidia* en el host: ¿está cargado el driver?" "no /dev/nvidia* on the host: is the driver loaded?"
    step "NVIDIA: la tarjeta entra en el contenedor como dispositivos; estas líneas $([[ "$DRY" == 1 ]] && m "se añadirían a" "se añaden a") $PVE_LXC_DIR/$ID.conf" \
         "NVIDIA: the card goes into the container as devices; these lines $([[ "$DRY" == 1 ]] && echo "would be added to" || echo "are being added to") $PVE_LXC_DIR/$ID.conf"
    conf_lines=()
    for mj in $majors; do conf_lines+=("lxc.cgroup2.devices.allow: c $mj:* rwm"); done
    for d in $devices; do rel="dev/${d#"$DEV"/}"; conf_lines+=("lxc.mount.entry: $d $rel none bind,optional,create=file"); done
    for l in "${conf_lines[@]}"; do if [[ "$DRY" == 1 ]]; then echo "  $l"; else echo "$l" >>"$PVE_LXC_DIR/$ID.conf"; journal "added to $ID.conf: $l"; fi; done
fi

n=0
if [[ -n "$SM_HOST" ]]; then step "la carpeta de modelos del host, montada en el contenedor" "the models folder of the host, mounted in the container"; run pct set "$ID" "-mp$n" "$SM_HOST,mp=$SM_CT,backup=0"; n=$((n + 1)); fi
if [[ -n "$SD_HOST" ]]; then step "la carpeta de lo generado, montada en el contenedor" "the folder for what is generated, mounted in the container"; run pct set "$ID" "-mp$n" "$SD_HOST,mp=$SD_CT,backup=0"; n=$((n + 1)); fi

run pct start "$ID"
step "dándole un café al contenedor mientras espera a que le llegue la red" "giving the container a coffee while it waits for its network"
inside 'for i in $(seq 1 60); do getent hosts github.com >/dev/null 2>&1 && exit 0; sleep 1; done; echo "the container has no network (bridge, gateway or DNS)" >&2; exit 1'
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
    inside 'export DEBIAN_FRONTEND=noninteractive LC_ALL=C; for i in $(seq 1 60); do apt-get update -qq && break; [ "$i" = 60 ] && exit 1; sleep 5; done; apt-get -o DPkg::Lock::Timeout=300 install -y -qq openssh-server >/dev/null'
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

step "lo que el contenedor necesita para correr Veritmo (y Chrome, para los gráficos animados): poco, sin compilador" "what the container needs to run Veritmo (and Chrome, for the motion graphics): small, no compiler"
inside 'export DEBIAN_FRONTEND=noninteractive LC_ALL=C; for i in $(seq 1 60); do apt-get update -qq && break; [ "$i" = 60 ] && exit 1; sleep 5; done; apt-get -o DPkg::Lock::Timeout=300 install -y -qq --no-install-recommends ca-certificates curl tar xz-utils ffmpeg fonts-liberation fonts-noto-color-emoji libnss3 libatk-bridge2.0-0 libcups2 libdrm2 libxkbcommon0 libxcomposite1 libxdamage1 libxfixes3 libxrandr2 libgbm1 libpango-1.0-0 libcairo2 libasound2t64 >/dev/null'
step "sin rsyslog: el registro está en journald, y rsyslog solo llenaba de avisos de AppArmor el registro del host" "without rsyslog: the log is in journald, and rsyslog only filled the host's log with AppArmor warnings"
inside 'systemctl disable --now rsyslog 2>/dev/null || true'
if [[ -n "$GPU_ADDR" ]]; then install_userland "$HOST_DRIVER_VERSION"; fi

what_release="$RELEASE"; [[ -n "$ARCHIVE_URL" ]] && what_release="$ARCHIVE_URL"
step "Veritmo ($what_release), comprobado con su SHA-256 (pesa lo suyo: unos minutos y una barra de descarga; no está colgado, está pensando en sus cosas)" "Veritmo ($what_release), checked against its SHA-256 (it is chunky: a few minutes and a download bar; it is not stuck, it is just thinking about life)"
if [[ -n "$ARCHIVE_URL" ]]; then
    inside "mkdir -p $PROGRAM_DIR && cd /tmp && curl -fSL --progress-bar -o veritmo.tar.gz '$ARCHIVE_URL' && curl -fsSL -o veritmo.tar.gz.sha256 '$ARCHIVE_URL.sha256' && echo \"\$(cut -d' ' -f1 veritmo.tar.gz.sha256)  veritmo.tar.gz\" | sha256sum -c - && tar -xz -C $PROGRAM_DIR --strip-components=1 -f veritmo.tar.gz && rm -f veritmo.tar.gz veritmo.tar.gz.sha256"
else
    if [[ "$RELEASE" == latest ]]; then tagexpr="\$(curl -fsSL -o /dev/null -w '%{url_effective}' $BASE_URL/latest | sed 's|.*/||')"; else tagexpr="$RELEASE"; fi
    inside "TAG=$tagexpr; VER=\${TAG#v}; URL=$BASE_URL/download/\$TAG/veritmo-\$VER-linux-x64.tar.gz; mkdir -p $PROGRAM_DIR && cd /tmp && curl -fSL --progress-bar -o veritmo.tar.gz \"\$URL\" && curl -fsSL -o veritmo.tar.gz.sha256 \"\$URL.sha256\" && echo \"\$(cut -d' ' -f1 veritmo.tar.gz.sha256)  veritmo.tar.gz\" | sha256sum -c - && tar -xz -C $PROGRAM_DIR --strip-components=1 -f veritmo.tar.gz && rm -f veritmo.tar.gz veritmo.tar.gz.sha256"
fi

step "la instalación, sin página (los modelos van a la carpeta compartida si la hay)" "the install, without a page (the models go to the shared folder when there is one)"
setup="$PROGRAM_DIR/veritmo setup --unattended --dir $INSTALL_DIR --features $FEATURES --lang $UI"
[[ -n "$SM_CT" ]] && setup+=" --share-models $SM_CT"
inside "$setup"

step "el servicio: arranca con el contenedor, pide un token de acceso y guarda lo generado donde dijiste" "the service: it starts with the container, asks for an access token, keeps what is generated where you said"
service="$PROGRAM_DIR/veritmo service install --dir $INSTALL_DIR --addr $ADDR --generate-token"
[[ -n "$SD_CT" ]] && service+=" --media-dir $SD_CT"
if [[ "$DRY" == 1 ]]; then inside "$service"; install_motd; step "y al final imprime la dirección, el token y la página de la instalación (/setup/)" "then it prints the address, the token and the page of the install (/setup/)"; exit 0; fi

out="$(pct exec "$ID" -- bash -c "$service")"
token="$(printf '%s\n' "$out" | sed -n 's/^Access token: \([0-9a-f]*\).*/\1/p' | head -1)"
install_motd
ip="$(pct exec "$ID" -- hostname -I | awk '{print $1}')"; port="${ADDR##*:}"
echo
say "¡Listo! Veritmo ya está currando en el contenedor $ID." "Done! Veritmo is up and working in the container $ID."
echo "  Veritmo $(m "(la aplicación):" "(the app):")        http://$ip:$port/?t=$token"
echo "  $(m "Instalación y gestión:" "Install and manage:")   http://$ip:$port/setup/?t=$token"
echo "  $(m "(Ctrl+clic, o ⌘+clic en Mac, sobre un enlace lo abre en el navegador)" "(Ctrl+click, or ⌘+click on a Mac, on a link opens it in the browser)")"
echo "  Token:      $token   $(m "(la aplicación te lo pide: deja la dirección en blanco; queda en /etc/veritmo/env)" "(the app asks for it: leave the address empty; it stays in /etc/veritmo/env)")"
[[ -n "$GPU_ADDR" ]] && echo "  $(m "Tarjeta:    " "Card:       ")$GPU_NAME"
if [[ "$GEN_ROOT" == 1 ]]; then echo "  $(m "Entrar:      " "Log in:     ")root / $ROOT_PASSWORD   $(m "(la generé yo; cámbiala con passwd; solo se muestra ahora)" "(I made it; change it with passwd; it is shown only now)")"
else echo "  $(m "Entrar:      " "Log in:     ")root   $(m "(con la contraseña que elegiste)" "(with the password you chose)")"; fi
if [[ "$SSH" == 1 ]]; then echo "  SSH:        ssh $([[ -n "$SUDO_NAME" ]] && echo "$SUDO_NAME" || echo root)@$ip$([[ -n "$SSH_KEY" ]] && echo "   $(m "(con tu clave)" "(with your key)")")"; fi
if [[ -n "$SUDO_NAME" ]]; then
    echo "  $(m "Con sudo:    " "With sudo:   ")$SUDO_NAME$([[ "$GEN_SUDO" == 1 ]] && echo " / $SUDO_PASSWORD")   $(m "(SSH con contraseña: ssh $SUDO_NAME@$ip)" "(SSH with a password: ssh $SUDO_NAME@$ip)")"
else echo "  $(m "Consola:     " "Console:     ")pct enter $ID   $(m "(o la consola de Proxmox; root no puede entrar por SSH con contraseña: crea un usuario con --user)" "(or the Proxmox console; root cannot log in by SSH with a password: make a user with --user)")"; fi
[[ -n "$SM_HOST" ]] && echo "  $(m "Modelos en: " "Models in:  ")$SM_HOST $(m "(carpeta del host)" "(the host's folder)")"
[[ -n "$SD_HOST" ]] && echo "  $(m "Generado en:" "Made in:    ")$SD_HOST $(m "(carpeta del host)" "(the host's folder)")"
if [[ -n "$SKIPPED_CARD" ]]; then
    echo
    say "La tarjeta $SKIPPED_CARD NO está en el contenedor (Secure Boot estaba activo). Para añadirla: desactiva Secure Boot y vuelve a ejecutar el script con --install-host-driver (crea otro contenedor: borra este con pct destroy $ID si ya no lo quieres)." \
        "The card $SKIPPED_CARD is NOT in the container (Secure Boot was on). To add it: turn Secure Boot off and run the script again with --install-host-driver (it makes another container: delete this one with pct destroy $ID if you no longer want it)."
fi
echo
say "Para deshacerlo:" "To undo it:"
echo "  $(m "el contenedor:   " "the container:  ")pct stop $ID && pct destroy $ID   $(m "(las carpetas compartidas NO se borran)" "(the shared folders are NOT deleted)")"
[[ -n "$MAKE_VOLUME" ]] && echo "  $(m "el volumen:      " "the volume:     ")umount $SHARE_MOUNT; $(m "borra su línea de" "delete its line in") /etc/fstab; lvremove /dev/*/veritmo-share"
[[ "$GPU_STATE" == free && -n "$GPU_ADDR" ]] && echo "  $(m "el driver:       " "the driver:     ")nvidia-installer --uninstall; rm $ETC/modprobe.d/veritmo-nvidia.conf $ETC/modules-load.d/veritmo-nvidia.conf $ETC/udev/rules.d/70-veritmo-nvidia.rules; update-initramfs -u -k all"
echo "  $(m "Gracias a ProxMenux (github.com/MacRimi/ProxMenux) y a Jonatan Castro (jonatancastro.com), que nos enseñó a usarlo." "Thanks to ProxMenux (github.com/MacRimi/ProxMenux) and to Jonatan Castro (jonatancastro.com), who taught us to use it.")"
echo "  $(m "registro de lo hecho en el host:" "log of what was done on the host:") $LOG_FILE"
[[ -n "$GPU_ADDR" ]] && echo "  $(m "tras actualizar el driver del host:" "after a driver upgrade of the host:") bash $0 --update-gpu --id $ID"
true
