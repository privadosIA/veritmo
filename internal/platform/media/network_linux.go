package media

import (
	"syscall"

	"veritmo/internal/platform/legacyname"
)

// IsNetwork says whether the folder is one of another machine (NFS or SMB). VERITMO_LOCAL_TMP=1 or 0 says it instead.
func IsNetwork(dir string) bool {
	switch legacyname.Getenv("LOCAL_TMP") {
	case "1":
		return true
	case "0":
		return false
	}
	var st syscall.Statfs_t
	if err := answering(dir, func() error { return syscall.Statfs(dir, &st) }); err != nil {
		return false
	}
	switch uint32(st.Type) {
	case 0x6969, 0xff534d42, 0xfe534d42, 0x517b: // NFS, CIFS, SMB2, SMB
		return true
	}
	return false
}
