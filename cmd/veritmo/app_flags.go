package main

// app_flags.go: what `veritmo setup` and `veritmo serve` offer to the desktop app that starts them as a child process (openspec add-desktop-app): the address
// they listen on as one line of JSON, and to end when the app that started them disappears.

import (
	"encoding/json"
	"io"
	"net"
	"net/url"
	"time"

	"veritmo/internal/platform/proc"
)

// addressJSON is the one line `--print-address-json` writes once the program listens: {"url": "http://127.0.0.1:53121/?t=<token>"}. The host is one a browser
// can use (a program that listens on every interface is reached on the loopback address), and the token goes in the address when there is one.
func addressJSON(addr net.Addr, token string) string {
	host, port := "127.0.0.1", ""
	if h, p, err := net.SplitHostPort(addr.String()); err == nil {
		port = p
		if ip := net.ParseIP(h); h != "" && ip != nil && !ip.IsUnspecified() {
			host = h
		}
	}
	u := "http://" + net.JoinHostPort(host, port) + "/"
	if token != "" {
		u += "?t=" + url.QueryEscape(token)
	}
	return urlJSON(u)
}

func urlJSON(u string) string {
	b, _ := json.Marshal(map[string]string{"url": u})
	return string(b)
}

// printAddressJSON writes the line of addressJSON.
func printAddressJSON(w io.Writer, addr net.Addr, token string) {
	_, _ = io.WriteString(w, addressJSON(addr, token)+"\n")
}

// printURLJSON is the same for an address that is already written as a URL (the setup page's, which has its token in it).
func printURLJSON(w io.Writer, u string) { _, _ = io.WriteString(w, urlJSON(u)+"\n") }

// watchParent calls gone once the process pid does not exist any more (checked every few seconds). It returns when gone has been called or stop is closed.
// pid 0 or less is no parent: it never calls.
func watchParent(pid int, every time.Duration, stop <-chan struct{}, gone func()) {
	watchParentWith(func() bool { return proc.Alive(pid) }, pid, every, stop, gone)
}

func watchParentWith(alive func() bool, pid int, every time.Duration, stop <-chan struct{}, gone func()) {
	if pid <= 0 {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			if !alive() {
				gone()
				return
			}
		}
	}
}
