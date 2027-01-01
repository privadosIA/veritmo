package main

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"os/user"

	"veritmo/internal/platform/tty"
	"veritmo/internal/service"
)

// outputIsTerminal says whether what is written to w is seen by a person at a terminal. A variable so that the tests can say it is.
var outputIsTerminal = func(w io.Writer) bool { return tty.IsTerminal(w) }

// whereIsTheKey is the line that tells where to find the access key that was left out of a log: the environment file of the service when it is the one that
// holds it, and otherwise the places a key given by hand comes from.
func whereIsTheKey(tok string) string {
	system := os.Geteuid() == 0
	home := ""
	if cur, err := user.Current(); err == nil {
		home = cur.HomeDir
	}
	if _, env := service.Paths("", system, home); tok != "" && service.ReadToken(env) == tok {
		return fmt.Sprintf("It is in %s (only its owner can read it); `veritmo service token` shows it in a terminal, and `veritmo service token --new` changes it.", env)
	}
	return "It is the one given with --token, VERITMO_TOKEN or VERITMO_TOKEN_FILE; for a service, `veritmo service token` shows it in a terminal."
}

// pageToPrint is the address of a page as it may be written to w: with the key of the page in it (?t=) only when w is a terminal or the caller asked for it
// (the dashboard reads the address from a pipe). Otherwise the key is left out and the line says so: the browser that is opened takes it from its own copy, and
// a log (veritmo.log of an icon, a pipe to a file) is never a place for it.
func pageToPrint(page string, w io.Writer, force bool) string {
	if force || outputIsTerminal(w) {
		return page
	}
	u, err := url.Parse(page)
	if err != nil || u.Query().Get("t") == "" {
		return page
	}
	q := u.Query()
	q.Del("t")
	u.RawQuery = q.Encode()
	return u.String() + "  (the key of the page is not written here, because this output is not a terminal; `veritmo setup --status` in a terminal shows it)"
}
