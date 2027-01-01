//go:build !private

package settings

// buildFields are the settings a build adds of its own: none here.
type buildFields struct{}

func (buildFields) empty() bool { return true }
