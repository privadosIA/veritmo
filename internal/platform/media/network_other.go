//go:build !linux

package media

import "veritmo/internal/platform/legacyname"

// IsNetwork says whether the folder is one of another machine; only Linux looks, elsewhere VERITMO_LOCAL_TMP=1 says it.
func IsNetwork(string) bool { return legacyname.Getenv("LOCAL_TMP") == "1" }
