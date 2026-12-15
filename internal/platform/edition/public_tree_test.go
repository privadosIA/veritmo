package edition

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// This test looks at the whole public text of the tree: what scripts/sync-public.sh exports, with the private markers cut, and the Go files that are
// built without the `private` tag. It runs in the private tree (where it skips what the sync leaves out) and in the exported tree (where nothing is
// left to skip), so a mention that slips in stops the sync before it commits.

const neverExportedList = "scripts/never-exported.txt"

// compressorWords are the words of the compression service, which only the private edition may say. They are spelled in pieces so that this file,
// part of the public tree, does not say them itself.
var compressorWords = regexp.MustCompile("(?i)ctx" + "press|llm" + "lingua")

// neverExported reads the patterns of the files the sync never exports; the exported tree does not have the list and needs none.
func neverExported(t *testing.T, root string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, neverExportedList))
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return out
}

// isNeverExported says whether a file, or a folder it is in, matches one of the patterns.
func isNeverExported(rel string, patterns []string) bool {
	parts := strings.Split(rel, "/")
	for i := range parts {
		prefix := strings.Join(parts[:i+1], "/")
		for _, p := range patterns {
			if ok, _ := path.Match(p, prefix); ok {
				return true
			}
		}
	}
	return false
}

// treeFiles lists the files that make up the tree: the tracked and the new ones that are not ignored when it is a git checkout, else every source file.
func treeFiles(t *testing.T, root string) []string {
	t.Helper()
	if exists(root, ".git") {
		cmd := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
		if out, err := cmd.Output(); err == nil {
			var files []string
			for _, f := range bytes.Split(out, []byte{0}) {
				if len(f) > 0 && exists(root, string(f)) {
					files = append(files, string(f))
				}
			}
			return files
		}
	}
	var files []string
	walk(t, root, func(rel string) { files = append(files, rel) })
	return files
}

// hashMarked are the files whose `#` markers the sync cuts (step 3a of the script): the Compose files, the environment example, the Dockerfile and its
// ignore file, deploy/compose/, the init script of the stack and the description of the API.
func hashMarked(rel string) bool {
	switch path.Base(rel) {
	case "compose.yaml", "compose.services.yaml", ".env.example", "Dockerfile", ".dockerignore":
		return true
	}
	return strings.HasPrefix(rel, "deploy/compose/") || rel == "scripts/compose-init.sh" || rel == "internal/server/openapi.yaml"
}

// publicTreeMentions lists "file:line: word" for every mention of the compression service in the public text of the tree at root.
func publicTreeMentions(t *testing.T, root string) []string {
	t.Helper()
	patterns := neverExported(t, root)
	private := map[string]bool{}
	if exists(root, privateList) {
		private = readList(t, root)
	}
	var found []string
	for _, rel := range treeFiles(t, root) {
		if private[rel] || isNeverExported(rel, patterns) || skipped(rel) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil || len(b) > 4<<20 || bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 {
			continue // not a text file
		}
		text := string(b)
		switch {
		case strings.HasSuffix(rel, ".go"):
			if strings.HasPrefix(strings.TrimSpace(text), "//go:build private") {
				continue
			}
		case strings.HasSuffix(rel, ".md"), hashMarked(rel):
			text = publicText(t, rel, text)
		}
		for i, line := range strings.Split(text, "\n") {
			if m := compressorWords.FindString(line); m != "" {
				found = append(found, fmt.Sprintf("%s:%d: %s", rel, i+1, m))
			}
		}
	}
	sort.Strings(found)
	return found
}

// skipped are the folders of the tree that are neither source nor exported.
func skipped(rel string) bool {
	for d := range skipDirs {
		if strings.HasPrefix(rel, d+"/") || strings.Contains(rel, "/"+d+"/") {
			return true
		}
	}
	return false
}

func TestPublicTextNamesNoCompressionService(t *testing.T) {
	for _, m := range publicTreeMentions(t, repoRoot(t)) {
		t.Errorf("the public text names the compression service: %s (put it inside the private markers, or in a private file)", m)
	}
}

// A stray mention is reported with its file and line; the same words inside the private markers, in a private file or in a file that is never exported
// are not.
func TestPublicTextGuardFindsAStrayMention(t *testing.T) {
	root := t.TempDir()
	word := "ctx" + "press"
	write := func(rel, text string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module x\n")
	write("scripts/never-exported.txt", "# a comment\nopenspec/changes/make-"+word+"-private\n")
	write("scripts/private-files.txt", "internal/a/private.go\nscripts/never-exported.txt\n")
	write("docs/stray.md", "one\ntwo\nThe "+word+" service shrinks text.\n")
	write("docs/marked.md", "one\n<!-- private:start -->\n"+word+" here\n<!-- private:end -->\nand <!--[private]-->"+word+"<!--[/private]--> there\n")
	write("internal/a/private.go", "package a\n// "+word+"\n")
	write("internal/a/tagged.go", "//go:build private\n\npackage a\n// "+word+"\n")
	write("internal/a/public.go", "package a\n\n// the "+word+" client\n")
	write("openspec/changes/make-"+word+"-private/proposal.md", word+"\n")
	write("internal/server/openapi.yaml", "paths:\n  # private:start\n  /api/settings/"+word+": {}\n  # private:end\n")
	got := strings.Join(publicTreeMentions(t, root), "\n")
	want := "docs/stray.md:3: " + word + "\ninternal/a/public.go:3: " + word
	if got != want {
		t.Errorf("mentions:\n%s\nwant:\n%s", got, want)
	}
}
