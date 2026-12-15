//go:build !linux && !darwin && !windows

package machine

import "errors"

// Memory is not available on this system.
func Memory() (total, available uint64, err error) {
	return 0, 0, errors.New("memory figures are not available on this system")
}

// CPU returns the number of logical cores; the model is not read on this system.
func CPU() (model string, cores int) { return "", goEnv().Cores }
