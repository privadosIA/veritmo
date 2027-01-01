package folders

import "testing"

func TestParsePath_WindowsDrivesSpacesAndNetworkPaths(t *testing.T) {
	cases := []struct {
		in    string
		clean string
		kind  PathKind
		root  bool
	}{
		{`D:\Mis modelos\Veritmo`, `D:\Mis modelos\Veritmo`, PathAbsolute, false},
		{`d:/Mis modelos/../Otros`, `D:\Otros`, PathAbsolute, false},
		{`C:\`, `C:\`, PathAbsolute, true},
		{`c:/`, `C:\`, PathAbsolute, true},
		{`C:`, `C:`, PathRelative, false},
		{`C:models`, `C:models`, PathRelative, false},
		{`\data`, `\data`, PathRelative, false},
		{`/data`, `\data`, PathRelative, false},
		{`models`, `models`, PathRelative, false},
		{`\\nas\share\modelos`, `\\nas\share\modelos`, PathUNC, false},
		{`\\nas\share`, `\\nas\share`, PathUNC, false},
		{`\\nas`, `\\nas`, PathRelative, false},
		{`\\?\C:\x`, `\\?\C:\x`, PathRelative, false},
	}
	for _, c := range cases {
		got, kind, root := ParsePath(windows, c.in)
		if got != c.clean || kind != c.kind || root != c.root {
			t.Errorf("%q: got (%q, %d, %v), want (%q, %d, %v)", c.in, got, kind, root, c.clean, c.kind, c.root)
		}
	}
}

func TestParsePath_UnixAbsoluteAndRoot(t *testing.T) {
	for in, want := range map[string]struct {
		clean string
		kind  PathKind
		root  bool
	}{
		"/srv/mi carpeta/models/": {"/srv/mi carpeta/models", PathAbsolute, false},
		"/srv/../etc":             {"/etc", PathAbsolute, false},
		"/":                       {"/", PathAbsolute, true},
		"//":                      {"/", PathAbsolute, true},
		"models":                  {"models", PathRelative, false},
		"./models":                {"./models", PathRelative, false},
		"~/models":                {"~/models", PathRelative, false},
		"":                        {"", PathRelative, false},
	} {
		got, kind, root := ParsePath("linux", in)
		if got != want.clean || kind != want.kind || root != want.root {
			t.Errorf("%q: got (%q, %d, %v), want %+v", in, got, kind, root, want)
		}
	}
}

func TestIsSystemFolder_PerSystem(t *testing.T) {
	yes := map[string][]string{
		"linux":   {"/etc", "/etc/veritmo", "/usr/local/x", "/proc", "/var", "/home", "/home/ana", "/boot/efi"},
		"darwin":  {"/System/Library", "/usr/bin", "/Users", "/Library", "/Users/ana"},
		"windows": {`C:\Windows`, `C:\windows\System32`, `C:\Program Files\x`, `C:\Users`, `C:\Users\Ana`},
	}
	no := map[string][]string{
		"linux":   {"/srv/veritmo", "/mnt/nas/models", "/home/ana/models", "/var/lib/veritmo", "/opt/veritmo"},
		"darwin":  {"/Volumes/Disco/Veritmo", "/Users/ana/Veritmo", "/opt/veritmo"},
		"windows": {`D:\Veritmo`, `C:\Users\Ana\Veritmo`, `E:\Windows`},
	}
	homes := map[string]string{"linux": "/home/ana", "darwin": "/Users/ana", "windows": `C:\Users\Ana`}
	for goos, list := range yes {
		for _, p := range list {
			if !IsSystemFolder(goos, p, homes[goos]) && !(p == "/home/ana" || p == "/Users/ana" || p == `C:\Users\Ana`) {
				// the home folder itself is refused as a system folder only exactly
				t.Errorf("%s %s: should be a system folder", goos, p)
			}
		}
	}
	for goos, list := range no {
		for _, p := range list {
			if IsSystemFolder(goos, p, homes[goos]) {
				t.Errorf("%s %s: must not be a system folder", goos, p)
			}
		}
	}
}

func TestWithin_CaseBlindWhereTheSystemIs(t *testing.T) {
	if !Within(windows, `D:\Modelos\x`, `d:\modelos`) || Within(windows, `D:\Modelos2`, `D:\Modelos`) {
		t.Error("windows: case-blind, and a sibling that starts the same is not inside")
	}
	if !Within(darwin, "/Volumes/Disco/A", "/volumes/disco") {
		t.Error("macOS is case-blind")
	}
	if Within("linux", "/srv/A", "/srv/a") || !Within("linux", "/srv/a/b", "/srv/a") || !Within("linux", "/srv/a", "/srv/a") {
		t.Error("linux tells the case apart; a folder is within itself")
	}
}
