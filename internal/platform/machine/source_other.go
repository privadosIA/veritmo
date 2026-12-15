//go:build !linux && !windows && !darwin

package machine

func osEnv() env { return goEnv() }
