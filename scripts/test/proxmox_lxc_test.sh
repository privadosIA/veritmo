#!/usr/bin/env bash
# Tests of scripts/proxmox/veritmo-lxc.sh on a simulated Proxmox host: the one of the person it was written with (an Intel card for the console, an RTX 4070 that
# a virtual machine owns through vfio, and a free RTX 5060 Ti), a fake NVIDIA server and a fake `pct`. Golden files in golden/ hold what a dry run prints
# (UPDATE_GOLDEN=1 rewrites them: read the diff before committing). Nothing here touches a real host.
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

GOLDEN="$TEST_REPO/scripts/test/golden"
golden() { # name actual: the folder of the sandbox is different every time, so it is written as <T>
    local got="${2//$T_DIR/<T>}"
    if [[ -n "${UPDATE_GOLDEN:-}" ]]; then printf '%s\n' "$got" >"$GOLDEN/$1"; return; fi
    assert_eq "$1 is what the golden file says" "$(cat "$GOLDEN/$1")" "$got"
}
count() { grep -c "$1" "$CALLS" || true; }

# fake_host builds the machine in the sandbox. Variables of the tests: HOST_DRIVER=1 (the host's NVIDIA driver serves the 5060 Ti), SECURE_BOOT=1,
# NO_SUPPORT=1 (the NVIDIA page lists no 5060 Ti), POOL=1 (an LVM-thin pool with room), MISMATCH=1 (apt sources of another Debian),
# TWO_FREE=1 (no virtual machine: the 4070 is free too), IGPU=1 (the Intel card has its driver on the host and a render node)
fake_host() {
    sandbox
    cp "$TEST_REPO/scripts/proxmox/veritmo-lxc.sh" "$T_DIR/veritmo-lxc.sh"; SCRIPT="$T_DIR/veritmo-lxc.sh"
    H="$T_DIR/h"; CALLS="$T_DIR/calls"; : >"$CALLS"; export CALLS H
    mkdir -p "$H/sys/0000:02:00.0" "$H/sys/0000:81:00.0" "$H/drivers/vfio-pci" "$H/drivers/nvidia" "$H/qemu" "$H/etc" "$H/dev" "$H/proc/0000:81:00.0" "$H/efi" "$H/apt/sources.list.d" "$H/pvelxc"
    ln -s "$H/drivers/vfio-pci" "$H/sys/0000:02:00.0/driver"
    echo "hostpci0: 0000:02:00,pcie=1,x-vga=1" >"$H/qemu/100.conf"
    echo "root:100000:65536" >"$H/etc/subuid"; echo "root:100000:65536" >"$H/etc/subgid"
    printf 'VERSION_CODENAME=trixie\n' >"$H/os-release"
    local suite=trixie; [[ -n "${MISMATCH:-}" ]] && suite=bookworm
    echo "deb http://deb.debian.org/debian $suite main" >"$H/apt/sources.list"
    : >"$H/etc/fstab"
    if [[ -n "${SECURE_BOOT:-}" ]]; then printf '\x06\x00\x00\x00\x01' >"$H/efi/SecureBoot-8be4df61-93ca-11d2-aa0d-00e098032b8c"
    else printf '\x06\x00\x00\x00\x00' >"$H/efi/SecureBoot-8be4df61-93ca-11d2-aa0d-00e098032b8c"; fi
    if [[ -n "${HOST_DRIVER:-}" ]]; then mkdir -p "$H/module/nvidia"; echo 580.126.09 >"$H/module/nvidia/version"; fi
    if [[ -n "${HOST_DRIVER:-}" && -z "${ONE_NVIDIA:-}" ]]; then
        ln -s "$H/drivers/nvidia" "$H/sys/0000:81:00.0/driver"
        printf 'Model: \t\t NVIDIA GeForce RTX 5060 Ti\nDevice Minor: \t 1\n' >"$H/proc/0000:81:00.0/information"
        for n in nvidia1 nvidiactl nvidia-uvm nvidia-uvm-tools nvidia-modeset nvidia0; do : >"$H/dev/$n"; done
    fi
    if [[ -n "${TWO_FREE:-}" ]]; then
        rm -f "$H/qemu/100.conf" "$H/sys/0000:02:00.0/driver"
        if [[ -n "${HOST_DRIVER:-}" ]]; then
            ln -s "$H/drivers/nvidia" "$H/sys/0000:02:00.0/driver"
            mkdir -p "$H/proc/0000:02:00.0"; printf 'Device Minor: \t 0\n' >"$H/proc/0000:02:00.0/information"
        fi
    fi
    if [[ -n "${IGPU:-}" ]]; then
        mkdir -p "$H/sys/0000:00:02.0/drm/renderD128" "$H/drivers/i915" "$H/dev/dri"
        ln -s "$H/drivers/i915" "$H/sys/0000:00:02.0/driver"; : >"$H/dev/dri/renderD128"
    fi
    stub nvidia-smi "ONE='${ONE_NVIDIA:-}'"$'\n''[[ -z "$ONE" || -e "$H/taken" ]] || case "$*" in *" -pm "*) ;; *) exit 9 ;; esac
case "$*" in *" -pm "*) echo "nvidia-smi $*" >>"$CALLS" ;; *pci.bus_id*) printf "00000000:81:00.0, 16311\n00000000:02:00.0, 12282\n" ;; *driver_version*) echo 580.126.09 ;; *) echo "GPU 0: NVIDIA GeForce RTX 5060 Ti (UUID: GPU-x)" ;; esac'
    export VERITMO_LANG=en VERITMO_ETC="$H/etc" VERITMO_PVE_LXC="$H/pvelxc" VERITMO_QEMU_DIR="$H/qemu" VERITMO_SYSFS_PCI="$H/sys" VERITMO_PROC_NVIDIA="$H/proc"
    : >"$H/mounts"
    printf "Character devices:\n  1 mem\n195 nvidia-frontend\n510 nvidia-uvm\n\nBlock devices:\n259 blkext\n" >"$H/proc_devices"; export VERITMO_PROC_DEVICES="$H/proc_devices" VERITMO_SBIN="$H/sbin"
    export VERITMO_PROC_MOUNTS="$H/mounts" VERITMO_MNT_PVE="$T_DIR/mnt/pve" VERITMO_NAS_MOUNT="$T_DIR/mnt/veritmo-nas" VERITMO_PROBE_SECONDS=2
    export VERITMO_EFIVAR_DIR="$H/efi" VERITMO_OS_RELEASE="$H/os-release" VERITMO_APT_DIR="$H/apt" VERITMO_KERNEL=7.0.6-2-pve VERITMO_DEV="$H/dev"
    printf "MemTotal:       65536000 kB\n" >"$H/meminfo"; export VERITMO_PROC_MEMINFO="$H/meminfo"
    # the card by turns: the snippets and the script of the host, the storage settings of Proxmox, and the helper's own view of the machine
    mkdir -p "$H/vz" "$H/sbin" "$H/etc/pve" "$H/turnsys/bus/pci" "$H/turnproc/driver/nvidia"
    ln -sfn "$H/proc" "$H/turnproc/driver/nvidia/gpus"
    ln -sfn "$H/sys" "$H/turnsys/bus/pci/devices"
    printf 'dir: local\n\tpath /var/lib/vz\n\tcontent iso,vztmpl,backup\n\nlvmthin: local-lvm\n\tthinpool data\n\tcontent rootdir,images\n' >"$H/etc/pve/storage.cfg"
    export VERITMO_SYS_MODULE="$H/module"
    export VERITMO_VZ="$H/vz" VERITMO_SBIN="$H/sbin" VERITMO_TURN_SYS="$H/turnsys" VERITMO_TURN_PROC="$H/turnproc" VERITMO_TURN_DEV="$H/dev" VERITMO_TURN_PVE_LXC="$H/pvelxc" VERITMO_TURN_WAIT=1
    export VERITMO_LXC_LOG="$H/veritmo-lxc.log" VERITMO_WORKDIR="$H/work" VERITMO_NVIDIA_URL=http://nvidia.test
    local t
    for t in awk sed tar gzip od ls readlink basename tr sort head tail cut wc date cp rm mkdir cat chmod; do ln -sf "$(PATH="$T_REAL_PATH" command -v "$t")" "$T_BIN/$t" 2>/dev/null || true; done
    rm -f "$T_BIN/id" "$T_BIN/stat"
    stub id 'echo 0'
    # The script is for Proxmox, which has GNU stat; elsewhere (BSD) the calls it makes are answered here. The device files of the fake host are plain
    # files, so their major number is made up here whatever the stat: the real one, GNU or BSD, would say 0.
    stub stat 'real=/usr/bin/stat
case "$*" in *mnt/pve/dead*) exec sleep 20 ;; esac
if [[ "$1 $2" == "-c %t" ]]; then case "$3" in *nvidia-uvm*) echo 1fe ;; *nvidia*) echo c3 ;; *) echo 0 ;; esac; exit 0; fi
if "$real" --version >/dev/null 2>&1; then exec "$real" "$@"; fi
case "$1 $2" in
  "-f -c") echo ext4 ;;
  "-c %u") exec "$real" -f %u "$3" ;;
  "-c %g") exec "$real" -f %g "$3" ;;
  "-c %a") exec "$real" -f %Lp "$3" ;;
esac'
    stub lspci "ONE='${ONE_NVIDIA:-}'"$'\n''cat <<EOT
0000:00:02.0 VGA compatible controller [0300]: Intel Corporation Arrow Lake-S [Intel Graphics] [8086:7d67] (rev 06)
0000:02:00.0 VGA compatible controller [0300]: NVIDIA Corporation AD104 [GeForce RTX 4070] [10de:2786] (rev a1)
EOT
[[ -n "$ONE" ]] || cat <<EOT
0000:81:00.0 VGA compatible controller [0300]: NVIDIA Corporation GB206 [GeForce RTX 5060 Ti] [10de:2d04] (rev a1)
0000:81:00.1 Audio device [0403]: NVIDIA Corporation GB206 High Definition Audio Controller [10de:22eb] (rev a1)
EOT'
    stub curl "NO_SUPPORT='${NO_SUPPORT:-}'; PKG_FAIL='${PKG_FAIL:-}'"$'\n''echo "curl $*" >>"$CALLS"
out=""; url=""; head=0
while [[ $# -gt 0 ]]; do case "$1" in -o) out="$2"; shift ;; -*I*) head=1 ;; http*) url="$1" ;; esac; shift; done
case "$url" in
  http://nvidia.test/) printf "<a href='570.1/'>570.1/</a>\n<a href='580.82.07/'>580.82.07/</a>\n<a href=\"580.126.09/\">\n<a href='590.5/'>590.5/</a>\n" ;;
  */README/supportedchips.html) if [[ -n "${NO_SUPPORT:-}" ]]; then printf "<tr id=\"devid2786\">\n"; else printf "<tr id=\"devid2786\">\n<tr id=\"devid2D04\">\n<h2>legacy GPUs that are no longer supported</h2>\n<tr id=\"devid1234\">\n"; fi ;;
  *linux-x64.tar.gz*) [[ -z "$PKG_FAIL" ]] || exit 28; if [[ -n "$out" ]]; then echo data >"$out"; else echo data; fi ;;
  */releases/latest) echo "https://github.test/releases/tag/v0.8.0" ;;
  *.run) [[ "$head" == 1 ]] && exit 0
         [[ -n "$out" ]] && { mkdir -p "$(dirname "$out")"; printf "#!/bin/sh\necho \"run \$*\" >>\"\$CALLS\"\nif [ \"\$1\" = --silent ]; then mkdir -p \"\$H/module/nvidia\"; echo 580.126.09 >\"\$H/module/nvidia/version\"; mkdir -p \"\$H/proc/0000:81:00.0\" \"\$H/dev\"; printf \"Device Minor: 0\\n\" >\"\$H/proc/0000:81:00.0/information\"; for n in nvidia0 nvidiactl nvidia-uvm nvidia-uvm-tools; do : >\"\$H/dev/\$n\"; done; fi\nwhile [ \$# -gt 0 ]; do if [ \"\$1\" = --target ]; then mkdir -p \"\$2\"; echo x >\"\$2/nvidia-installer\"; fi; shift; done\n" >"$out"; } ;;
  *) [[ -n "$out" ]] && echo data >"$out" ;;
esac
exit 0'
    stub pvesh 'echo 201'
    stub pvesm 'case "$1" in set) echo "pvesm $*" >>"$CALLS" ;; *) printf "Name Type Status\nlocal-lvm lvmthin active\nlocal dir active\n" ;; esac'
    stub pveam 'echo "pveam $*" >>"$CALLS"; case "$1" in list) echo "local:vztmpl/ubuntu-24.04-standard_24.04-2_amd64.tar.zst 120MB";; esac'
    stub chown 'echo "chown $*" >>"$CALLS"'
    stub setpriv 'echo "setpriv $*" >>"$CALLS"; while [[ "$1" == --* ]]; do shift; done
[[ -z "${NAS_DENIES:-}" || "$*" != *"$NAS_DENIES"* ]] || exit 1
exec "$@"'
    stub df "case \"\$*\" in *dead*) exec sleep 20 ;; esac; exec $(PATH="$T_REAL_PATH" command -v df) \"\$@\""
    for t in modprobe nvidia-modprobe update-initramfs apt-get mkfs.ext4 mount systemctl lvcreate; do stub "$t" "echo \"$t \$*\" >>\"\$CALLS\""; done
    stub mount 'echo "mount $*" >>"$CALLS"; echo "fake:/export $1 nfs4 rw 0 0" >>"$H/mounts"'
    stub gcc 'true'; stub make 'true'; stub dkms 'true'; stub dpkg 'exit 0'
    if [[ -n "${POOL:-}" ]]; then stub lvs 'printf "  pve data twi-aotz-- 800.00 20.00\n  pve root -wi-ao---- 90.00 \n"'; fi
    # the programs inside a container: every one starts with what the Ubuntu template carries (apt, tar, coreutils... and NO curl, NO ssh server) and a program
    # appears when apt installs its package (NO_APT=1: apt installs nothing); a command that uses one that is not there fails as in the real thing
    cat >"$T_DIR/ctsim.sh" <<'EOSIM'
