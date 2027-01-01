// Package gatetest is for the tests that run engines with fake programs and fake files, and are not about the age check: a gate that lets everything
// through without looking. Nothing outside a test may import it (internal/architecture checks it).
package gatetest

import (
	"context"

	"veritmo/internal/platform/agegate"
)

// Install makes the gate of the process one that lets everything through; the returned function undoes it.
func Install() (release func()) { return agegate.Install(&agegate.Gate{Trusting: true}) }

// Everything is a Cleared that covers any file, for a test that calls an engine by itself.
func Everything() agegate.Cleared {
	c, err := (&agegate.Gate{Trusting: true}).Files(context.Background())
	if err != nil {
		panic(err)
	}
	return c
}
