//go:build !private

package settingsdb

import "veritmo/internal/platform/settings"

// What the public build has of its own to import and to round-trip: nothing.
const (
	legacyExtra      = ""
	buildSettingRows = 0
)

func addBuildSettings(*settings.File) {}
