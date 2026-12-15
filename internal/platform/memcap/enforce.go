package memcap

import "flag"

// inTest is true in a test binary: a test must never re-execute itself or put itself in a job with a limit.
func inTest() bool { return flag.Lookup("test.v") != nil }

// Enforce applies the limit to this program and what it starts, and returns a line telling what was done (or why nothing was). On Linux
// it may not return: the program replaces itself with the same command under systemd-run. args are the command line to repeat
// (os.Args[1:]).
func Enforce(limit uint64, args []string) (string, error) {
	if inTest() {
		return "", nil
	}
	return enforce(limit, args)
}
