package memcap

import (
	"os"
	"testing"
)

func TestParse(t *testing.T) {
	const gb = 1 << 30
	for _, c := range []struct {
		spec  string
		total uint64
		want  uint64
		off   bool
		bad   bool
	}{
		{"", 64 * gb, 54*gb + gb*4/10, false, false}, // 85% of 64 GB
		{"85%", 32 * gb, 32 * gb * 85 / 100, false, false},
		{"50%", 16 * gb, 8 * gb, false, false},
		{"24G", 64 * gb, 24 * gb, false, false},
		{"24g", 0, 24 * gb, false, false},
		{"24GB", 0, 24 * gb, false, false},
		{"24GiB", 0, 24 * gb, false, false},
		{"52000M", 0, 52000 << 20, false, false},
		{"1.5G", 0, 3 * gb / 2, false, false},
		{"68719476736", 0, 64 * gb, false, false},
		{"85%", 0, 24 * gb, false, false}, // RAM unknown: 24 GB, like serve.sh
		{"0", 0, 0, true, false},
		{"off", 0, 0, true, false},
		{"none", 0, 0, true, false},
		{"OFF", 0, 0, true, false},
		{"0%", gb, 0, false, true},
		{"101%", gb, 0, false, true},
		{"lots", 0, 0, false, true},
		{"-4G", 0, 0, false, true},
		{"10M", 0, 0, false, true}, // would not start
	} {
		got, off, err := Parse(c.spec, c.total)
		if c.bad {
			if err == nil {
				t.Errorf("Parse(%q) should fail, got %d", c.spec, got)
			}
			continue
		}
		if err != nil || off != c.off || (!off && (got < c.want-gb/100 || got > c.want+gb/100)) {
			t.Errorf("Parse(%q, %d) = %d, off %v, %v; want %d, off %v", c.spec, c.total, got, off, err, c.want, c.off)
		}
	}
}

func TestSize(t *testing.T) {
	if got := Size(24 << 30); got != "24.0 GB" {
		t.Errorf("Size = %q", got)
	}
	if got := Size(512 << 20); got != "512 MB" {
		t.Errorf("Size = %q", got)
	}
}

// the real thing never runs in a test: it would re-execute the test binary or put it in a job with a limit
func TestEnforceDoesNothingInATest(t *testing.T) {
	msg, err := Enforce(1<<30, os.Args[1:])
	if err != nil || msg != "" {
		t.Errorf("Enforce in a test = %q, %v", msg, err)
	}
}
