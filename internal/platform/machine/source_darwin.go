//go:build darwin

package machine

import "veritmo/internal/platform/runner"

func osEnv() env {
	e := goEnv()
	e.FS = osFS{}
	e.Run = runner.NewExecRunner()
	return e
}
