package api

import (
	"context"
	"testing"

	"veritmo/internal/assistant/llm"
	"veritmo/internal/platform/settings"
)

// The age check of a description is a local model, whatever provider describes: describing waits for a run even with a remote one.
func TestDescribingAlwaysNeedsLocalMemory(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	ctx := llm.WithProvider(context.Background(), "a-remote-provider")
	for _, task := range []string{settings.TaskDescribeImage, settings.TaskDescribeVideo} {
		if !NeedsLocalMemory(ctx, task) {
			t.Errorf("%s must wait for a run in progress", task)
		}
	}
}
