package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every service of this repository listens on this machine only unless told otherwise (openspec service-listening).
// It walks dotnet/ for projects that serve HTTP, so that a new service is held to it from its first day: it compiles in
// the one guard, asks it before listening, and no code nor script of it has an open address as a default.
func TestEveryServiceListensOnThisMachine(t *testing.T) {
	root := filepath.Join("..", "..", "dotnet")
	if _, err := os.Stat(root); err != nil {
		t.Skip("the public repository has no dotnet/")
	}
	var services []string
	walk(t, root, func(path string) {
		if strings.HasSuffix(path, ".csproj") && strings.Contains(read(t, path), `Sdk="Microsoft.NET.Sdk.Web"`) {
			services = append(services, path)
		}
	})
	if len(services) < 7 {
		t.Fatalf("found %d services, there are at least 7: %v", len(services), services)
	}
	// an address open to the network written as what a program or a script takes when nothing is said
	open := regexp.MustCompile(`(https?://(0\.0\.0\.0|\*|\+|\[::\])[:"/{])|(:-0\.0\.0\.0)|(Text\([^)]*"0\.0\.0\.0"\))|(Host = "0\.0\.0\.0")|(ListenAnyIP)`)
	comment := regexp.MustCompile(`(?m)^\s*(//|#).*$`)
	for _, project := range services {
		dir := filepath.Dir(project)
		if !strings.Contains(read(t, project), `service-common\Listening.cs`) {
			t.Errorf("%s does not compile in dotnet/service-common/Listening.cs", project)
		}
		asks := false
		walk(t, dir, func(path string) {
			if strings.HasSuffix(path, ".cs") || strings.HasSuffix(path, ".json") {
				code := comment.ReplaceAllString(read(t, path), "")
				asks = asks || strings.Contains(code, "Listening.Refusal(") || strings.Contains(code, "Listening.IsLoopbackUrl(")
				if found := open.FindString(code); found != "" {
					t.Errorf("%s: %q: a service listens on this machine unless told otherwise", path, found)
				}
			}
		})
		if !asks {
			t.Errorf("%s never asks Listening whether it may listen where it is told", dir)
		}
	}
	walk(t, root, func(path string) {
		if strings.HasSuffix(path, ".sh") {
			if found := open.FindString(comment.ReplaceAllString(read(t, path), "")); found != "" {
				t.Errorf("%s: %q", path, found)
			}
		}
	})
}

// The containers listen on every interface inside themselves; what keeps them local is that compose publishes each port
// on this machine unless BIND says otherwise.
func TestEveryPublishedPortIsLocalByDefault(t *testing.T) {
	port := regexp.MustCompile(`(?m)^\s*-\s*"?([^"\n]*:[^"\n]*:[0-9]+)"?\s*$`)
	files, err := filepath.Glob(filepath.Join("..", "..", "compose*.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatal("no compose files", err)
	}
	for _, f := range files {
		lines := strings.Split(read(t, f), "\n")
		inPorts := false
		for _, line := range lines {
			switch trimmed := strings.TrimSpace(line); {
			case trimmed == "ports:":
				inPorts = true
			case inPorts && strings.HasPrefix(trimmed, "-"):
				if m := port.FindStringSubmatch(line); m == nil || !strings.HasPrefix(m[1], "${BIND:-127.0.0.1}:") {
					t.Errorf("%s: a published port that is not local by default: %s", f, trimmed)
				}
			case trimmed != "" && !strings.HasPrefix(trimmed, "#"):
				inPorts = false
			}
		}
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// walk calls f with every file under dir that is source, not what a build left.
func walk(t *testing.T, dir string, f func(path string)) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == "bin" || n == "obj" || n == "tests" {
				return filepath.SkipDir
			}
			return nil
		}
		f(p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
