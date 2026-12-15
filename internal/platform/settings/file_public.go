//go:build !private

package settings

// buildFields are the settings only some editions have: none in the public one.
type buildFields struct{}

func (buildFields) empty() bool { return true }
