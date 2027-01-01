package reason

import (
	"errors"
	"fmt"
	"syscall"
	"testing"
)

// A full disk has its code whether the system says it or a program prints it; a coded error keeps its own.
func TestOf_AFullDisk(t *testing.T) {
	for _, err := range []error{
		fmt.Errorf("write out.mp4: %w", syscall.ENOSPC),
		errors.New("ffmpeg: exit status 1 (stderr: av_interleaved_write_frame(): No space left on device)"),
	} {
		if code, _ := Of(err); code != DiskFull {
			t.Errorf("%v: %q", err, code)
		}
	}
	if code, _ := Of(errors.New("sd: exit status 1 (stderr: CUDA out of memory)")); code != Memory {
		t.Errorf("a card out of memory: %q", code)
	}
	if code, _ := Of(New("file_unreadable", nil, syscall.ENOSPC)); code != "file_unreadable" {
		t.Errorf("a coded error: %q", code)
	}
	if code, _ := Of(errors.New("something else")); code != "" {
		t.Errorf("another: %q", code)
	}
}
