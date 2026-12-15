// Command testreport reads the output of `go test -json` on its standard input and prints what a person needs to read in a CI log: how many
// tests passed, failed and were skipped, each failed test with its own output (a plain `go test -v` mixes the lines of tests that run at the same
// time, so a message lands under the wrong name), and the reasons for skipping with how many tests gave each one.
//
// It is a tool of the repository (the Windows trial uses it), not part of veritmo.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

type event struct {
	Action  string
	Package string
	Test    string
	Output  string
}

type key struct{ pkg, test string }

func main() {
	out := map[key][]string{}
	result := map[key]string{}
	var pkgFail []string
	pkgOutput := map[string][]string{}

	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var e event
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue // a line that is not an event (the build's own messages)
		}
		k := key{e.Package, e.Test}
		switch e.Action {
		case "output":
			if e.Test == "" {
				pkgOutput[e.Package] = append(pkgOutput[e.Package], e.Output)
			} else {
				out[k] = append(out[k], e.Output)
			}
		case "pass", "fail", "skip":
			if e.Test == "" {
				if e.Action == "fail" {
					pkgFail = append(pkgFail, e.Package)
				}
			} else {
				result[k] = e.Action
			}
		}
	}

	var failed []key
	counts := map[string]int{}
	skipWhy := map[string]int{}
	for k, r := range result {
		counts[r]++
		switch r {
		case "fail":
			failed = append(failed, k)
		case "skip":
			if why := skipReason(out[k]); why != "" {
				skipWhy[why]++
			}
		}
	}
	sort.Slice(failed, func(i, j int) bool {
		if failed[i].pkg != failed[j].pkg {
			return failed[i].pkg < failed[j].pkg
		}
		return failed[i].test < failed[j].test
	})

	fmt.Printf("tests: %d passed, %d failed, %d skipped\n", counts["pass"], counts["fail"], counts["skip"])
	sort.Strings(pkgFail)
	fmt.Printf("packages that fail: %d\n", len(pkgFail))
	for _, p := range pkgFail {
		fmt.Println("  ", strings.TrimPrefix(p, "veritmo/"))
	}

	fmt.Println("\n::group::Failed tests, each with its own output")
	for _, k := range failed {
		if strings.Contains(k.test, "/") && result[key{k.pkg, strings.SplitN(k.test, "/", 2)[0]}] == "fail" {
			continue // a subtest of a test that is listed: its parent prints it
		}
		fmt.Printf("\nFAIL %s %s\n", strings.TrimPrefix(k.pkg, "veritmo/"), k.test)
		for _, l := range out[k] {
			l = strings.TrimRight(l, "\r\n")
			if l == "" || strings.HasPrefix(l, "=== ") || strings.HasPrefix(strings.TrimSpace(l), "--- ") {
				continue
			}
			if len(l) > 500 {
				l = l[:500] + "..."
			}
			fmt.Println("   ", l)
		}
	}
	fmt.Println("::endgroup::")

	// a package that failed without a failed test (a build error, a panic, a timeout)
	for _, p := range pkgFail {
		hasTest := false
		for _, k := range failed {
			if k.pkg == p {
				hasTest = true
				break
			}
		}
		if !hasTest {
			fmt.Printf("\nPACKAGE %s failed with no failed test:\n", p)
			for _, l := range pkgOutput[p] {
				fmt.Print("    ", l)
			}
		}
	}

	fmt.Println("\n::group::Why tests were skipped (reason: tests)")
	type kv struct {
		why string
		n   int
	}
	var list []kv
	for w, n := range skipWhy {
		list = append(list, kv{w, n})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].n > list[j].n })
	for _, e := range list {
		fmt.Printf("%5d  %s\n", e.n, e.why)
	}
	fmt.Println("::endgroup::")

	if counts["fail"] > 0 || len(pkgFail) > 0 {
		os.Exit(1)
	}
}

// skipReason is the message a test gave to t.Skip: the line of its output that follows "file.go:12: ".
func skipReason(lines []string) string {
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if i := strings.Index(l, ".go:"); i > 0 {
			if j := strings.Index(l[i:], ": "); j > 0 {
				return strings.TrimSpace(l[i+j+2:])
			}
		}
	}
	return ""
}
