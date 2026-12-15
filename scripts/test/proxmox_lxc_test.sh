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
# NO_SUPPORT=1 (the NVIDIA page lists no 5060 Ti), POOL=1 (an LVM-thin pool with room), MISMATCH=1 (apt sources of another Debian)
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
    if [[ -n "${HOST_DRIVER:-}" ]]; then
        ln -s "$H/drivers/nvidia" "$H/sys/0000:81:00.0/driver"
        printf 'Model: \t\t NVIDIA GeForce RTX 5060 Ti\nDevice Minor: \t 1\n' >"$H/proc/0000:81:00.0/information"
        for n in nvidia1 nvidiactl nvidia-uvm nvidia-uvm-tools nvidia-modeset nvidia0; do : >"$H/dev/$n"; done
    fi
    stub nvidia-smi 'case "$*" in *driver_version*) echo 580.126.09 ;; *) echo "GPU 0: NVIDIA GeForce RTX 5060 Ti (UUID: GPU-x)" ;; esac'
    export VERITMO_LANG=en VERITMO_ETC="$H/etc" VERITMO_PVE_LXC="$H/pvelxc" VERITMO_QEMU_DIR="$H/qemu" VERITMO_SYSFS_PCI="$H/sys" VERITMO_PROC_NVIDIA="$H/proc"
    export VERITMO_EFIVAR_DIR="$H/efi" VERITMO_OS_RELEASE="$H/os-release" VERITMO_APT_DIR="$H/apt" VERITMO_KERNEL=7.0.6-2-pve VERITMO_DEV="$H/dev"
    export VERITMO_LXC_LOG="$H/veritmo-lxc.log" VERITMO_WORKDIR="$H/work" VERITMO_NVIDIA_URL=http://nvidia.test
    local t
    for t in tar gzip od ls readlink basename tr sort head tail cut wc date cp rm mkdir cat chmod; do ln -sf "$(PATH="$T_REAL_PATH" command -v "$t")" "$T_BIN/$t" 2>/dev/null || true; done
    rm -f "$T_BIN/id" "$T_BIN/stat"
    stub id 'echo 0'
    # the script is for Proxmox, which has GNU stat; elsewhere (BSD) the calls it makes are answered here
    stub stat 'real=/usr/bin/stat
if "$real" --version >/dev/null 2>&1; then exec "$real" "$@"; fi
case "$1 $2" in
  "-f -c") echo ext4 ;;
  "-c %u") exec "$real" -f %u "$3" ;;
  "-c %a") exec "$real" -f %Lp "$3" ;;
  "-c %t") echo 0 ;;
esac'
    stub lspci 'cat <<EOT
0000:00:02.0 VGA compatible controller [0300]: Intel Corporation Arrow Lake-S [Intel Graphics] [8086:7d67] (rev 06)
0000:02:00.0 VGA compatible controller [0300]: NVIDIA Corporation AD104 [GeForce RTX 4070] [10de:2786] (rev a1)
0000:81:00.0 VGA compatible controller [0300]: NVIDIA Corporation GB206 [GeForce RTX 5060 Ti] [10de:2d04] (rev a1)
0000:81:00.1 Audio device [0403]: NVIDIA Corporation GB206 High Definition Audio Controller [10de:22eb] (rev a1)
EOT'
    stub curl "NO_SUPPORT='${NO_SUPPORT:-}'"$'\n''echo "curl $*" >>"$CALLS"
out=""; url=""; head=0
while [[ $# -gt 0 ]]; do case "$1" in -o) out="$2"; shift ;; -*I*) head=1 ;; http*) url="$1" ;; esac; shift; done
case "$url" in
  http://nvidia.test/) printf "<a href='570.1/'>570.1/</a>\n<a href='580.82.07/'>580.82.07/</a>\n<a href=\"580.126.09/\">\n<a href='590.5/'>590.5/</a>\n" ;;
  */README/supportedchips.html) if [[ -n "${NO_SUPPORT:-}" ]]; then printf "<tr id=\"devid2786\">\n"; else printf "<tr id=\"devid2786\">\n<tr id=\"devid2D04\">\n<h2>legacy GPUs that are no longer supported</h2>\n<tr id=\"devid1234\">\n"; fi ;;
  *.run) [[ "$head" == 1 ]] && exit 0
         [[ -n "$out" ]] && { mkdir -p "$(dirname "$out")"; printf "#!/bin/sh\necho \"run \$*\" >>\"\$CALLS\"\nif [ \"\$1\" = --silent ]; then mkdir -p \"\$H/proc/0000:81:00.0\" \"\$H/dev\"; printf \"Device Minor: 0\\n\" >\"\$H/proc/0000:81:00.0/information\"; for n in nvidia0 nvidiactl nvidia-uvm nvidia-uvm-tools; do : >\"\$H/dev/\$n\"; done; fi\nwhile [ \$# -gt 0 ]; do if [ \"\$1\" = --target ]; then mkdir -p \"\$2\"; echo x >\"\$2/nvidia-installer\"; fi; shift; done\n" >"$out"; } ;;
  *) [[ -n "$out" ]] && echo data >"$out" ;;
