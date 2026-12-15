//go:build linux

package machine

import "veritmo/internal/platform/runner"

func osEnv() env {
	e := goEnv()
	e.FS = osFS{}
	e.Run = runner.NewExecRunner()
	e.HasVulkan = func() bool {
		return anyFile("/usr/lib/libvulkan.so.1", "/usr/lib64/libvulkan.so.1", "/usr/lib/x86_64-linux-gnu/libvulkan.so.1",
			"/usr/lib/aarch64-linux-gnu/libvulkan.so.1", "/lib/x86_64-linux-gnu/libvulkan.so.1")
	}
	return e
}