ctsim() { # container, the command line it runs
    local cid="$1" cmd="$2" has w scan
    has="$H/pvelxc/$cid.has"
    if [[ "$cmd" == *"apt-get"*" install "* ]]; then
        [[ -n "${NO_APT:-}" ]] && return 0
        for w in $cmd; do case "$w" in -*|*[/\>\$\"\;\&\|\\\(\)]*) ;; *) echo "$w" >>"$has" ;; esac; done
        return 0
    fi
    # CT_NO_CARD=1: nvidia-smi inside does not list the card; SRV_DOWN_AFTER=1: Veritmo does not answer once the container has been stopped
    if [[ "$cmd" == *"nvidia-smi -L 2>/dev/null"* && -n "${CT_NO_CARD:-}" ]]; then return 1; fi
    if [[ "$cmd" == *"--max-time 2 http"* && -n "${SRV_DOWN_AFTER:-}" && -e "$H/pvelxc/$cid.stopped_once" ]]; then return 1; fi
    scan="${cmd//curl is not installed in the container/}"; scan="${scan//command -v curl/}"
    if grep -Eq "(^|[^A-Za-z0-9_./-])curl( |\$)" <<<"$scan" && ! grep -qx curl "$has" 2>/dev/null; then echo "bash: line 1: curl: command not found" >&2; return 127; fi
    if [[ "$cmd" == *"command -v curl"* ]] && ! grep -qx curl "$has" 2>/dev/null; then echo "curl is not installed in the container" >&2; return 127; fi
    if [[ "$cmd" == *"systemctl enable ssh"* ]] && ! grep -qx openssh-server "$has" 2>/dev/null; then echo "Failed to enable unit: Unit file ssh.service does not exist." >&2; return 1; fi
    return 0
}
EOSIM
    stub pct 'echo "pct $*" >>"$CALLS"
case "$1" in
  status) [[ "$2" == 999 || "$2" == 150 || -e "$H/pvelxc/$2.running" ]] && { echo "status: running"; exit 0; }
          [[ -e "$H/pvelxc/$2.made" ]] && { echo "status: stopped"; exit 0; }; exit 2 ;;
  start) : >"$H/pvelxc/$2.running" ;;
  stop|shutdown) rm -f "$H/pvelxc/$2.running"; : >"$H/pvelxc/$2.stopped_once" ;;
  list) echo "VMID Status Lock Name"; for f in "$H"/pvelxc/*.made; do [[ -e "$f" ]] || continue; id="$(basename "$f" .made)"; echo "$id running veritmo"; done ;;
  config) [[ -e "$H/pvelxc/$2.tags" ]] && cat "$H/pvelxc/$2.tags"; exit 0 ;;
  destroy) rm -f "$H/pvelxc/$2.made" "$H/pvelxc/$2.running" "$H/pvelxc/$2.tags" ;;
  create) : >"$H/pvelxc/$2.made" ;;
  set) conf="$H/pvelxc/$2.conf"
       case "$3" in
         --tags) echo "tags: $4" >"$H/pvelxc/$2.tags"; exit 0 ;;
         --delete) [[ "$4" == tags ]] && { rm -f "$H/pvelxc/$2.tags"; exit 0; } ;;&
         -dev*) if grep -qs "^\[" "$conf"; then sed -i "0,/^\[/s||${3#-}: $4\n[|" "$conf"; else echo "${3#-}: $4" >>"$conf"; fi ;; # in the main section, as pct does
         --delete) [[ -f "$conf" ]] || exit 0; grep -v "^$4:" "$conf" >"$conf.new"; cat "$conf.new" >"$conf"; rm -f "$conf.new" ;;
         --hookscript|--onboot) shift 2; while [[ $# -ge 2 ]]; do k="${1#--}"; { grep -v "^$k:" "$conf" 2>/dev/null; echo "$k: $2"; } >"$conf.new"; cat "$conf.new" >"$conf"; rm -f "$conf.new"; shift 2; done ;;
       esac ;;
  exec) cid="$2"; shift 2; [[ "$1" == -- ]] && shift
        [[ -z "${PCT_FAIL:-}" || "$*" != *"$PCT_FAIL"* ]] || { echo "cut: $PCT_FAIL" >&2; exit 1; }
        . "$H/../ctsim.sh"; ctsim "$cid" "$*" || exit $?
        case "$*" in
          *"nvidia-smi -L >/dev/null"*) [[ -n "${CT_HAS_DRIVER:-}" || -e "$H/pvelxc/$cid.userland" ]] || exit 1 ;;
          *nvidia-installer*) : >"$H/pvelxc/$cid.userland" ;;
          *"service install"*) printf "Service: /etc/systemd/system/veritmo.service\nAccess token: abc123def4567890\n  (made now)\n" ;;
          "hostname -I") echo "192.168.1.77 " ;;
        esac ;;
esac
exit 0'
    # the machines: stopped unless $H/qemu/ID.running is there; `set` writes its lines in the machine's own file, as qm does
    stub qm 'echo "qm $*" >>"$CALLS"
conf="$H/qemu/$2.conf"
case "$1" in
  status) [[ -e "$H/qemu/$2.running" ]] && echo "status: running" || echo "status: stopped" ;;
  set) shift 2
       while [[ $# -ge 1 ]]; do
         case "$1" in
           --delete) { grep -v "^$2:" "$conf" 2>/dev/null; true; } >"$conf.new"; cat "$conf.new" >"$conf"; rm -f "$conf.new"; shift 2 ;;
           --hookscript|--onboot) k="${1#--}"; { grep -v "^$k:" "$conf" 2>/dev/null; echo "$k: $2"; } >"$conf.new"; cat "$conf.new" >"$conf"; rm -f "$conf.new"; shift 2 ;;
           *) shift ;;
         esac
       done ;;
esac
exit 0'
    mkdir -p "$T_DIR/share/models" "$T_DIR/share/media"
}
host() { bash "$SCRIPT" "$@" 2>&1; }

# --- the dry runs ---------------------------------------------------------------------------------------------------------------------------------------------
fake_host
out="$(host --dry-run --id 200 --storage local-lvm)"; st=$?
assert_status "no card asked, dry run" 0 "$st"
golden proxmox-cpu.txt "$out"
assert_contains "the 4070 is the virtual machine's" "$out" "0000:02:00.0  GeForce RTX 4070 — belongs to virtual machine 100: left alone"
assert_contains "the 5060 Ti is free" "$out" "0000:81:00.0  GeForce RTX 5060 Ti — free: nobody uses it"
assert_contains "it does not install a host driver on its own" "$out" "--install-host-driver"
assert_contains "so the container goes with no card" "$out" "the container goes with no card"
assert_not_contains "no device lines" "$out" "lxc.mount.entry"

out="$(host --dry-run --id 200 --storage local-lvm --install-host-driver --share-models /tank/models --share-media /tank/media:/mnt/made --features all)"; st=$?
assert_status "the host driver and shared folders, dry run" 0 "$st"
golden proxmox-user-host.txt "$out"
assert_contains "it picks a version that supports the card (10de:2d04) in the branch the kernel needs" "$out" "NVIDIA driver 580.126.09 on the host"
assert_contains "open modules and DKMS, so it survives a kernel upgrade" "$out" "--dkms --kernel-module-type=open"
assert_contains "nouveau and the new nova_core are kept off" "$out" "blacklist nova_core"
assert_contains "vfio claims the reserved cards before nvidia" "$out" "softdep nvidia pre: vfio-pci"
assert_contains "the container gets the card by its device number" "$out" "lxc.mount.entry: $H/dev/nvidia<minor>"
assert_contains "the userland is unpacked on the host and pushed" "$out" "--extract-only"
assert_contains "the models mount" "$out" "pct set 200 -mp0 /tank/models,mp=/mnt/veritmo-models,backup=0"
assert_contains "the media mount at the place asked for" "$out" "pct set 200 -mp1 /tank/media,mp=/mnt/made,backup=0"

out="$(host --dry-run --id 201 --storage tank --ip 192.168.1.50/24 --gw 192.168.1.1 --vlan 20 --dns 192.168.1.1 --privileged --gpu none \
    --archive-url https://mirror.example.org/veritmo-0.2.0-linux-x64.tar.gz --release v0.2.0 --disk 24 --cores 8 --memory 16384)"; st=$?
assert_status "static network, privileged, a mirror" 0 "$st"
golden proxmox-static.txt "$out"
assert_contains "a fixed address with its gateway and tag" "$out" "ip=192.168.1.50/24,gw=192.168.1.1,tag=20"
assert_contains "privileged" "$out" "--unprivileged 0"
assert_not_contains "no card asked, no cards listed" "$out" "graphics cards of"

out="$(VERITMO_LANG=es host --dry-run --id 200 --storage local-lvm)"
assert_contains "in Spanish when the system is" "$out" "es de la máquina virtual 100: no se toca"

# --- the cards: what it will not do ---------------------------------------------------------------------------------------------------------------------------
fake_host
out="$(host --dry-run --id 5 --gpu nvidia --gpu-device 0000:02:00.0)"; st=$?
assert_status "the card of a virtual machine, asked for by name" 1 "$st"
assert_contains "it will not touch it" "$out" "a virtual machine has it (I leave it alone)"

fake_host
rm -f "$H/sys/0000:81:00.0/driver"; ln -s "$H/drivers/vfio-pci" "$H/sys/0000:81:00.0/driver"   # now both are reserved
out="$(host --dry-run --id 5 --gpu nvidia)"; st=$?
assert_status "no free card, nvidia asked for" 1 "$st"
assert_contains "it says there is none free" "$out" "no free NVIDIA card"
out="$(host --dry-run --id 5)"; st=$?
assert_status "no free card, nothing asked" 0 "$st"
assert_contains "the container goes with no card" "$out" "none is free: the container goes with no card"

SECURE_BOOT=1 fake_host
out="$(host --dry-run --id 5 --gpu nvidia --install-host-driver)"; st=$?
assert_status "Secure Boot on, a card asked for" 1 "$st"
assert_contains "it explains what Secure Boot is doing here" "$out" "the NVIDIA driver cannot be loaded: the kernel only loads signed modules"
assert_contains "it says how to turn it off, step by step" "$out" "Find \"Secure Boot\" (under Security or Boot) and set it to Disabled"
assert_contains "and how to check it afterwards" "$out" "mokutil --sb-state"
assert_contains "that it is the physical machine's firmware, not a virtual machine's BIOS" "$out" "not the \"BIOS\" option that Proxmox shows for each virtual machine"
assert_contains "that rebooting stops what is running" "$out" "rebooting stops every virtual machine and container that is running"
assert_contains "the other way, with where to read about it" "$out" "https://wiki.debian.org/SecureBoot"
assert_contains "and the way to go on without the card" "$out" "--gpu none"
assert_contains "and that nothing was changed" "$out" "nothing was changed"
out="$(host --dry-run --id 5 --install-host-driver)"; st=$?
assert_status "Secure Boot on, nothing asked" 0 "$st"
assert_contains "the guide is shown here too" "$out" "mokutil --sb-state"
assert_contains "it goes on with no card" "$out" "the driver cannot be installed; the container goes with no card"
out="$(VERITMO_LANG=es host --dry-run --id 5 --install-host-driver)"
assert_contains "the guide in Spanish" "$out" "Busca «Secure Boot» (en Security o en Boot) y ponlo en Disabled"
# a real run without the card because of it: the end says the card is missing and how to add it
out="$(host --yes --id 210 --storage local-lvm --install-host-driver)"; st=$?
assert_status "Secure Boot on, a real run without the card" 0 "$st"
assert_contains "the end says the card is not there" "$out" "The card GeForce RTX 5060 Ti is NOT in the container (Secure Boot was on)"
assert_contains "and how to add it" "$out" "turn Secure Boot off and run the script again with --install-host-driver"
assert_eq "the driver was not installed" "0" "$(count '^run --silent')"
assert_eq "no device lines in the container" "0" "$(grep -c 'nvidia' "$H/pvelxc/210.conf" 2>/dev/null || echo 0)"

NO_SUPPORT=1 fake_host
out="$(host --dry-run --id 5 --install-host-driver)"; st=$?
assert_status "no driver of the branch supports the card" 1 "$st"
assert_contains "it installs nothing and says which card" "$out" "supports your card (GeForce RTX 5060 Ti, 10de:2d04)"

# --- the host already has a driver: the card goes in by its device number ---------------------------------------------------------------------------------------
HOST_DRIVER=1 fake_host
out="$(host --yes --id 201 --storage local-lvm --release v0.2.0)"; st=$?
assert_status "a host with its driver, a real run" 0 "$st"
assert_contains "it says the host has it" "$out" "the host already has NVIDIA driver 580.126.09"
conf="$(cat "$H/pvelxc/201.conf" 2>/dev/null)"
assert_contains "the card by its device number (1), not by index" "$conf" "lxc.mount.entry: $H/dev/nvidia1 dev/nvidia1 none bind,optional,create=file"
assert_not_contains "and not the other number" "$conf" "dev/nvidia0 "
assert_contains "the control nodes" "$conf" "dev/nvidiactl"
assert_contains "the device group is allowed" "$conf" "lxc.cgroup2.devices.allow: c 195:* rwm"
assert_contains "and the one of the compute device" "$conf" "lxc.cgroup2.devices.allow: c 510:* rwm"
assert_eq "the numbers are written down by name" "nvidia-frontend 195"$'\n'"nvidia-uvm 510" "$(cat "$H/etc/veritmo-lxc/201.majors")"
assert_contains "a unit of the host renews them before the containers start" "$(cat "$H/etc/systemd/system/veritmo-lxc-majors.service")" "Before=pve-guests.service"
assert_contains "it is enabled" "$(cat "$CALLS")" "systemctl enable veritmo-lxc-majors.service"
# nvidia-uvm gets another number at the next boot: the helper fixes the settings of the container, the record, and nothing else
printf 'lxc.cgroup2.devices.allow: c 226:* rwm\n' >>"$H/pvelxc/201.conf"
printf "Character devices:\n  1 mem\n195 nvidia-frontend\n511 nvidia-uvm\n\nBlock devices:\n510 blkext\n" >"$H/proc_devices"
bash "$H/sbin/veritmo-majors" "$H/etc/veritmo-lxc" "$H/pvelxc" "$H/proc_devices"
conf="$(cat "$H/pvelxc/201.conf")"
assert_contains "the new number is allowed" "$conf" "lxc.cgroup2.devices.allow: c 511:* rwm"
assert_not_contains "and the old one is not (a block device took it)" "$conf" "c 510:*"
assert_contains "the other lines stay" "$conf" "lxc.cgroup2.devices.allow: c 226:* rwm"
assert_contains "the record has the new number" "$(cat "$H/etc/veritmo-lxc/201.majors")" "nvidia-uvm 511"
assert_contains "and so does the list of cards" "$(cat "$H/etc/veritmo-lxc/201.cards")" "major 511"
before="$(cat "$H/pvelxc/201.conf")"; bash "$H/sbin/veritmo-majors" "$H/etc/veritmo-lxc" "$H/pvelxc" "$H/proc_devices"
assert_eq "a second run changes nothing" "$before" "$(cat "$H/pvelxc/201.conf")"
printf "Character devices:\n  1 mem\n195 nvidia-frontend\n\nBlock devices:\n259 blkext\n" >"$H/proc_devices"
bash "$H/sbin/veritmo-majors" "$H/etc/veritmo-lxc" "$H/pvelxc" "$H/proc_devices"
assert_eq "with nvidia-uvm not loaded it leaves what there is" "$before" "$(cat "$H/pvelxc/201.conf")"
calls="$(cat "$CALLS")"
assert_eq "the host driver was not installed again" "0" "$(count '^run --silent')"
assert_contains "the userland of that very version is unpacked" "$calls" "run --extract-only --target $H/work/extracted-580.126.09"
assert_contains "and copied into the container" "$calls" "pct push 201"
assert_contains "the log keeps what was done" "$(cat "$VERITMO_LXC_LOG")" "run: pct create 201"

# --- installing the driver on the host, for real -----------------------------------------------------------------------------------------------------------------
fake_host
out="$(host --yes --id 202 --storage local-lvm --install-host-driver --release v0.2.0)"; st=$?
assert_status "install the host driver, a real run" 0 "$st"
calls="$(cat "$CALLS")"
assert_contains "the installer ran with open modules and DKMS" "$calls" "run --silent --dkms --kernel-module-type=open --no-opengl-files"
assert_contains "the initramfs was rebuilt" "$calls" "update-initramfs -u -k all"
assert_contains "the module was loaded without a reboot" "$calls" "modprobe nvidia"
assert_contains "nouveau is blocked in a file of its own" "$(cat "$H/etc/modprobe.d/veritmo-nvidia.conf")" "blacklist nouveau"
assert_contains "and the log says it" "$(cat "$VERITMO_LXC_LOG")" "wrote $H/etc/modprobe.d/veritmo-nvidia.conf"
assert_not_contains "the 4070 was never touched" "$calls" "02:00"
# a file that was there is copied first
fake_host; mkdir -p "$H/etc/modprobe.d"; echo "mine" >"$H/etc/modprobe.d/veritmo-nvidia.conf"
host --yes --id 203 --storage local-lvm --install-host-driver --release v0.2.0 >/dev/null
assert_eq "a copy of the file that was there" "1" "$(ls "$H/etc/modprobe.d" | grep -c 'veritmo-bak')"

# apt of another Debian: stop before installing tools that would mix two
MISMATCH=1 fake_host
for t in gcc make dkms; do rm -f "$T_BIN/$t"; done
stub dpkg 'exit 1'
out="$(host --yes --id 204 --storage local-lvm --install-host-driver --release v0.2.0)"; st=$?
assert_status "apt sources of another Debian" 1 "$st"
assert_contains "it says so before installing tools" "$out" "name another Debian"
assert_contains "and how to find the lines to fix" "$out" "grep -rn -E 'bullseye|bookworm|trixie' /etc/apt/"
assert_contains "and that nothing was changed" "$out" "Nothing was changed"
assert_eq "and installed nothing" "0" "$(count '^apt-get')"

# --- several cards --------------------------------------------------------------------------------------------------------------------------------------------
TWO_FREE=1 fake_host
out="$(host --dry-run --id 5 --install-host-driver)"; st=$?
assert_status "two free cards, dry run" 0 "$st"
assert_contains "the 4070 is offered" "$out" "it will use: 0000:02:00.0 GeForce RTX 4070"
assert_contains "and the 5060 Ti" "$out" "it will use: 0000:81:00.0 GeForce RTX 5060 Ti"
assert_contains "both in the plan" "$out" "  - give it the card GeForce RTX 4070"$'\n'"  - give it the card GeForce RTX 5060 Ti"
assert_not_contains "with no steps to free anything" "$out" "To free it"
assert_eq "one driver for both" "1" "$(grep -c '^+ sh .*--silent' <<<"$out")"

TWO_FREE=1 HOST_DRIVER=1 fake_host
out="$(host --yes --id 250 --storage local-lvm --release v0.2.0)"; st=$?
assert_status "two free cards, a real run" 0 "$st"
assert_contains "the memory of each card" "$out" "GeForce RTX 4070 — used by the host's NVIDIA driver: available · 12 GB"
conf="$(cat "$H/pvelxc/250.conf")"
assert_contains "the first card by its number" "$conf" "dev/nvidia0 none"
assert_contains "the second by its own" "$conf" "dev/nvidia1 none"
assert_eq "the control node once" "1" "$(grep -c 'dev/nvidiactl ' <<<"$conf")"
assert_eq "what was given is written down, by address" "nvidia 0000:02:00.0"$'\n'"nvidia 0000:81:00.0" "$(grep '^nvidia' "$H/etc/veritmo-lxc/250.cards")"

TWO_FREE=1 fake_host
out="$(host --dry-run --id 5 --install-host-driver --gpu-device 0000:81:00.0 --gpu-device 0000:02:00.0)"; st=$?
assert_status "--gpu-device twice" 0 "$st"
assert_contains "the first one named" "$out" "give it the card GeForce RTX 4070"
assert_contains "the second one named" "$out" "give it the card GeForce RTX 5060 Ti"
fake_host
out="$(host --dry-run --id 5 --gpu-device 0000:81:00.0 --gpu-device 0000:02:00.0)"; st=$?
assert_status "one of the two named is a virtual machine's" 1 "$st"
assert_not_contains "and nothing is planned" "$out" "pct create"
out="$(host --dry-run --id 5 --gpu all --gpu-device 0000:81:00.0)"; assert_status "--gpu all with a device" 2 "$?"

# --- the card of a virtual machine: shown, explained, never taken -----------------------------------------------------------------------------------------------
fake_host
printf 'name: win11\nhostpci0: 0000:02:00.0;0000:02:00.1,pcie=1,x-vga=1\n' >"$H/qemu/100.conf"
before="$(cat "$H/qemu/100.conf")"
out="$(host --yes --id 251 --storage local-lvm --gpu all --install-host-driver --release v0.2.0)"; st=$?
assert_status "a host with one card of a VM, --gpu all" 0 "$st"
assert_contains "which machine has it" "$out" "virtual machine 100 (win11) has it"
assert_contains "what that machine loses" "$out" "that machine is left without it"
assert_contains "how to shut it down" "$out" "qm shutdown 100"
assert_contains "how to take it out" "$out" "qm set 100 --delete hostpci0"
assert_contains "the menu of ProxMenux" "$out" "Hardware: GPUs and Coral-TPU > Switch GPU Mode (VM <-> LXC)"
assert_contains "what to remove by hand" "$out" "remove 10de:2786"
assert_contains "the reboot" "$out" "Reboot Proxmox"
assert_eq "the VM's config is not touched" "$before" "$(cat "$H/qemu/100.conf")"
assert_eq "no qm command is run" "0" "$(count '^qm ')"
assert_not_contains "its address is in nothing that was run" "$(cat "$CALLS")" "02:00"

fake_host
mkdir -p "$H/etc/pve/mapping"
printf 'gamer\n\tmap id=10de:2786,iommugroup=14,node=pve,path=0000:02:00.0,subsystem-id=10de:0000\n' >"$H/etc/pve/mapping/pci.cfg"
echo "hostpci0: mapping=gamer,pcie=1" >"$H/qemu/100.conf"; rm -f "$H/sys/0000:02:00.0/driver"
out="$(host --dry-run --id 5 --gpu all)"; st=$?
assert_status "a card given by a resource mapping" 0 "$st"
assert_contains "is the virtual machine's too" "$out" "GeForce RTX 4070 — belongs to virtual machine 100: left alone"
assert_not_contains "and is not used" "$out" "it will use: 0000:02:00.0"

fake_host
printf 'name: win11\nmemory: 8192\n\n[before-driver]\nhostpci0: 0000:02:00,pcie=1\n' >"$H/qemu/100.conf"; rm -f "$H/sys/0000:02:00.0/driver"
out="$(host --dry-run --id 5 --gpu all)"; st=$?
assert_status "a card only an old snapshot names" 0 "$st"
assert_contains "is free again" "$out" "GeForce RTX 4070 — free: nobody uses it"

# --- the integrated card ----------------------------------------------------------------------------------------------------------------------------------------
IGPU=1 HOST_DRIVER=1 fake_host
out="$(host --yes --id 252 --storage local-lvm --release v0.2.0)"; st=$?
assert_status "an integrated card and a free NVIDIA one" 0 "$st"
assert_contains "it is shown as free" "$out" "Intel Graphics — free: Proxmox goes on using it for its screen and the container shares it"
assert_eq "and not given when there is an NVIDIA card" "0" "$(count 'pct set 252 -dev')"

IGPU=1 HOST_DRIVER=1 fake_host
out="$(host --yes --id 253 --storage local-lvm --gpu all --release v0.2.0)"; st=$?
assert_status "all the free cards, the integrated one too" 0 "$st"
gid="$(stat -c %g "$H/dev/dri/renderD128")"
assert_contains "through /dev/dri with the host's group" "$(cat "$CALLS")" "pct set 253 -dev0 $H/dev/dri/renderD128,gid=$gid"
assert_contains "the NVIDIA one by its device files" "$(cat "$H/pvelxc/253.conf")" "dev/nvidia1 none"
assert_contains "Vulkan inside" "$(cat "$CALLS")" "libvulkan1 mesa-vulkan-drivers"
assert_contains "with its warning" "$out" "it is slow for this"
assert_contains "and which one the engines use" "$out" "the engines use the NVIDIA one: the integrated card reaches the container but does no work"
assert_eq "the host keeps its driver" "i915" "$(basename "$(readlink "$H/sys/0000:00:02.0/driver")")"
assert_eq "nothing was blocked or unbound" "0" "$(count '^modprobe')"

IGPU=1 fake_host
rm -f "$H/sys/0000:81:00.0/driver"; ln -s "$H/drivers/vfio-pci" "$H/sys/0000:81:00.0/driver"
out="$(host --dry-run --id 5)"; st=$?
assert_status "no NVIDIA free, with an integrated card" 0 "$st"
assert_contains "it says the integrated one can be asked for" "$out" "the integrated one can be given with --gpu all"
assert_not_contains "and does not give it on its own" "$out" "-dev0"

IGPU=1 fake_host
stub lspci 'echo "0000:00:02.0 VGA compatible controller [0300]: Intel Corporation Arrow Lake-S [Intel Graphics] [8086:7d67] (rev 06)"'
out="$(host --dry-run --id 5)"; st=$?
assert_status "a machine with only the integrated card" 0 "$st"
assert_contains "it is given by default" "$out" "pct set 5 -dev0 $H/dev/dri/renderD128"
assert_not_contains "no NVIDIA userland" "$out" "--extract-only"

# --- the cards of a container that exists -----------------------------------------------------------------------------------------------------------------------
HOST_DRIVER=1 IGPU=1 fake_host
host --yes --id 254 --storage local-lvm --release v0.2.0 >/dev/null
assert_contains "made with the 5060 Ti only" "$(cat "$H/pvelxc/254.conf")" "dev/nvidia1 none"
printf '[before-update]\ncores: 4\n' >>"$H/pvelxc/254.conf"
# the 4070 is freed and the machine rebooted: the numbers of the cards change
rm -f "$H/qemu/100.conf" "$H/sys/0000:02:00.0/driver"; ln -s "$H/drivers/nvidia" "$H/sys/0000:02:00.0/driver"
mkdir -p "$H/proc/0000:02:00.0"; printf 'Device Minor: 0\n' >"$H/proc/0000:02:00.0/information"; printf 'Device Minor: 1\n' >"$H/proc/0000:81:00.0/information"
printf 'Device Minor: 2\n' >"$H/proc/0000:81:00.0/information"; : >"$H/dev/nvidia2"
out="$(host --update-gpu --id 254)"; st=$?
assert_status "update-gpu after the numbers changed" 0 "$st"
conf="$(cat "$H/pvelxc/254.conf")"
assert_contains "the same card, by its new number" "$conf" "dev/nvidia2 none"
assert_not_contains "the old number is gone" "$conf" "dev/nvidia1 none"
assert_not_contains "and no other card came in unasked" "$conf" "dev/nvidia0 none"
assert_eq "the lines are before the snapshot" "[before-update]"$'\n'"cores: 4" "$(tail -n 2 <<<"$conf")"
assert_eq "once each" "1" "$(grep -c 'dev/nvidiactl ' <<<"$conf")"

: >"$CALLS"
out="$(host --update-gpu --id 254 --gpu all)"; st=$?
assert_status "update-gpu with every card" 0 "$st"
conf="$(cat "$H/pvelxc/254.conf")"
assert_contains "now with the 4070" "$conf" "dev/nvidia0 none"
assert_contains "and the 5060 Ti" "$conf" "dev/nvidia2 none"
assert_contains "and the integrated one" "$conf" "dev0: $H/dev/dri/renderD128"
assert_contains "Vulkan inside" "$(cat "$CALLS")" "mesa-vulkan-drivers"
assert_contains "the userland again" "$(cat "$CALLS")" "run --extract-only"
assert_contains "and a restart" "$(cat "$CALLS")" "pct reboot 254"

# one of them goes back to a virtual machine: it is taken out of the container, and left as it is
echo "hostpci0: 0000:02:00,pcie=1" >"$H/qemu/100.conf"; rm -f "$H/sys/0000:02:00.0/driver"; ln -s "$H/drivers/vfio-pci" "$H/sys/0000:02:00.0/driver"
: >"$CALLS"
out="$(host --update-gpu --id 254)"; st=$?
assert_status "update-gpu after a card went to a VM" 0 "$st"
assert_contains "it says so" "$out" "GeForce RTX 4070 cannot be used any more"
conf="$(cat "$H/pvelxc/254.conf")"
assert_not_contains "its device is gone from the container" "$conf" "dev/nvidia0 none"
assert_contains "the other stays" "$conf" "dev/nvidia2 none"
assert_eq "the integrated one once" "1" "$(grep -c 'renderD128' <<<"$conf")"

# --- the folders ----------------------------------------------------------------------------------------------------------------------------------------------
fake_host
out="$(host --yes --id 205 --share-models "$T_DIR/share/not-mounted" --gpu none)"; st=$?
assert_status "a folder that is not mounted" 1 "$st"
assert_contains "it says it is not there" "$out" "is not a folder on this host"
assert_eq "and made nothing" "0" "$(count '^pct create')"

fake_host; chmod 755 "$T_DIR/share/models"
out="$(host --yes --id 206 --share-models "$T_DIR/share/models" --gpu none)"; st=$?
assert_status "a folder owned by someone else" 1 "$st"
assert_contains "the chown that fixes it" "$out" "chown 100000:100000 $T_DIR/share/models"
assert_contains "and that nothing was changed" "$out" "Nothing was changed"
assert_eq "no ownership was changed on its own" "0" "$(count '^chown')"
out="$(host --yes --id 206 --share-models "$T_DIR/share/models" --gpu none --fix-permissions)"; st=$?
assert_status "with --fix-permissions" 0 "$st"
assert_contains "the folder itself, never -R" "$(cat "$CALLS")" "chown 100000:100000 $T_DIR/share/models"
assert_eq "no recursive chown" "0" "$(count '^chown -R')"

fake_host; chmod 777 "$T_DIR/share/models"
host --yes --id 207 --share-models "$T_DIR/share/models" --gpu none >/dev/null; st=$?
assert_status "a folder everybody can write" 0 "$st"
fake_host; chmod 755 "$T_DIR/share/models"
host --yes --id 208 --share-models "$T_DIR/share/models" --gpu none --privileged >/dev/null; st=$?
assert_status "a privileged container" 0 "$st"

# --- a volume of its own, only when asked ---------------------------------------------------------------------------------------------------------------------
POOL=1 fake_host
out="$(host --yes --id 209 --gpu none)"; st=$?
assert_status "a pool with room, no question possible" 0 "$st"
assert_contains "it says it could be offered, and how to ask" "$out" "--make-share-volume"
assert_eq "and made no volume on its own" "0" "$(count '^lvcreate')"
POOL=1 fake_host
out="$(host --dry-run --id 209 --gpu none --make-share-volume 400G)"; st=$?
assert_status "a volume asked for, dry run" 0 "$st"
assert_contains "the thin volume" "$out" "+ lvcreate -V 400G -T pve/data -n veritmo-share"
assert_contains "formatted" "$out" "mkfs.ext4 -q -m 0 -L veritmo-share /dev/pve/veritmo-share"
assert_contains "in fstab, that does not stop the boot if it fails" "$out" "defaults,nofail,discard 0 2"
assert_contains "fstrim scheduled, for the thin pool" "$out" "systemctl enable --now fstrim.timer"
assert_contains "the folders are the volume's" "$out" "pct set 209 -mp0 /mnt/veritmo/models,mp=/mnt/veritmo-models,backup=0"
POOL=1 fake_host
out="$(host --yes --id 209 --gpu none --make-share-volume 400G --share-mount "$T_DIR/mnt/veritmo")"; st=$?
assert_status "a volume asked for, a real run" 0 "$st"
assert_eq "the volume was made" "1" "$(count '^lvcreate -V 400G')"
assert_eq "the fstab line was added" "1" "$(grep -c 'veritmo-share' "$H/etc/fstab" 2>/dev/null || echo 0)"
POOL=1 fake_host
out="$(host --dry-run --id 209 --gpu none --make-share-volume 900G)"; st=$?
assert_status "a volume bigger than the pool" 1 "$st"
assert_contains "it does not fit" "$out" "does not fit in pve/data"

# --- options that are wrong stop it before anything --------------------------------------------------------------------------------------------------------------
fake_host
refused() { # name expected-text args...
    local name="$1" want="$2"; shift 2
    local out st; out="$(host --dry-run --id 5 --storage s "$@")"; st=$?
    assert_status "$name" 2 "$st"
    assert_contains "$name says why" "$out" "$want"
    assert_not_contains "$name made no plan" "$out" "pct create"
}
refused "a relative shared folder" "absolute paths" --share-models relative/path
refused "a comma in a path" "no commas or spaces" --share-models /a,b
refused "the same folder twice" "two different folders" --share-models /tank/x --share-media /tank/x
refused "the same place in the container" "same place in the container" --share-models /a:/m --share-media /b:/m
refused "an unknown card kind" "auto, nvidia, all or none" --gpu amd
refused "a card that is not an address" "PCI address" --gpu-device 02:00
refused "none and a device" "contradict" --gpu none --gpu-device 0000:81:00.0
refused "a fixed address with no gateway" "needs --gw" --ip 10.0.0.5/24
refused "privileged and fix-permissions" "unprivileged container" --privileged --fix-permissions
refused "a disk too small" "4 or more" --disk 2
refused "a release without the v" "like v0.2.0" --release 0.2.0
refused "a size that is not one" "like 400G" --make-share-volume 400
refused "a volume and folders" "do not mix it" --make-share-volume 400G --share-models /a
refused "an unknown option" "unknown option" --unknown
refused "an option with no value" "needs a value" --cores
out="$(bash "$SCRIPT" --dry-run --update-gpu 2>&1)"; st=$?
assert_status "update-gpu with no container" 2 "$st"
assert_contains "update-gpu with no container says why" "$out" "needs --id"
out="$(bash "$SCRIPT" --yes --id 5 --gpu none --lang xx 2>&1)"; assert_contains "a language it does not have" "$out" "--lang is es or en"

# --- the real path ----------------------------------------------------------------------------------------------------------------------------------------------
fake_host
out="$(host --yes --gpu none)"; st=$?
assert_status "a plain run" 0 "$st"
calls="$(cat "$CALLS")"
assert_contains "the id is the next free one" "$calls" "pct create 201 local:vztmpl/ubuntu-24.04-standard_24.04-2_amd64.tar.zst"
assert_contains "the storage is the first that holds containers" "$calls" "--rootfs local-lvm:16"
assert_eq "the template was there: not downloaded" "0" "$(count 'pveam download')"
assert_contains "it says where Veritmo is" "$out" "http://192.168.1.77:4666/"
assert_contains "how to manage it" "$out" "http://192.168.1.77:4666/setup/"
assert_not_contains "the address carries no key" "$out" "?t=abc123def4567890"
assert_eq "the key is shown once" "1" "$(grep -c abc123def4567890 <<<"$out" | tr -d ' ')"
assert_contains "apart, with the warning not to share it" "$out" "ACCESS KEY (do not share it"
assert_contains "and how to undo it" "$out" "pct stop 201 && pct destroy 201"
create_at="$(grep -n 'pct create' "$CALLS" | head -1 | cut -d: -f1)"; start_at="$(grep -n 'pct start' "$CALLS" | head -1 | cut -d: -f1)"
(( create_at < start_at )); assert_status "created before started" 0 "$?"

fake_host
out="$(host --id 999 --yes --gpu none)"; st=$?
assert_status "an id in use" 1 "$st"
assert_contains "it says so" "$out" "already exists"
assert_eq "and made nothing" "0" "$(count '^pct create')"

# without a terminal and without --yes it will not change anything
fake_host
out="$(host --gpu none </dev/null)"; st=$?
assert_status "no terminal, no --yes" 1 "$st"
assert_contains "it says why" "$out" "without confirmation"
assert_eq "and changed nothing" "0" "$(count '^pct create')"

# --- --update-gpu --------------------------------------------------------------------------------------------------------------------------------------------
HOST_DRIVER=1 fake_host
out="$(host --update-gpu --id 150)"; st=$?
assert_status "update-gpu" 0 "$st"
calls="$(cat "$CALLS")"
assert_contains "the userland of the host's driver" "$calls" "run --extract-only --target $H/work/extracted-580.126.09"
assert_contains "checked inside" "$calls" "does not show driver 580.126.09"
assert_contains "and the container restarted" "$calls" "pct reboot 150"
assert_eq "it creates nothing" "0" "$(count '^pct create')"
out="$(host --dry-run --update-gpu --id 150 --nvidia-driver 585.10.01)"
assert_contains "the dry run says what it would do" "$out" "+ pct reboot 150"

# --- the password, the user, the network folders and the banner -----------------------------------------------------------------------------------------------
fake_host
out="$(host --dry-run --id 200 --storage local-lvm --gpu none --user ana --mount-models nfs:nas:/volume1/veritmo --mount-media smb://nas/media)"; st=$?
assert_status "a user and two network folders, dry run" 0 "$st"
assert_contains "the user is made with sudo" "$out" "useradd -m -s /bin/bash -G sudo ana"
assert_contains "the passwords go in a file, not in a command line" "$out" "/root/.veritmo-pw --perms 600"
assert_not_contains "no password is shown" "$out" "chpasswd <<"

assert_contains "the NFS source" "$out" "nas:/volume1/veritmo"
assert_contains "the SMB folder uses a credentials file and the container's root uid" "$out" "//nas/media $T_DIR/mnt/veritmo-nas/media cifs credentials="
assert_contains "and it gives the container's root the files" "$out" "uid=100000,gid=100000"
assert_contains "the NFS folder is mounted in the container, in a folder of our own" "$out" "-mp0 $T_DIR/mnt/veritmo-nas/models/veritmo-models,mp=/mnt/veritmo-models"
assert_contains "the banner shows the app and the install page" "$out" "Install and manage"
assert_contains "the app address" "$out" "Veritmo (the app)"
out="$(host --dry-run --id 200 --storage local-lvm --mount-models ftp://x)"; st=$?
assert_status "a network folder of a kind it does not know" 2 "$st"
out="$(host --dry-run --id 200 --user root)"; st=$?
assert_status "root as the extra user" 2 "$st"

# the same with a file for the password: a real run, and the log has no password in it
fake_host; printf 's3cret-pass\n' >"$T_DIR/pw"
out="$(host --yes --id 220 --storage local-lvm --gpu none --root-password-file "$T_DIR/pw" --release v0.2.0)"; st=$?
assert_status "a run with a password file" 0 "$st"
assert_contains "the password goes with a push" "$(cat "$CALLS")" "pct push 220"
assert_not_contains "the password is not in the log" "$(cat "$VERITMO_LXC_LOG" 2>/dev/null)" "s3cret-pass"
assert_not_contains "nor on the screen" "$out" "s3cret-pass"
assert_not_contains "the access key of Veritmo is not in the log either" "$(cat "$VERITMO_LXC_LOG" 2>/dev/null)" "abc123def4567890"
assert_contains "it is printed once, apart, on the screen" "$out" "abc123def4567890"
assert_contains "the login banner" "$(cat "$CALLS")" "00-veritmo"
assert_contains "the two pages at the end" "$out" "Install and manage:"
out="$(host --yes --id 221 --storage local-lvm --gpu none --release v0.2.0)"
assert_contains "with no password given one is made and said once" "$out" "I made it; change it with passwd"
made="$(printf '%s\n' "$out" | sed -n 's|.*root / \([^ ]*\) .*|\1|p' | head -1)"
assert_not_contains "the password that was made is not in the log" "$(cat "$VERITMO_LXC_LOG" 2>/dev/null)" "${made:-<none>}"
assert_eq "and it was found on the screen to compare" "1" "$([[ -n "$made" ]] && echo 1 || echo 0)"

# the windows: a stub whiptail that answers from a queue (a line per window that asks)
fake_host
stub whiptail 'args="$*"
case "$args" in *--msgbox*) exit 0 ;; esac
line="$(head -n1 "$ANSWERS")"; sed -i.bak 1d "$ANSWERS"; rm -f "$ANSWERS.bak"
[[ "$line" == CANCEL ]] && exit 1
case "$args" in *--yesno*) [[ "$line" == Y ]]; exit ;; esac
printf "%s" "$line" >&2'
export ANSWERS="$T_DIR/answers"
printf '%s\n' quick local-lvm s3cret s3cret user ana "" static 192.168.1.60/24 192.168.1.1 N program nfs nas /volume1/vm inside >"$ANSWERS"
out="$(VERITMO_FORCE_INTERACTIVE=1 host --dry-run --id 230 --gpu none)"; st=$?
assert_status "the windows, quick mode" 0 "$st"
assert_contains "the fixed address chosen in a window" "$out" "ip=192.168.1.60/24,gw=192.168.1.1"
assert_contains "SSH turned on in a window" "$out" "openssh-server"
assert_contains "the storage chosen in a window" "$out" "rootfs local-lvm:16"
assert_contains "the user chosen in a window" "$out" "useradd -m -s /bin/bash -G sudo ana"
assert_contains "the window asked about starting with the host, and it was a no" "$out" "does not start with the host"
assert_contains "the NAS chosen in a window" "$out" "nas:/volume1/vm"
assert_contains "the media stay inside the container" "$out" "-mp0 $T_DIR/mnt/veritmo-nas/models/veritmo-models"
assert_not_contains "and only one folder is mounted" "$out" "-mp1"
printf '%s\n' quick local-lvm s3cret s3cret key "ssh-ed25519 AAAAB3Nzatest me@x" dhcp N essential inside inside >"$ANSWERS"
out="$(VERITMO_FORCE_INTERACTIVE=1 host --dry-run --id 231 --gpu none)"; st=$?
assert_status "the windows, SSH with a key" 0 "$st"
assert_contains "the key goes to root" "$out" "/root/.ssh/authorized_keys"
assert_contains "the essential package chosen in a window is installed from here" "$out" "setup --unattended --dir /opt/veritmo --features essential"
assert_not_contains "no user was made" "$out" "useradd"
assert_not_contains "root has no password login" "$out" "PermitRootLogin yes"
printf 'CANCEL\n' >"$ANSWERS"
out="$(VERITMO_FORCE_INTERACTIVE=1 host --dry-run --id 230 --storage local-lvm --gpu none)"; st=$?
assert_status "cancelling a window" 0 "$st"
assert_contains "changes nothing" "$out" "Nothing was changed."
assert_eq "and creates nothing" "0" "$(count '^pct create')"

# --- the volume of an earlier run is used again, never made twice ---------------------------------------------------------------------------------------------
# --- only the program, or the features too ----------------------------------------------------------------------------------------------------------------------
fake_host
out="$(host --yes --id 280 --storage local-lvm --gpu none --release v0.2.0 --share-models "$T_DIR/share/models" --share-media "$T_DIR/share/media" --fix-permissions)"; st=$?
assert_status "only the program, the default" 0 "$st"
calls="$(cat "$CALLS")"
assert_not_contains "nothing is installed from here" "$calls" "setup --unattended"
assert_contains "models/ of the install leads outside" "$calls" "ln -s /mnt/veritmo-models /opt/veritmo/models"
assert_contains "the service is told both folders" "$calls" "service install --dir /opt/veritmo --addr 0.0.0.0:4666 --generate-token --media-dir /mnt/veritmo-media --models-dir /mnt/veritmo-models"
assert_contains "it checks that the server answers" "$calls" "curl -s -o /dev/null --max-time 2 http://127.0.0.1:4666/"
assert_contains "it ends with the page" "$out" "The rest (choosing, accepting licences, downloading) is done on its page:"$'\n'"  Install and manage:   http://192.168.1.77:4666/setup/"$'\n'"  Veritmo (the app, once done): http://192.168.1.77:4666/"
assert_contains "and the key, apart" "$out" "      abc123def4567890"

fake_host
out="$(host --yes --id 281 --storage local-lvm --gpu none --release v0.2.0 --features essential)"; st=$?
assert_status "the features from here" 0 "$st"
assert_contains "installed with no page" "$(cat "$CALLS")" "setup --unattended --dir /opt/veritmo --features essential --lang en"
assert_contains "models inside are said" "$out" "inside the container, which needs room for them"

fake_host
sed -i 's|case "\$\*" in$|case "$*" in *"curl -s -o /dev/null"*) exit 1 ;;|' "$T_BIN/pct"
out="$(host --yes --id 282 --storage local-lvm --gpu none --release v0.2.0)"; st=$?
assert_status "a server that does not answer" 0 "$st"
assert_contains "is said, with where to look" "$out" "does not answer yet. See why: pct exec 282 -- journalctl -u veritmo"
out="$(host --dry-run --id 5 --program-only --features all)"; assert_status "--program-only and --features" 2 "$?"

# --- the folders Proxmox already has mounted ---------------------------------------------------------------------------------------------------------------------
# nas_host: a NAS with our models, an empty one, one that does not answer (df hangs on it), one Proxmox has configured and not mounted, and a disk of Proxmox
nas_host() {
    fake_host
    PVE="$T_DIR/mnt/pve"
    mkdir -p "$PVE/nas/veritmo-models" "$PVE/empty" "$PVE/dead" "$PVE/off" "$PVE/disk"
    echo x >"$PVE/nas/veritmo-models/model.gguf"; echo mine >"$PVE/nas/holidays.jpg"
    { echo "192.0.2.10:/volume1/empty $PVE/empty nfs4 rw 0 0"; echo "192.0.2.11:/export/dead $PVE/dead nfs rw 0 0"
      echo "//192.0.2.12/veritmo $PVE/nas cifs rw 0 0"; echo "/dev/sdb1 $PVE/disk ext4 rw 0 0"; } >"$H/mounts"
    mkdir -p "$H/etc/pve"
    printf 'dir: local\n\tpath /var/lib/vz\n\nnfs: off\n\texport /volume1/off\n\tpath %s\n\tserver 192.0.2.13\n' "$PVE/off" >"$H/etc/pve/storage.cfg"
}
nas_host
start=$SECONDS
out="$(host --dry-run --id 5 --gpu none)"; st=$?
assert_status "network folders, dry run" 0 "$st"
(( SECONDS - start < 15 )); assert_status "a NAS that does not answer does not hang it" 0 "$?"
assert_contains "server and path of each" "$out" "server 192.0.2.10, path /volume1/empty (NFS)"
assert_contains "the one with our models says so" "$out" "server 192.0.2.12, path /veritmo (SMB)"
assert_contains "our models" "$out" "our models are already there"
assert_contains "the one that hangs" "$out" "$PVE/dead — server 192.0.2.11, path /export/dead (NFS) · does not answer"
assert_contains "the one of Proxmox that is not mounted" "$out" "$PVE/off — server 192.0.2.13, path /volume1/off (NFS) · not mounted"
list="$(grep ' — server ' <<<"$out")"
assert_contains "the one with our models goes first" "$(head -n 1 <<<"$list")" "$PVE/nas"
assert_contains "then the empty one" "$(sed -n 2p <<<"$list")" "$PVE/empty"
assert_contains "how to use one" "$out" "--folder <path>"
assert_eq "a dry run writes nothing there" "0" "$(count '^setpriv')"

nas_host
out="$(VERITMO_LANG=es host --dry-run --id 5 --gpu none)"
assert_contains "in Spanish" "$out" "no responde"

# the NAS with our models: our own subfolders, made as the container's user, never a chown on a network folder
nas_host
before="$(ls -lR "$PVE/nas")"
out="$(host --yes --id 260 --storage local-lvm --gpu none --folder "$PVE/nas" --release v0.2.0)"; st=$?
assert_status "a NAS with models, a real run" 0 "$st"
calls="$(cat "$CALLS")"
assert_contains "the models in our subfolder" "$calls" "-mp0 $PVE/nas/veritmo-models,mp=/mnt/veritmo-models,backup=0"
assert_contains "what is generated in the other, same place" "$calls" "-mp1 $PVE/nas/veritmo-media,mp=/mnt/veritmo-media,backup=0"
assert_contains "made as the container's user" "$calls" "setpriv --reuid=100000 --regid=100000 --clear-groups mkdir -p $PVE/nas/veritmo-media"
assert_eq "no chown on a network folder" "0" "$(count '^chown')"
assert_eq "nothing that was there changed" "mine x" "$(cat "$PVE/nas/holidays.jpg") $(cat "$PVE/nas/veritmo-models/model.gguf")"
assert_eq "no file of the write test is left" "0" "$(find "$PVE/nas" -name '.veritmo-write-test*' | wc -l | tr -d ' ')"
assert_contains "the summary says the backup leaves them out" "$out" "the backup of the container does NOT include those folders"

nas_host
out="$(host --yes --id 261 --storage local-lvm --gpu none --folder "$PVE/empty" --release v0.2.0)"; st=$?
assert_status "an empty NAS" 0 "$st"
[[ -d "$PVE/empty/veritmo-models" && -d "$PVE/empty/veritmo-media" ]]; assert_status "both folders made" 0 "$?"

nas_host
out="$(NAS_DENIES="$PVE/empty" host --yes --id 262 --storage local-lvm --gpu none --folder "$PVE/empty")"; st=$?
assert_status "a NAS the container's user cannot write in" 1 "$st"
assert_contains "it says so" "$out" "cannot write in it"
assert_contains "with the fix" "$out" "all_squash,anonuid=100000,anongid=100000"
assert_eq "before anything is made" "0" "$(count '^pct create')"
assert_eq "and no chown" "0" "$(count '^chown')"

nas_host
out="$(host --yes --id 263 --storage local-lvm --gpu none --folder "$PVE/dead")"; st=$?
assert_status "a NAS that does not answer, asked for" 1 "$st"
assert_contains "it says it" "$out" "does not answer (is the NAS off?)"
assert_eq "nothing made" "0" "$(count '^pct create')"

nas_host
out="$(host --yes --id 264 --storage local-lvm --gpu none --folder "$PVE/off")"; st=$?
assert_status "a network folder that is not mounted" 1 "$st"
assert_contains "writing there would fill the host's disk" "$out" "is not mounted now"
assert_eq "nothing made there" "0" "$(find "$PVE/off" -mindepth 1 | wc -l | tr -d ' ')"

nas_host
out="$(host --yes --id 265 --storage local-lvm --gpu none --folder "$PVE/disk" --release v0.2.0)"; st=$?
assert_status "a disk of Proxmox" 0 "$st"
assert_contains "our new folder is given to the container's root" "$(cat "$CALLS")" "chown 100000:100000 $PVE/disk/veritmo-models"
assert_not_contains "and only our folders" "$(cat "$CALLS")" "chown 100000:100000 $PVE/disk"$'\n'

nas_host
out="$(host --yes --id 266 --storage local-lvm --gpu none --share-models "$PVE/nas" --share-media "$PVE/empty" --release v0.2.0)"; st=$?
assert_status "the root of a NAS given as a shared folder" 0 "$st"
assert_contains "gets our folder inside" "$(cat "$CALLS")" "-mp0 $PVE/nas/veritmo-models,mp=/mnt/veritmo-models"
assert_contains "and so does the other" "$(cat "$CALLS")" "-mp1 $PVE/empty/veritmo-media,mp=/mnt/veritmo-media"

# mounting another NAS: one share for both is mounted once, with our two folders in it
fake_host
NAS="$T_DIR/mnt/veritmo-nas"
out="$(host --yes --id 267 --storage local-lvm --gpu none --mount-models nfs:192.0.2.10:/volume1/veritmo --mount-media nfs:192.0.2.10:/volume1/veritmo --release v0.2.0)"; st=$?
assert_status "one network folder for both, a real run" 0 "$st"
assert_eq "one line in fstab" "1" "$(grep -c '192.0.2.10:/volume1/veritmo' "$H/etc/fstab")"
assert_eq "mounted once" "1" "$(count '^mount ')"
calls="$(cat "$CALLS")"
assert_contains "the models" "$calls" "-mp0 $NAS/models/veritmo-models,mp=/mnt/veritmo-models"
assert_contains "what is generated" "$calls" "-mp1 $NAS/models/veritmo-media,mp=/mnt/veritmo-media"
assert_eq "no chown there" "0" "$(count '^chown')"
out="$(host --yes --id 268 --storage local-lvm --gpu none --mount-models nfs:192.0.2.10:/volume1/veritmo --release v0.2.0)"; st=$?
assert_status "the same share again, a second container" 0 "$st"
assert_eq "still one line in fstab" "1" "$(grep -c '192.0.2.10:/volume1/veritmo' "$H/etc/fstab")"
out="$(host --yes --id 269 --storage local-lvm --gpu none --mount-models nfs:192.0.2.99:/other)"; st=$?
assert_status "another share where one is already" 1 "$st"
assert_contains "it does not change that line" "$out" "I do not change it"

# the guided mode offers what is mounted, the one with our models first and as the default
nas_host
stub whiptail 'args="$*"
case "$args" in *--msgbox*) exit 0 ;; esac
case "$args" in *"Where do I keep the models"*) printf "%s\n" "$args" >>"$CALLS" ;; esac
line="$(head -n1 "$ANSWERS")"; sed -i.bak 1d "$ANSWERS"; rm -f "$ANSWERS.bak"
[[ "$line" == CANCEL ]] && exit 1
case "$args" in *--yesno*) [[ "$line" == Y ]]; exit ;; esac
printf "%s" "$line" >&2'
export ANSWERS="$T_DIR/answers"
printf '%s\n' quick local-lvm s3cret s3cret none N dhcp N program "share:$PVE/nas" same >"$ANSWERS"
out="$(VERITMO_FORCE_INTERACTIVE=1 host --dry-run --id 270 --gpu none)"; st=$?
assert_status "the windows, choosing the NAS" 0 "$st"
assert_contains "it is the ticked one" "$(cat "$CALLS")" "has our models ON"
assert_contains "the models on it" "$out" "-mp0 $PVE/nas/veritmo-models,mp=/mnt/veritmo-models"
assert_contains "and what is generated, the same place" "$out" "-mp1 $PVE/nas/veritmo-media,mp=/mnt/veritmo-media"

POOL=1 fake_host
stub lvs 'printf "  pve data twi-aotz-- 800.00 20.00\n  pve veritmo-share Vwi-aotz-- 382.00 1.00\n"'
mkdir -p "$T_DIR/mnt/veritmo"; printf '/dev/mapper/pve-veritmo--share %s ext4 rw 0 0\n' "$T_DIR/mnt/veritmo" >"$T_DIR/mounts"; export VERITMO_PROC_MOUNTS="$T_DIR/mounts"
out="$(host --yes --id 240 --gpu none --share-mount "$T_DIR/mnt/veritmo" --release v0.2.0)"; st=$?
assert_status "a volume that already exists" 0 "$st"
assert_contains "it says it uses it" "$out" "the volume veritmo-share already exists"
assert_eq "and makes no volume" "0" "$(count '^lvcreate')"
assert_contains "the container gets its folders" "$(cat "$CALLS")" "-mp0 $T_DIR/mnt/veritmo/models,mp=/mnt/veritmo-models"
out="$(host --yes --id 241 --gpu none --make-share-volume 100G --share-mount "$T_DIR/mnt/veritmo")"; st=$?
assert_status "making it again" 1 "$st"
assert_contains "it says why" "$out" "I do not make it again"

# with no windows, the old volume is not used behind the back of the NAS that Proxmox has mounted (nobody chose between them)
POOL=1 nas_host
stub lvs 'printf "  pve data twi-aotz-- 800.00 20.00\n  pve veritmo-share Vwi-aotz-- 382.00 1.00\n"'
mkdir -p "$T_DIR/mnt/veritmo"; printf '/dev/mapper/pve-veritmo--share %s ext4 rw 0 0\n' "$T_DIR/mnt/veritmo" >>"$H/mounts"
out="$(host --dry-run --id 244 --gpu none --share-mount "$T_DIR/mnt/veritmo" --release v0.2.0)"; st=$?
assert_status "the old volume and a NAS, no windows" 0 "$st"
assert_contains "it says it does not choose" "$out" "with no windows I do not choose between them"
assert_not_contains "the old volume is not used" "$out" "-mp0 $T_DIR/mnt/veritmo/models"
assert_contains "and it says the windows only come without --dry-run" "$out" "only appear without --dry-run or --yes"
out="$(host --dry-run --id 244 --gpu none --share-mount "$T_DIR/mnt/veritmo" --reuse-share-volume --release v0.2.0)"; st=$?
assert_status "asking for the old volume" 0 "$st"
assert_contains "then it is used" "$out" "-mp0 $T_DIR/mnt/veritmo/models,mp=/mnt/veritmo-models"

# apt busy on the host: it waits and says so, and a stuck one stops with a clear line (and nothing changed)
fake_host
for t in gcc make dkms; do rm -f "$T_BIN/$t"; done
stub dpkg 'exit 1'
stub pgrep 'if [ -e "$H/apt.busy" ]; then echo "4242 apt-get"; fi; exit 0'
stub sleep 'rm -f "$H/apt.busy"'
: >"$H/apt.busy"
out="$(host --yes --id 245 --storage local-lvm --install-host-driver --release v0.2.0)"; st=$?
assert_status "apt busy for a moment" 0 "$st"
assert_contains "it says another program uses apt" "$out" "another program is using apt (apt-get, process 4242)"
assert_contains "and installs the tools after" "$(cat "$CALLS")" "apt-get -o DPkg::Lock::Timeout=300 install -y build-essential dkms"
fake_host
for t in gcc make dkms; do rm -f "$T_BIN/$t"; done
stub dpkg 'exit 1'
stub pgrep 'echo "4242 unattended-upgr"; exit 0'
stub sleep ':'
out="$(VERITMO_APT_WAIT=10 host --yes --id 246 --storage local-lvm --install-host-driver --release v0.2.0)"; st=$?
assert_status "apt busy for good" 1 "$st"
assert_contains "it says apt is still busy and that nothing was changed" "$out" "apt is still busy after 0 min"
assert_eq "no container was made" "0" "$(count '^pct create')"

# the steps of the doing part are numbered, and the last one is the total
fake_host
out="$(host --yes --id 247 --gpu none --release v0.2.0)"; st=$?
assert_status "a real run" 0 "$st"
last="$(grep -o '^# Step [0-9]* of [0-9]*' <<<"$out" | tail -n1)"
assert_contains "the first step is 1" "$out" "# Step 1 of "
assert_eq "the last step is the total" "$(sed 's/^# Step \([0-9]*\) of \([0-9]*\)$/\1 \2/' <<<"$last" | awk '{print ($1 == $2) ? "same" : "different: " $0}')" "same"

# the welcome of the container does not offer ssh as root
fake_host
out="$(host --dry-run --id 248 --gpu none --ssh --release v0.2.0)"; st=$?
assert_not_contains "no ssh root@ in the welcome" "$(sed -n '/00-veritmo/,/^EOS/p' <<<"$out")" "ssh root@"
printf 'pw12345\n' >"$T_DIR/pw"
out="$(host --dry-run --id 248 --gpu none --ssh --user ana --user-password-file "$T_DIR/pw" --release v0.2.0 2>&1)"
assert_contains "with a user, the welcome offers that user" "$out" "SSH: ssh ana@"

# the welcome shows the key once, apart, with the warning, and the addresses carry no key: the text is run as the container would, with an env file of its own
fake_host
out="$(host --dry-run --update-banner --id 150)"
sed -n 's/^  | //p' <<<"$out" | sed "s|/etc/veritmo/env|$T_DIR/env|g" >"$T_DIR/motd.sh"
printf 'VERITMO_ADDR=0.0.0.0:4666\nVERITMO_TOKEN=abc123def4567890\n' >"$T_DIR/env"
welcome="$(PATH="$T_BIN:$T_REAL_PATH" bash "$T_DIR/motd.sh" 2>&1)"
assert_eq "the key is in the welcome once" "1" "$(grep -c abc123def4567890 <<<"$welcome" | tr -d ' ')"
assert_not_contains "no address of the welcome carries the key" "$welcome" "?t="
assert_contains "the key comes with the warning not to share it" "$welcome" "ACCESS KEY (do not share it"
assert_contains "the app address has no key" "$welcome" ":4666/"$'\n'
printf 'VERITMO_ADDR=0.0.0.0:4666\n' >"$T_DIR/env"
welcome="$(PATH="$T_BIN:$T_REAL_PATH" bash "$T_DIR/motd.sh" 2>&1)"
assert_not_contains "with no key there is no key line" "$welcome" "ACCESS KEY"

# the banner of an existing container
fake_host
out="$(host --dry-run --update-banner --id 150)"; st=$?
assert_status "update-banner, dry run" 0 "$st"
assert_contains "the usual texts of Ubuntu are put aside, not just made not executable" "$out" "update-motd.d.disabled"
assert_contains "the banner has the two pages" "$out" "Install and manage"
out="$(host --update-banner --id 150)"; st=$?
assert_status "update-banner" 0 "$st"
assert_contains "the banner goes in with a push" "$(cat "$CALLS")" "pct push 150"
assert_eq "it creates nothing" "0" "$(count '^pct create')"
out="$(host --update-banner)"; st=$?
assert_status "update-banner without a container" 2 "$st"

# starting with the host: asked, and a flag for the scripts
fake_host
out="$(host --dry-run --id 200 --storage local-lvm --gpu none --no-onboot)"; st=$?
assert_status "no onboot, dry run" 0 "$st"
assert_contains "the container is made not to start with the host" "$out" "--onboot 0"
assert_contains "and the plan says so" "$out" "does not start with the host"
out="$(host --dry-run --id 200 --storage local-lvm --gpu none)"
assert_contains "by default it starts with the host" "$out" "--onboot 1"

# SSH
fake_host; printf 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAItest me@laptop\n' >"$T_DIR/key.pub"
out="$(host --dry-run --id 200 --storage local-lvm --gpu none --user ana --ssh-key-file "$T_DIR/key.pub")"; st=$?
assert_status "ssh with a key and a user, dry run" 0 "$st"
assert_contains "SSH is installed and started" "$out" "openssh-server"
assert_contains "the key goes in with a push, not in a command line" "$out" "/root/.veritmo-key --perms 600"
assert_not_contains "the key itself is not on a command line" "$out" "AAAAC3NzaC1lZDI1NTE5AAAAItest"
assert_contains "for the user too" "$out" "/home/ana/.ssh/authorized_keys"
assert_not_contains "root keeps no password login" "$out" "PermitRootLogin yes"
out="$(host --dry-run --id 200 --storage local-lvm --gpu none --ssh --ssh-root-password)"; st=$?
assert_status "root with a password over ssh, asked for by name" 0 "$st"
assert_contains "it says it is less safe" "$out" "less safe"
assert_contains "and writes the setting" "$out" "PermitRootLogin yes"
out="$(host --dry-run --id 200 --storage local-lvm --gpu none)"
assert_not_contains "no SSH unless asked for" "$out" "openssh-server"
printf 'not a key\n' >"$T_DIR/bad.pub"
out="$(host --dry-run --id 200 --ssh-key-file "$T_DIR/bad.pub")"; st=$?
assert_status "a file with no key" 2 "$st"

# --- the memory of the container follows the cards and the RAM of the server ------------------------------------------------------------------------------
fake_host
out="$(host --dry-run --id 5 --storage local-lvm --gpu none)"
assert_contains "no card: the 8 GB of before" "$out" "4 GB for the system"
assert_contains "and it says so" "$out" "container 5 (16 GB disk, 4 cores, 8192 MB)"
TWO_FREE=1 HOST_DRIVER=1 fake_host
out="$(host --dry-run --id 5 --storage local-lvm)"
assert_contains "two NVIDIA cards: 4 + 2 x 8 = 20 GB" "$out" "4 cores, 20480 MB)"
assert_contains "and why" "$out" "memory of the container: 20480 MB (4 GB for the system, 16 GB for 2 NVIDIA card(s): with less, the cards take turns)"
out="$(host --dry-run --id 5 --storage local-lvm --memory 6000)"
assert_contains "what the person asks for is kept" "$out" "4 cores, 6000 MB)"
assert_not_contains "and no proposal is made" "$out" "memory of the container:"
printf "MemTotal:       16777216 kB\n" >"$H/meminfo"
out="$(host --dry-run --id 5 --storage local-lvm)"
assert_contains "a 16 GB server cannot give 20: Proxmox keeps a quarter" "$out" "4 cores, 12288 MB)"
assert_contains "it says the cards take turns and how much they need" "$out" "with 12 GB the cards will take turns; to work at the same time they need 20 GB"

# --- the package is looked at before anything is made -----------------------------------------------------------------------------------------------------
TWO_FREE=1 HOST_DRIVER=1 PKG_FAIL=1 fake_host
out="$(host --yes --id 230 --storage local-lvm)"; st=$?
assert_status "the package is not there" 1 "$st"
assert_contains "it says which address and that nothing was changed" "$out" "nothing was changed"
assert_eq "no container was made" "0" "$(count '^pct create')"
assert_eq "no driver was touched" "0" "$(count '^run --silent')"
out="$(host --dry-run --id 230 --storage local-lvm)"; st=$?
assert_status "in a dry run it only warns" 0 "$st"
assert_contains "and says a real run would stop" "$out" "A real run would stop here"

# the check inside the container asks for the first byte and does not wait for the end, as the one of the host
fake_host
out="$(host --yes --id 231 --storage local-lvm --gpu none)"; st=$?
assert_status "a run with the package there" 0 "$st"
assert_contains "the check inside takes one byte and stops" "$(cat "$CALLS")" "head -c 1 | wc -c"
assert_not_contains "and does not send the file to /dev/null" "$(grep 'head -c 1' "$CALLS")" "-o /dev/null"

# without --share-gpu-with-vm the card of a machine is left alone and the guide says how to free it; and the line that adds the devices has its verb in Spanish
HOST_DRIVER=1 fake_host
out="$(host --yes --id 313 --storage local-lvm --release v0.8.0 --gpu all --lang es)"; st=$?
assert_status "a run with the free card, in Spanish" 0 "$st"
assert_contains "the line says what happens to the file (a verb)" "$out" "estas líneas se añaden a "
assert_contains "the card of the machine is left alone" "$out" "es de la máquina virtual 100: no se toca"
assert_contains "and the guide says how to free it" "$out" "Quítasela:"

# the template has no curl: it goes in before anything uses it, and if it cannot go in the message does not blame the firewall
inst_at="$(grep -n 'apt-get.*install.*ca-certificates curl' "$CALLS" | head -1 | cut -d: -f1)"; chk_at="$(grep -n 'head -c 1 | wc -c' "$CALLS" | head -1 | cut -d: -f1)"
(( inst_at < chk_at )); assert_status "curl is installed before the check from inside" 0 "$?"
fake_host
out="$(NO_APT=1 host --yes --id 232 --storage local-lvm --gpu none)"; st=$?
assert_status "no curl and apt does not bring it" 1 "$st"
assert_contains "it says the container has no curl" "$out" "has no curl"
assert_not_contains "and does not blame the firewall for it" "$out" "it is usually the Proxmox firewall"
assert_eq "nothing was downloaded for the program" "0" "$(count 'veritmo.tar.gz')"
fake_host; printf 'pw12345\n' >"$T_DIR/pw"
out="$(NO_APT=1 host --yes --id 233 --storage local-lvm --gpu none --ssh --user ana --user-password-file "$T_DIR/pw")"; st=$?
assert_status "a run without apt still stops at curl, before ssh" 1 "$st"

# reachable() with real servers (curl from the real PATH): one that ignores ranges and sends the whole file slowly (python3 -m http.server does that), one that
# answers a 404, and one that does not answer. The old line (-r 0-0 -o /dev/null) ended with curl code 28 on the first: the package was there.
if PATH="$T_REAL_PATH" command -v python3 >/dev/null; then
    cat >"$T_DIR/srv.py" <<'EOPY'
import http.server, socketserver, sys, time
class Slow(http.server.BaseHTTPRequestHandler):  # a range is not understood: 200 and the whole file, slowly
    def do_GET(self):
        if self.path.startswith("/missing"):
            self.send_error(404); return
        self.send_response(200); self.send_header("Content-Length", str(5 * 10**9)); self.end_headers()
        try:
            while True:
                self.wfile.write(b"x" * 65536); self.wfile.flush(); time.sleep(0.05)
        except OSError:
            pass
    def log_message(self, *a): pass
class Silent(socketserver.BaseRequestHandler):  # it takes the connection and says nothing
    def handle(self): time.sleep(60)
srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Slow) if sys.argv[1] == "slow" else socketserver.ThreadingTCPServer(("127.0.0.1", 0), Silent)
srv.daemon_threads = True
print(srv.server_address[1], flush=True)
srv.serve_forever()
EOPY
    PATH="$T_REAL_PATH" python3 "$T_DIR/srv.py" slow >"$T_DIR/port.slow" & SLOW_PID=$!
    PATH="$T_REAL_PATH" python3 "$T_DIR/srv.py" silent >"$T_DIR/port.silent" & SILENT_PID=$!
    for _ in $(seq 1 50); do [[ -s "$T_DIR/port.slow" && -s "$T_DIR/port.silent" ]] && break; sleep 0.1; done
    P_SLOW="$(cat "$T_DIR/port.slow")"; P_SILENT="$(cat "$T_DIR/port.silent")"
    PKG_SECONDS=3; eval "$(grep '^reachable()' "$SCRIPT")"
    PATH="$T_REAL_PATH" reachable "http://127.0.0.1:$P_SLOW/veritmo-0.8.0-linux-x64.tar.gz"; assert_status "a server with no ranges that sends the whole file: reachable" 0 "$?"
    PATH="$T_REAL_PATH" reachable "http://127.0.0.1:$P_SLOW/missing.sha256"; assert_status "a 404: not reachable" 1 "$?"
    PATH="$T_REAL_PATH" reachable "http://127.0.0.1:$P_SILENT/veritmo-0.8.0-linux-x64.tar.gz"; assert_status "a server that does not answer: not reachable" 1 "$?"
    PATH="$T_REAL_PATH" reachable "http://127.0.0.1:1/x"; assert_status "nobody there: not reachable" 1 "$?"
    PATH="$T_REAL_PATH" curl -fsSL -r 0-0 --connect-timeout 4 -m 3 -o /dev/null "http://127.0.0.1:$P_SLOW/veritmo-0.8.0-linux-x64.tar.gz" >/dev/null 2>&1; assert_status "the old line timed out (28) on that same server" 28 "$?"
    kill "$SLOW_PID" "$SILENT_PID" 2>/dev/null; wait "$SLOW_PID" "$SILENT_PID" 2>/dev/null
else echo "SKIP: reachable() against real servers (no python3 here)"; fi

# --- an install (or a --resume) with a card by turns: with the machine off the container is restarted to take it, nvidia-smi inside must see it, and Veritmo must answer again
HOST_DRIVER=1 fake_host
out="$(host --yes --id 320 --storage local-lvm --release v0.8.0 --share-gpu-with-vm 100 --turn-boot vm)"; st=$?
assert_status "a new container with a card by turns, the machine off" 0 "$st"
assert_eq "the container was stopped once to take the card" "1" "$(count '^pct shutdown 320')"
assert_contains "and started again" "$(grep -n '^pct \(shutdown\|start\) 320' "$CALLS")" "pct start 320"
assert_contains "nvidia-smi inside sees the card" "$out" "Checked: nvidia-smi inside the container sees the card GeForce RTX 4070"
assert_eq "the server was asked twice: before and after the restart" "2" "$(grep -c -- '--max-time 2 http://127.0.0.1:4666/' "$CALLS" | tr -d ' ')"
down_at="$(grep -n '^pct shutdown 320' "$CALLS" | head -1 | cut -d: -f1)"; tag_at="$(grep -n '^pct set 320 --delete tags' "$CALLS" | head -1 | cut -d: -f1)"
(( down_at < tag_at )); assert_status "it is done only after the restart" 0 "$?"
assert_contains "the end says done" "$out" "Done! The program is running in the container 320"

HOST_DRIVER=1 fake_host; : >"$H/qemu/100.running"
out="$(host --yes --id 321 --storage local-lvm --release v0.8.0 --share-gpu-with-vm 100 --turn-boot vm)"; st=$?
assert_status "the machine is on" 0 "$st"
assert_eq "the container is not touched" "0" "$(count '^pct shutdown 321')"
assert_contains "it says so and how to take the card later" "$out" "I touch nothing. When you turn it off, for Veritmo to take it: pct stop 321 && pct start 321"

HOST_DRIVER=1 fake_host
out="$(CT_NO_CARD=1 host --yes --id 322 --storage local-lvm --release v0.8.0 --share-gpu-with-vm 100 --turn-boot vm)"; st=$?
assert_status "nvidia-smi does not see the card: it warns, it does not fail" 0 "$st"
assert_contains "it says where to look" "$out" "does not see the card GeForce RTX 4070. Look: journalctl -t veritmo-turn"

HOST_DRIVER=1 fake_host
out="$(SRV_DOWN_AFTER=1 host --yes --id 323 --storage local-lvm --release v0.8.0 --share-gpu-with-vm 100 --turn-boot vm)"; st=$?
assert_status "Veritmo does not answer after the restart" 0 "$st"
assert_contains "it is not called done" "$out" "the container 323 is made, but Veritmo does not answer yet"
assert_not_contains "no done" "$out" "Done! The program is running"

# a --resume does the same
HOST_DRIVER=1 fake_host
PCT_FAIL="veritmo.tar.gz" host --yes --id 324 --storage local-lvm --release v0.8.0 --share-gpu-with-vm 100 --turn-boot vm >/dev/null || true
assert_eq "cut before the end: the container was not restarted" "0" "$(count '^pct shutdown 324')"
out="$(host --yes --id 324 --storage local-lvm --release v0.8.0 --share-gpu-with-vm 100 --turn-boot vm --resume 324)"; st=$?
assert_status "going on with it" 0 "$st"
assert_contains "the resume ends with the card taken and checked" "$out" "nvidia-smi inside the container sees the card"
assert_contains "and done" "$out" "Done! The program is running in the container 324"

# the plan of a dry run counts the restart: its total is the one of the real run
HOST_DRIVER=1 fake_host
dry="$(host --dry-run --id 325 --storage local-lvm --release v0.8.0 --share-gpu-with-vm 100 --turn-boot vm)"
assert_contains "a dry run shows the restart" "$dry" "restart container 325 so that it takes the card of machine 100"
HOST_DRIVER=1 fake_host
out="$(host --yes --id 325 --storage local-lvm --release v0.8.0 --share-gpu-with-vm 100 --turn-boot vm)"
assert_eq "the total of the dry run is the one of the real run" "$(grep -o '^# Step [0-9]* of [0-9]*' <<<"$dry" | tail -n1 | sed 's/.* of //')" "$(grep -o '^# Step [0-9]* of [0-9]*' <<<"$out" | tail -n1 | sed 's/.* of //')"
assert_eq "and the last step of the real run is the total" "same" "$(grep -o '^# Step [0-9]* of [0-9]*' <<<"$out" | tail -n1 | sed 's/^# Step \([0-9]*\) of \([0-9]*\)$/\1 \2/' | awk '{print ($1 == $2) ? "same" : "different: " $0}')"

# --- cut in the middle: the container says so, and a second run goes on or starts again -------------------------------------------------------------
fake_host
out="$(PCT_FAIL="veritmo.tar.gz" host --yes --id 240 --storage local-lvm --gpu none --release v0.8.0)"; st=$?
assert_status "the download inside is cut" 1 "$st"
assert_contains "it says it was cut and what was done" "$out" "CUT SHORT: container 240 was left half made"
assert_contains "how to go on, with the same options" "$out" "bash $SCRIPT --yes --id 240 --storage local-lvm --gpu none --release v0.8.0 --resume 240"
assert_contains "and how to start again" "$out" "bash $SCRIPT --discard 240"
assert_contains "the container carries the mark" "$(cat "$H/pvelxc/240.tags")" "veritmo-incomplete"
out="$(host --yes --storage local-lvm --gpu none)"; st=$?
assert_status "a second run without saying what to do" 1 "$st"
assert_contains "it finds the container" "$out" "left half made by an earlier run: 240"
assert_contains "and offers both ways" "$out" "--resume 240"
assert_eq "it made nothing" "1" "$(count '^pct create')"
out="$(host --yes --id 240 --storage local-lvm --gpu none --release v0.8.0 --resume 240)"; st=$?
assert_status "going on with it" 0 "$st"
assert_eq "no second container was made" "1" "$(count '^pct create')"
assert_contains "it says it goes on" "$out" "going on with container 240"
assert_contains "and finishes" "$out" "http://192.168.1.77:4666/setup/"
assert_eq "the mark is gone" "no" "$([[ -e "$H/pvelxc/240.tags" ]] && echo yes || echo no)"
out="$(host --yes --resume 240 --gpu none)"; st=$?
assert_status "a finished container cannot be resumed" 1 "$st"
assert_contains "it says why" "$out" "was not left half made by this script"
fake_host
PCT_FAIL="veritmo.tar.gz" host --yes --id 241 --storage local-lvm --gpu none --release v0.8.0 >/dev/null || true
out="$(host --discard 241 --yes)"; st=$?
assert_status "deleting the half-made one" 0 "$st"
assert_eq "it was destroyed" "1" "$(count '^pct destroy 241')"
out="$(host --discard 150 --yes)"; st=$?
assert_status "one that is not marked is never deleted" 1 "$st"
assert_eq "and nothing was destroyed" "1" "$(count '^pct destroy')"

# --- persistence mode: nvidia-smi answers at once instead of waking the driver at every call ------------------------------------------------------------
HOST_DRIVER=1 fake_host
out="$(host --yes --id 260 --storage local-lvm --release v0.8.0)"; st=$?
assert_status "a real run with the card on the host" 0 "$st"
assert_contains "persistence mode is turned on for the card that was given" "$(cat "$CALLS")" "nvidia-smi -i 00000000:81:00.0 -pm 1"
assert_eq "and not for the one a virtual machine owns" "0" "$(count 'nvidia-smi -i 00000000:02:00.0 -pm')"
unit="$(cat "$H/etc/systemd/system/veritmo-nvidia-pm.service")"
assert_contains "it is turned on at every boot too" "$unit" "ExecStart=-$(command -v nvidia-smi) -i 00000000:81:00.0 -pm 1"
assert_contains "the unit is enabled" "$(cat "$CALLS")" "systemctl enable veritmo-nvidia-pm.service"
fake_host
out="$(host --dry-run --id 260 --storage local-lvm --gpu none)"
assert_not_contains "no NVIDIA card, no persistence mode" "$out" "persistence mode"

# --- one card by turns with a virtual machine ------------------------------------------------------------------------------------------------------------
# The 4070 belongs to machine 100 (vfio); the container 300 exists already (made by this script or by ProxMenux) and the host's driver serves the 5060 Ti.
# a container that has the NVIDIA of another card already (nvidiactl is the mark), and one that has nothing of it
turn_ct() { : >"$H/pvelxc/300.made"; printf 'arch: amd64\nmemory: %s\nonboot: 1\nlxc.cgroup2.devices.allow: c 195:* rwm\nlxc.mount.entry: %s/dev/nvidiactl dev/nvidiactl none bind,optional,create=file\n' "${1:-8192}" "$H" >"$H/pvelxc/300.conf"; }
turn_ct_bare() { : >"$H/pvelxc/300.made"; printf 'arch: amd64\nmemory: %s\nonboot: 1\n' "${1:-8192}" >"$H/pvelxc/300.conf"; }
HOST_DRIVER=1 fake_host; turn_ct
out="$(host --dry-run --share-gpu-with-vm 100 --id 300 --turn-boot vm)"; st=$?
assert_status "the plan of a card by turns, in a dry run" 0 "$st"
golden proxmox-turn.txt "$out"
assert_eq "a dry run changes nothing: no hook is set" "0" "$(count '^qm set')"
assert_eq "no script is written" "no" "$([[ -e "$H/sbin/veritmo-turn" ]] && echo yes || echo no)"

HOST_DRIVER=1 fake_host; turn_ct 8192
cp "$H/pvelxc/300.conf" "$T_DIR/300.before"; cp "$H/qemu/100.conf" "$T_DIR/100.before"
out="$(host --yes --share-gpu-with-vm 100 --id 300 --turn-boot vm)"; st=$?
assert_eq "a container that was already made and in use is not restarted: it only says so" "0" "$(count '^pct shutdown 300')"
assert_status "setting up a card by turns in a container that exists" 0 "$st"
assert_contains "it says the card goes by turns" "$out" "now goes by turns between machine 100 and Veritmo (container 300)"
assert_contains "it warns that turning the machine on stops Veritmo" "$out" "Veritmo stops and whatever it was generating is cut"
assert_contains "with two cards it says the memory they need, and the container has less" "$out" "about 20 GB of memory are needed for them to work at once; the container has 8192 MB"
assert_contains "and how to raise it" "$out" "pct set 300 --memory 20480"
assert_contains "the machine keeps its card and gets the hook and the start with Proxmox" "$(cat "$H/qemu/100.conf")" "hookscript: local:snippets/veritmo-turn-vm-100.sh"
assert_contains "the machine starts with Proxmox" "$(cat "$H/qemu/100.conf")" "onboot: 1"
assert_contains "the machine's card is still there" "$(cat "$H/qemu/100.conf")" "hostpci0: 0000:02:00,pcie=1,x-vga=1"
assert_contains "the container gets its hook" "$(cat "$H/pvelxc/300.conf")" "hookscript: local:snippets/veritmo-turn-ct-300.sh"
assert_contains "and does not start with Proxmox" "$(cat "$H/pvelxc/300.conf")" "onboot: 0"
assert_contains "it sees the card's device file, optional" "$(cat "$H/pvelxc/300.conf")" "lxc.mount.entry: $H/dev/nvidia0 dev/nvidia0 none bind,optional,create=file"
assert_contains "the snippets are turned on in the local storage" "$(cat "$CALLS")" "pvesm set local --content iso,vztmpl,backup,snippets"
assert_contains "the hook of the machine runs the script on its pre-start" "$(cat "$H/vz/snippets/veritmo-turn-vm-100.sh")" "exec $H/sbin/veritmo-turn $H/etc/veritmo-lxc/turn-300.conf hook-vm"
assert_contains "the hook of the container too" "$(cat "$H/vz/snippets/veritmo-turn-ct-300.sh")" "$H/etc/veritmo-lxc/turn-300.conf hook-ct"
assert_contains "the hooks only act on pre-start" "$(cat "$H/vz/snippets/veritmo-turn-ct-300.sh")" '[ "$2" = pre-start ]'
assert_eq "the hooks are for root only" "700" "$(stat -c %a "$H/vz/snippets/veritmo-turn-vm-100.sh" 2>/dev/null || stat -f %Lp "$H/vz/snippets/veritmo-turn-vm-100.sh")"
assert_eq "the script is written and runs" "yes" "$([[ -x "$H/sbin/veritmo-turn" ]] && bash -n "$H/sbin/veritmo-turn" && echo yes || echo no)"
tc="$(cat "$H/etc/veritmo-lxc/turn-300.conf")"
assert_contains "what to undo is written down: the card by its address" "$tc" "GPU=0000:02:00.0"
assert_contains "and how it was before" "$tc" "CT_ONBOOT=1"
assert_contains "the machine had no onboot" "$tc" "VM_ONBOOT=unset"
assert_eq "no modprobe.d is touched" "0" "$(find "$H/etc" -path '*modprobe.d*' | wc -l | tr -d ' ')"
out="$(host --yes --share-gpu-with-vm 100 --id 300 --turn-boot vm)"; st=$?
assert_status "doing it twice is the same" 0 "$st"
assert_eq "the device line is not written twice" "1" "$(grep -c 'dev/nvidia0 dev/nvidia0' "$H/pvelxc/300.conf")"
assert_eq "and the machine has one hook" "1" "$(grep -c '^hookscript:' "$H/qemu/100.conf")"
assert_contains "the second time it keeps how it was at first" "$(cat "$H/etc/veritmo-lxc/turn-300.conf")" "CT_ONBOOT=1"
# undoing it
out="$(host --stop-sharing-gpu --id 300 --yes)"; st=$?
assert_status "undoing it" 0 "$st"
assert_not_contains "the machine has no hook" "$(cat "$H/qemu/100.conf")" "hookscript"
assert_not_contains "the container has no hook" "$(cat "$H/pvelxc/300.conf")" "hookscript"
assert_not_contains "the device line is gone" "$(cat "$H/pvelxc/300.conf")" "nvidia0"
assert_eq "the hooks are gone" "0" "$(ls "$H/vz/snippets" | wc -l | tr -d ' ')"
assert_eq "the script is gone" "no" "$([[ -e "$H/sbin/veritmo-turn" ]] && echo yes || echo no)"
assert_eq "so is the record" "no" "$([[ -e "$H/etc/veritmo-lxc/turn-300.conf" ]] && echo yes || echo no)"
assert_contains "the storage goes back to what it had" "$(cat "$CALLS")" "pvesm set local --content iso,vztmpl,backup"
assert_eq "the machine is as it was" "$(cat "$T_DIR/100.before")" "$(cat "$H/qemu/100.conf")"
# a second one is refused, with nothing to undo
out="$(host --stop-sharing-gpu --id 300 --yes)"; st=$?
assert_status "undoing what is not there" 1 "$st"
assert_contains "it says there is nothing" "$out" "does not share a card by turns"

# the container starts with Proxmox, or nobody is asked to change it
HOST_DRIVER=1 fake_host; turn_ct
host --yes --share-gpu-with-vm 100 --id 300 --turn-boot container >/dev/null
assert_contains "the container is the one that starts" "$(cat "$H/pvelxc/300.conf")" "onboot: 1"
assert_contains "and the machine is not" "$(cat "$H/qemu/100.conf")" "onboot: 0"
host --stop-sharing-gpu --id 300 --yes >/dev/null
assert_not_contains "undoing it takes the machine's onboot away, as it had none" "$(cat "$H/qemu/100.conf")" "onboot"
assert_contains "and the container's goes back to 1" "$(cat "$H/pvelxc/300.conf")" "onboot: 1"
HOST_DRIVER=1 fake_host; turn_ct 24576
out="$(host --yes --share-gpu-with-vm 100 --id 300)"; st=$?
assert_status "without saying who starts, nothing about the start is changed" 0 "$st"
assert_not_contains "the machine's start is left alone" "$(cat "$H/qemu/100.conf")" "onboot"
assert_contains "the container's start is left alone" "$(cat "$H/pvelxc/300.conf")" "onboot: 1"
assert_not_contains "with enough memory it does not warn about it" "$out" "the container has"
assert_contains "but it reminds the 20 GB" "$out" "the container needs about 20 GB of memory"

# a card that is not where it says, and what is already taken
HOST_DRIVER=1 fake_host; turn_ct
out="$(host --yes --share-gpu-with-vm 777 --id 300)"; st=$?
assert_status "a machine that does not exist" 1 "$st"
assert_contains "it says so" "$out" "there is no virtual machine 777"
echo "memory: 2048" >"$H/qemu/101.conf"
out="$(host --yes --share-gpu-with-vm 101 --id 300)"; st=$?
assert_status "a machine with no card" 1 "$st"
assert_contains "it says there is nothing to share" "$out" "has no NVIDIA card passed through"
echo "hookscript: local:snippets/another.sh" >>"$H/qemu/100.conf"
out="$(host --yes --share-gpu-with-vm 100 --id 300)"; st=$?
assert_status "a machine with a hook of someone else" 1 "$st"
assert_contains "it does not overwrite it" "$out" "another hook script is set already: local:snippets/another.sh"
assert_eq "and nothing was written" "0" "$(ls "$H/vz/snippets" 2>/dev/null | wc -l | tr -d ' ')"
assert_eq "not even in the container" "no" "$(grep -q hookscript "$H/pvelxc/300.conf" && echo yes || echo no)"
out="$(host --yes --share-gpu-with-vm 100 --stop-sharing-gpu --id 300)"; st=$?
assert_status "the two options contradict each other" 2 "$st"
out="$(host --yes --stop-sharing-gpu)"; st=$?
assert_status "undoing needs the container" 2 "$st"
out="$(host --yes --turn-boot sometimes --share-gpu-with-vm 100 --id 300)"; st=$?
assert_status "a wrong --turn-boot" 2 "$st"
HOST_DRIVER=1 fake_host; turn_ct
out="$(host --yes --share-gpu-with-vm 100 --id 300 --turn-gpu 0000:81:00.0)"; st=$?
assert_status "the card named is not the machine's" 1 "$st"
# the card the host's driver serves already takes minor 0: the card by turns will take 1
printf 'Model: \t\t NVIDIA GeForce RTX 5060 Ti\nDevice Minor: \t 0\n' >"$H/proc/0000:81:00.0/information"
host --yes --share-gpu-with-vm 100 --id 300 >/dev/null
assert_contains "the device line is the next free number" "$(cat "$H/pvelxc/300.conf")" "dev/nvidia1 dev/nvidia1 none bind,optional,create=file"
# without the host's driver there is no card to hand over
fake_host; turn_ct; stub nvidia-smi 'exit 9'
out="$(host --yes --share-gpu-with-vm 100 --id 300)"; st=$?
assert_status "no NVIDIA driver on the host" 1 "$st"
assert_contains "it says so" "$out" "the host has no NVIDIA driver loaded"

# in a container this run makes
HOST_DRIVER=1 fake_host
out="$(host --yes --id 310 --storage local-lvm --release v0.8.0 --share-gpu-with-vm 100 --turn-boot vm)"; st=$?
assert_status "a new container with its card by turns" 0 "$st"
assert_contains "the plan says it" "$out" "share by turns with machine 100 its card"
assert_contains "the machine has the hook" "$(cat "$H/qemu/100.conf")" "veritmo-turn-vm-100.sh"
assert_contains "the container has the hook" "$(cat "$H/pvelxc/310.conf")" "veritmo-turn-ct-310.sh"
assert_eq "persistence mode is not turned on for the card by turns" "0" "$(count 'nvidia-smi -i 00000000:02:00.0 -pm')"
assert_contains "the end says how to undo it" "$out" "--stop-sharing-gpu --id 310"
assert_contains "the card says it goes by turns" "$out" "and will go by turns"
assert_not_contains "no guide to take the card away from its machine" "$out" "Take the card out of it"
assert_not_contains "and no 'left alone' for it" "$out" "belongs to virtual machine 100: left alone"
last="$(grep -o '^# Step [0-9]* of [0-9]*' <<<"$out" | tail -n1)"
assert_eq "the steps of the card by turns are in the total" "same" "$(sed 's/^# Step \([0-9]*\) of \([0-9]*\)$/\1 \2/' <<<"$last" | awk '{print ($1 == $2) ? "same" : "different: " $0}')"
# after a driver upgrade the lines of the cards are made again: the one by turns stays
cp "$H/pvelxc/310.conf" "$T_DIR/310.before"
host --yes --update-gpu --id 310 >/dev/null || true
assert_contains "--update-gpu keeps the card by turns" "$(cat "$H/pvelxc/310.conf")" "none bind,optional,create=file"
assert_eq "its line is once" "1" "$(grep -c 'nvidia0 dev/nvidia0' "$H/pvelxc/310.conf")"
# a blocked card says there is this way
fake_host
out="$(host --dry-run --id 311 --storage local-lvm)"
assert_contains "the guide of a card that a machine has points at the turns" "$out" "--share-gpu-with-vm 100 --id <id>"

# a card that already has persistence mode on (the unit of the boot) and is then shared by turns: off now and out of the boot, and back when it is undone
pm_unit() { mkdir -p "$H/etc/systemd/system"; { printf '[Unit]\nDescription=x\n\n[Service]\nType=oneshot\n'; for a in "$@"; do echo "ExecStart=-$(command -v nvidia-smi || echo /usr/bin/nvidia-smi) -i 0000$a -pm 1"; done; printf '\n[Install]\nWantedBy=multi-user.target\n'; } >"$H/etc/systemd/system/veritmo-nvidia-pm.service"; }
HOST_DRIVER=1 fake_host; turn_ct
pm_unit 0000:81:00.0 0000:02:00.0
ln -sfn "$H/drivers/nvidia" "$H/sys/0000:02:00.0/driver"   # the host's driver has the card now: it is still the machine's by its settings
UNIT="$H/etc/systemd/system/veritmo-nvidia-pm.service"
out="$(host --yes --share-gpu-with-vm 100 --id 300 --turn-boot vm)"; st=$?
assert_status "sharing by turns a card that has persistence mode on" 0 "$st"
assert_contains "persistence mode is turned off on that card at once" "$(cat "$CALLS")" "nvidia-smi -i 00000000:02:00.0 -pm 0"
assert_not_contains "and it is out of the unit of the boot" "$(cat "$UNIT")" "00000000:02:00.0"
assert_contains "the other card keeps it" "$(cat "$UNIT")" "-i 00000000:81:00.0 -pm 1"
assert_contains "the record knows it had it" "$(cat "$H/etc/veritmo-lxc/turn-300.conf")" "PM_WAS=1"
host --yes --share-gpu-with-vm 100 --id 300 --turn-boot vm >/dev/null
assert_contains "doing it again does not forget it" "$(cat "$H/etc/veritmo-lxc/turn-300.conf")" "PM_WAS=1"
stub sleep 'ln -sfn "$H/drivers/vfio-pci" "$H/sys/0000:02:00.0/driver"'
: >"$CALLS"
out="$(host --stop-sharing-gpu --id 300 --yes)"; st=$?
assert_status "undoing it" 0 "$st"
assert_contains "the card has persistence mode at the boot again" "$(cat "$UNIT")" "-i 00000000:02:00.0 -pm 1"
assert_contains "and the other one is still there" "$(cat "$UNIT")" "-i 00000000:81:00.0 -pm 1"
assert_eq "each once" "1" "$(grep -c -- '-i 00000000:02:00.0 -pm 1' "$UNIT")"
# the only card of the unit: the unit goes away and comes back
HOST_DRIVER=1 fake_host; turn_ct; UNIT="$H/etc/systemd/system/veritmo-nvidia-pm.service"
pm_unit 0000:02:00.0
ln -sfn "$H/drivers/nvidia" "$H/sys/0000:02:00.0/driver"
host --yes --share-gpu-with-vm 100 --id 300 --turn-boot vm >/dev/null
assert_eq "with no card left the unit is taken away" "no" "$([[ -e "$UNIT" ]] && echo yes || echo no)"
assert_contains "and disabled" "$(cat "$CALLS")" "systemctl disable veritmo-nvidia-pm.service"
stub sleep 'ln -sfn "$H/drivers/vfio-pci" "$H/sys/0000:02:00.0/driver"'
host --stop-sharing-gpu --id 300 --yes >/dev/null
assert_contains "undoing it writes it again" "$(cat "$UNIT")" "-i 00000000:02:00.0 -pm 1"
assert_contains "and enables it" "$(cat "$CALLS")" "systemctl enable veritmo-nvidia-pm.service"
# a card that never had it does not get it when it is undone
HOST_DRIVER=1 fake_host; turn_ct; UNIT="$H/etc/systemd/system/veritmo-nvidia-pm.service"
host --yes --share-gpu-with-vm 100 --id 300 --turn-boot vm >/dev/null
host --stop-sharing-gpu --id 300 --yes >/dev/null
assert_eq "no persistence mode appears out of nowhere" "no" "$([[ -e "$UNIT" ]] && echo yes || echo no)"

# --- the usual case: ONE NVIDIA card, and it is the machine's. The container has nothing of NVIDIA, so it is set up completely ----------------------------------
# the stub of sleep plays the driver and the card: after the first second the card is the host driver's, has its number, and the device files are there
card_to_host() { stub sleep 'ln -sfn "$H/drivers/nvidia" "$H/sys/0000:02:00.0/driver"; : >"$H/taken"; mkdir -p "$H/proc/0000:02:00.0"; printf "Device Minor: \t 0\n" >"$H/proc/0000:02:00.0/information"; for n in nvidia0 nvidiactl nvidia-uvm nvidia-uvm-tools; do : >"$H/dev/$n"; done'; }
card_to_vm() { stub sleep 'ln -sfn "$H/drivers/vfio-pci" "$H/sys/0000:02:00.0/driver"'; }
ONE_NVIDIA=1 HOST_DRIVER=1 fake_host; turn_ct_bare
cp "$H/pvelxc/300.conf" "$T_DIR/300.bare"; : >"$H/qemu/100.running"
out="$(host --yes --share-gpu-with-vm 100 --id 300 --turn-boot vm)"; st=$?
assert_status "the machine is on and the container has nothing of NVIDIA" 1 "$st"
assert_contains "it explains it and says how to go on" "$out" "machine 100 is on and container 300 has nothing from NVIDIA yet"
assert_contains "turn it off and run it again" "$out" "qm shutdown 100"
assert_eq "nothing was changed in the container" "$(cat "$T_DIR/300.bare")" "$(cat "$H/pvelxc/300.conf")"
assert_eq "no hook was written" "0" "$(ls "$H/vz/snippets" 2>/dev/null | wc -l | tr -d ' ')"
rm -f "$H/qemu/100.running"
out="$(host --dry-run --share-gpu-with-vm 100 --id 300 --turn-boot vm)"
assert_contains "the plan says the container is set up completely" "$out" "the container has nothing from NVIDIA: it is set up completely"
assert_contains "and that the modules load at the boot" "$out" "the nvidia and nvidia_uvm modules are loaded when Proxmox starts"
golden proxmox-turn-one.txt "$out"
card_to_host
out="$(host --yes --share-gpu-with-vm 100 --id 300 --turn-boot vm)"; st=$?
assert_status "the machine is off: the container is set up completely" 0 "$st"
cf="$(cat "$H/pvelxc/300.conf")"
assert_contains "the control device" "$cf" "lxc.mount.entry: $H/dev/nvidiactl dev/nvidiactl none bind,optional,create=file"
assert_contains "the compute devices" "$cf" "dev/nvidia-uvm dev/nvidia-uvm none bind,optional,create=file"
assert_contains "and their tools" "$cf" "dev/nvidia-uvm-tools dev/nvidia-uvm-tools none bind,optional,create=file"
assert_contains "the card's own" "$cf" "dev/nvidia0 dev/nvidia0 none bind,optional,create=file"
assert_contains "the permission of the devices" "$cf" "lxc.cgroup2.devices.allow: c "
assert_contains "the userland of the host's version goes in" "$(cat "$CALLS")" "pct push 300"
assert_contains "and is installed" "$(cat "$CALLS")" "nvidia-installer --no-kernel-modules"
assert_contains "it checks nvidia-smi inside" "$out" "Checked: nvidia-smi inside the container sees the card"
assert_eq "the card is the host's driver's now" "nvidia" "$(basename "$(readlink "$H/sys/0000:02:00.0/driver")")"
assert_contains "the modules load when Proxmox starts" "$(cat "$H/etc/modules-load.d/veritmo-nvidia-uvm.conf")" "nvidia_uvm"
assert_contains "the numbers of the devices are written down by name, for the card the machine owns too" "$(cat "$H/etc/veritmo-lxc/300.majors")" "nvidia-uvm 510"
assert_contains "and the unit that renews them is there" "$(ls "$H/etc/systemd/system")" "veritmo-lxc-majors.service"
assert_contains "the record says it was prepared" "$(cat "$H/etc/veritmo-lxc/turn-300.conf")" "PREPARED=1"
assert_contains "and what was written is listed" "$(cat "$H/etc/veritmo-lxc/turn-300.lines")" "nvidiactl"
assert_contains "the machine's own card is untouched" "$(cat "$H/qemu/100.conf")" "hostpci0: 0000:02:00,pcie=1,x-vga=1"
assert_eq "no modprobe.d of ours" "0" "$(ls "$H/etc/modprobe.d" 2>/dev/null | wc -l | tr -d ' ')"
# undoing it takes out only what was put for this
printf 'lxc.cgroup2.devices.allow: c 226:* rwm\n' >>"$H/pvelxc/300.conf"   # something of the person's own
card_to_vm
out="$(host --stop-sharing-gpu --id 300 --yes)"; st=$?
assert_status "undoing it" 0 "$st"
cf="$(cat "$H/pvelxc/300.conf")"
assert_not_contains "the NVIDIA lines are gone" "$cf" "nvidia"
assert_contains "the person's own line stays" "$cf" "c 226:* rwm"
assert_eq "the list is gone" "no" "$([[ -e "$H/etc/veritmo-lxc/turn-300.lines" ]] && echo yes || echo no)"
assert_eq "so is the modules file" "no" "$([[ -e "$H/etc/modules-load.d/veritmo-nvidia-uvm.conf" ]] && echo yes || echo no)"
assert_eq "and the numbers written down, with their unit" "no" "$([[ -e "$H/etc/veritmo-lxc/300.majors" || -e "$H/etc/systemd/system/veritmo-lxc-majors.service" ]] && echo yes || echo no)"
assert_eq "the card is the machine's again" "vfio-pci" "$(basename "$(readlink "$H/sys/0000:02:00.0/driver")")"
assert_contains "it says what stays" "$out" "The NVIDIA userland installed inside and the host's driver stay"

# a container that brings its driver already (ProxMenux's): it is not installed twice
ONE_NVIDIA=1 HOST_DRIVER=1 fake_host; turn_ct_bare; card_to_host
out="$(CT_HAS_DRIVER=1 host --yes --share-gpu-with-vm 100 --id 300 --turn-boot keep)"; st=$?
assert_status "a container that has the driver inside" 0 "$st"
assert_contains "it says so" "$out" "the container has the NVIDIA userland already"
assert_eq "no userland was pushed" "0" "$(count '^pct push')"
assert_contains "but the devices are there" "$(cat "$H/pvelxc/300.conf")" "dev/nvidiactl"

# no driver on the host: it is offered, and the card is taken after it
ONE_NVIDIA=1 fake_host; turn_ct_bare; card_to_host
out="$(host --yes --share-gpu-with-vm 100 --id 300)"; st=$?
assert_status "no driver on the host and nothing asked for" 1 "$st"
assert_contains "it says it can install it" "$out" "Add --install-host-driver and I install it. Nothing was changed"
assert_eq "no hook was written" "0" "$(ls "$H/vz/snippets" 2>/dev/null | wc -l | tr -d ' ')"
out="$(host --yes --install-host-driver --share-gpu-with-vm 100 --id 300 --turn-boot vm)"; st=$?
assert_status "with --install-host-driver" 0 "$st"
assert_contains "the driver was installed on the host" "$(cat "$CALLS")" "run --silent --dkms"
assert_contains "the version of the driver is the one the card supports" "$out" "NVIDIA driver 580.126.09"
assert_contains "and the container is set up" "$(cat "$H/pvelxc/300.conf")" "dev/nvidiactl"
ONE_NVIDIA=1 SECURE_BOOT=1 fake_host; turn_ct_bare
out="$(host --yes --install-host-driver --share-gpu-with-vm 100 --id 300)"; st=$?
assert_status "Secure Boot on: the driver cannot be loaded" 1 "$st"
assert_contains "it says so" "$out" "with Secure Boot on the driver cannot be loaded"

# the card and the integrated one
ONE_NVIDIA=1 HOST_DRIVER=1 IGPU=1 fake_host; turn_ct_bare; card_to_host
printf 'dev0: %s/dev/dri/renderD128,gid=105\n' "$H" >>"$H/pvelxc/300.conf"
out="$(host --yes --share-gpu-with-vm 100 --id 300 --turn-boot vm)"; st=$?
assert_status "one NVIDIA card and the integrated one" 0 "$st"
assert_contains "the integrated card's device stays" "$(cat "$H/pvelxc/300.conf")" "dev0: $H/dev/dri/renderD128,gid=105"
assert_contains "and NVIDIA is set up beside it" "$(cat "$H/pvelxc/300.conf")" "dev/nvidiactl"
card_to_vm
host --stop-sharing-gpu --id 300 --yes >/dev/null
assert_contains "undoing leaves the integrated card" "$(cat "$H/pvelxc/300.conf")" "dev0: $H/dev/dri/renderD128,gid=105"
assert_not_contains "and no NVIDIA" "$(cat "$H/pvelxc/300.conf")" "nvidia"

# two NVIDIA cards, the container has none of them: only the card by turns is set up (the free one is given with --update-gpu)
HOST_DRIVER=1 fake_host; turn_ct_bare; card_to_host
out="$(host --yes --share-gpu-with-vm 100 --id 300 --turn-boot vm)"; st=$?
assert_status "two NVIDIA cards, a bare container" 0 "$st"
assert_contains "the card by turns is set up" "$(cat "$H/pvelxc/300.conf")" "dev/nvidia0 dev/nvidia0"
assert_not_contains "the free one is not given" "$(cat "$H/pvelxc/300.conf")" "nvidia1"

# the script that hands the card over, on its own
HOST_DRIVER=1 fake_host; turn_ct
host --yes --share-gpu-with-vm 100 --id 300 --turn-boot vm >/dev/null
TURN="$H/sbin/veritmo-turn"; TC="$H/etc/veritmo-lxc/turn-300.conf"
out="$("$TURN" "$TC" status 2>&1)"
assert_contains "it says who has the card" "$out" "driver vfio-pci (for the machine)"
rm -f "$H/pvelxc/300.running"
out="$("$TURN" "$TC" hook-ct 2>&1)"; st=$?
assert_status "the container's hook never stops it from starting" 0 "$st"
assert_contains "with the machine off it tries to take the card, and says it cannot" "$out" "the card did not come back to Proxmox"
: >"$H/qemu/100.running"
out="$("$TURN" "$TC" hook-ct 2>&1)"; st=$?
assert_status "with the machine on" 0 "$st"
assert_contains "Veritmo starts with the other cards" "$out" "machine 100 is on: Veritmo starts with the other cards only"
out="$("$TURN" "$TC" to-veritmo 2>&1)"; st=$?
assert_status "by hand, with the machine on, it refuses" 1 "$st"
assert_contains "it says the machine is on" "$out" "machine 100 is on: turn it off first"
rm -f "$H/qemu/100.running"
out="$("$TURN" "$TC" to-vm 2>&1)"; st=$?
assert_status "the card is already ready for the machine" 0 "$st"
assert_contains "it says so" "$out" "already ready for the machine"
# the machine's hook: the card is with the driver of Proxmox; it must be let go, and that is what the machine waits for
ln -sfn "$H/drivers/nvidia" "$H/sys/0000:02:00.0/driver"; mkdir -p "$H/proc/0000:02:00.0"; printf 'Device Minor: \t 1\n' >"$H/proc/0000:02:00.0/information"
out="$("$TURN" "$TC" hook-vm 2>&1)"; st=$?
assert_status "the card does not let go: the machine must not start" 1 "$st"
assert_contains "it says it" "$out" "the card was not let go"
assert_contains "and turned persistence mode off first" "$(cat "$CALLS")" "nvidia-smi -i 00000000:02:00.0 -pm 0"
# a process has the card open: it is not let go
mkdir -p "$H/turnproc/4242/fd"; ln -sfn "$H/dev/nvidia1" "$H/turnproc/4242/fd/3"; : >"$H/dev/nvidia1"
out="$("$TURN" "$TC" hook-vm 2>&1)"; st=$?
assert_status "the card is in use" 1 "$st"
assert_contains "it names the process" "$out" "processes 4242 are using the card"
rm -rf "$H/turnproc/4242"
# and it lets go when nothing holds it (the stub of sleep plays the driver: after a second the card is vfio-pci)
stub sleep 'ln -sfn "$H/drivers/vfio-pci" "$H/sys/0000:02:00.0/driver"'
out="$("$TURN" "$TC" hook-vm 2>&1)"; st=$?
assert_status "nothing holds it: it lets go" 0 "$st"
assert_contains "the card is ready for the machine" "$out" "the card is ready for the machine"
# the container's hook takes it back when the machine is off, and writes its number down when the container lacked it
stub sleep 'ln -sfn "$H/drivers/nvidia" "$H/sys/0000:02:00.0/driver"'
printf 'Device Minor: \t 3\n' >"$H/proc/0000:02:00.0/information"; : >"$H/dev/nvidia3"
out="$("$TURN" "$TC" hook-ct 2>&1)"; st=$?
assert_status "the card comes back for Veritmo" 0 "$st"
assert_contains "it warns the container did not have that number" "$out" "the card took number 3 and the container did not have it"
assert_contains "and writes it" "$(cat "$H/pvelxc/300.conf")" "nvidia3 dev/nvidia3 none bind,optional,create=file"
assert_contains "and remembers it to undo it" "$(cat "$TC")" "LINES=0 3"
# undoing it while Veritmo has the card: the card goes back to the machine first (the stub of sleep plays the driver again)
stub sleep 'ln -sfn "$H/drivers/vfio-pci" "$H/sys/0000:02:00.0/driver"'
out="$(host --stop-sharing-gpu --id 300 --yes)"; st=$?
assert_status "undoing it with the card in Veritmo's hands" 0 "$st"
assert_contains "it gave the card back to the machine first" "$(cat "$CALLS")" "nvidia-smi -i 00000000:02:00.0 -pm 0"
assert_eq "the machine has it as vfio-pci again" "vfio-pci" "$(basename "$(readlink "$H/sys/0000:02:00.0/driver")")"
assert_not_contains "undoing removes that line too" "$(cat "$H/pvelxc/300.conf")" "nvidia3"

cleanup_sandbox
pass_summary