esac
exit 0'
    stub pvesh 'echo 201'
    stub pvesm 'printf "Name Type Status\nlocal-lvm lvmthin active\nlocal dir active\n"'
    stub pveam 'echo "pveam $*" >>"$CALLS"; case "$1" in list) echo "local:vztmpl/ubuntu-24.04-standard_24.04-2_amd64.tar.zst 120MB";; esac'
    stub chown 'echo "chown $*" >>"$CALLS"'
    for t in modprobe nvidia-modprobe update-initramfs apt-get mkfs.ext4 mount systemctl lvcreate; do stub "$t" "echo \"$t \$*\" >>\"\$CALLS\""; done
    stub gcc 'true'; stub make 'true'; stub dkms 'true'; stub dpkg 'exit 0'
    if [[ -n "${POOL:-}" ]]; then stub lvs 'printf "  pve data twi-aotz-- 800.00 20.00\n  pve root -wi-ao---- 90.00 \n"'; fi
    stub pct 'echo "pct $*" >>"$CALLS"
case "$1" in
  status) [[ "$2" == 999 || "$2" == 150 ]] && { echo "status: running"; exit 0; }; exit 2 ;;
  exec) shift 2; [[ "$1" == -- ]] && shift
        case "$*" in
          *"service install"*) printf "Service: /etc/systemd/system/veritmo.service\nAccess token: abc123def4567890\n  (made now)\n" ;;
          "hostname -I") echo "192.168.1.77 " ;;
        esac ;;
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
assert_not_contains "no card asked, no cards listed" "$out" "NVIDIA cards"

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
assert_contains "the device group is allowed" "$conf" "lxc.cgroup2.devices.allow: c 0:* rwm"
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
refused "an unknown card kind" "auto, nvidia or none" --gpu amd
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
assert_contains "how to manage it, with the token" "$out" "http://192.168.1.77:4666/setup/?t=abc123def4567890"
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
assert_contains "the SMB folder uses a credentials file and the container's root uid" "$out" "//nas/media /mnt/veritmo-nas/media cifs credentials="
assert_contains "and it gives the container's root the files" "$out" "uid=100000,gid=100000"
assert_contains "the NFS folder is mounted in the container" "$out" "-mp0 /mnt/veritmo-nas/models,mp=/mnt/veritmo-models"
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
assert_contains "the login banner" "$(cat "$CALLS")" "00-veritmo"
assert_contains "the two pages at the end" "$out" "Install and manage:"
out="$(host --yes --id 221 --storage local-lvm --gpu none --release v0.2.0)"
assert_contains "with no password given one is made and said once" "$out" "I made it; change it with passwd"

# the windows: a stub whiptail that answers from a queue (a line per window that asks)
fake_host
stub whiptail 'args="$*"
case "$args" in *--msgbox*) exit 0 ;; esac
line="$(head -n1 "$ANSWERS")"; sed -i.bak 1d "$ANSWERS"; rm -f "$ANSWERS.bak"
[[ "$line" == CANCEL ]] && exit 1
case "$args" in *--yesno*) [[ "$line" == Y ]]; exit ;; esac
printf "%s" "$line" >&2'
export ANSWERS="$T_DIR/answers"
printf '%s\n' quick local-lvm s3cret s3cret user ana "" static 192.168.1.60/24 192.168.1.1 N choose nfs nas /volume1/vm inside >"$ANSWERS"
out="$(VERITMO_FORCE_INTERACTIVE=1 host --dry-run --id 230 --gpu none)"; st=$?
assert_status "the windows, quick mode" 0 "$st"
assert_contains "the fixed address chosen in a window" "$out" "ip=192.168.1.60/24,gw=192.168.1.1"
assert_contains "SSH turned on in a window" "$out" "openssh-server"
assert_contains "the storage chosen in a window" "$out" "rootfs local-lvm:16"
assert_contains "the user chosen in a window" "$out" "useradd -m -s /bin/bash -G sudo ana"
assert_contains "the window asked about starting with the host, and it was a no" "$out" "does not start with the host"
assert_contains "the NAS chosen in a window" "$out" "nas:/volume1/vm"
assert_contains "the media stay inside the container" "$out" "-mp0 /mnt/veritmo-nas/models"
assert_not_contains "and only one folder is mounted" "$out" "-mp1"
printf '%s\n' quick local-lvm s3cret s3cret key "ssh-ed25519 AAAAB3Nzatest me@x" dhcp N inside >"$ANSWERS"
out="$(VERITMO_FORCE_INTERACTIVE=1 host --dry-run --id 231 --gpu none)"; st=$?
assert_status "the windows, SSH with a key" 0 "$st"
assert_contains "the key goes to root" "$out" "/root/.ssh/authorized_keys"
assert_not_contains "no user was made" "$out" "useradd"
assert_not_contains "root has no password login" "$out" "PermitRootLogin yes"
printf 'CANCEL\n' >"$ANSWERS"
out="$(VERITMO_FORCE_INTERACTIVE=1 host --dry-run --id 230 --storage local-lvm --gpu none)"; st=$?
assert_status "cancelling a window" 0 "$st"
assert_contains "changes nothing" "$out" "Nothing was changed."
assert_eq "and creates nothing" "0" "$(count '^pct create')"

# --- the volume of an earlier run is used again, never made twice ---------------------------------------------------------------------------------------------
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
unset VERITMO_PROC_MOUNTS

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

cleanup_sandbox
pass_summary
