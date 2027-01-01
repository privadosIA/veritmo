package folders

import (
	"strings"
	"testing"
)

func TestMounts_AnExpectedDiskThatIsNotMountedIsDetected(t *testing.T) {
	m := Mounts{Mounted: map[string]bool{}, Expected: map[string]bool{}}
	ParseMountinfo(strings.NewReader("36 1 8:1 / / rw - ext4 /dev/sda1 rw\n40 36 0:35 / /mnt/Mis\\040modelos rw - nfs4 nas:/m rw\n"), m.Mounted)
	ParseFstab(strings.NewReader("# c\nnas:/m /mnt/Mis\\040modelos nfs defaults 0 0\nnas:/p /mnt/proyectos nfs defaults 0 0\nUUID=x none swap sw 0 0\n"), m.Expected)
	if !m.Mounted["/mnt/Mis modelos"] || !m.Expected["/mnt/proyectos"] {
		t.Fatalf("the tables were not read: %+v", m)
	}
	if mp, off := m.NotMounted("/mnt/proyectos/projects"); !off || mp != "/mnt/proyectos" {
		t.Errorf("a folder under a disk that is not mounted: %q %v", mp, off)
	}
	if _, off := m.NotMounted("/mnt/Mis modelos/veritmo"); off {
		t.Error("a mounted disk is not missing")
	}
	if _, off := m.NotMounted("/srv/x"); off {
		t.Error("a folder on no expected mount is fine")
	}
	if !m.OnRootOnly("/srv/x") || m.OnRootOnly("/mnt/Mis modelos/x") {
		t.Error("only what is on the root disk is on the root disk")
	}
}

func TestMounts_MacVolumeThatIsNotMounted(t *testing.T) {
	m := Mounts{Mounted: map[string]bool{}, Expected: map[string]bool{}, Volumes: "/Volumes"}
	ParseMacMount("/dev/disk3s1s1 on / (apfs, sealed, local, read-only, journaled)\n//ana@nas._smb._tcp.local/Datos on /Volumes/Datos (smbfs, nodev, nosuid, mounted by ana)\n", m.Mounted)
	if !m.Mounted["/Volumes/Datos"] {
		t.Fatalf("the mount output was not read: %v", m.Mounted)
	}
	if mp, off := m.NotMounted("/Volumes/Otro/Veritmo"); !off || mp != "/Volumes/Otro" {
		t.Errorf("a volume that is not mounted: %q %v", mp, off)
	}
	if _, off := m.NotMounted("/Volumes/Datos/Veritmo"); off {
		t.Error("a mounted volume is there")
	}
}
