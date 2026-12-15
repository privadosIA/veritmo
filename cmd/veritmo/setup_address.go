package main

import (
	"net"
	"net/url"
	"strings"
)

// setupAddress is the address of the setup page that `veritmo serve` prints, written so that it opens as printed: a host a browser can use (the machine's address
// on the network when the server listens on every interface, the first --allowed-host when one is named) and the access token in it when the server has one
// (the page asks for it, and takes it from ?t=). lan gives the address of this machine on the network ("" when it cannot be told).
func setupAddress(listen, token string, allowedHosts []string, lan func() string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		host, port = listen, ""
	}
	name := ""
	for _, h := range allowedHosts {
		for _, one := range strings.Split(h, ",") {
			if one = strings.TrimSpace(one); one != "" && name == "" {
				name = one
			}
		}
	}
	switch {
	case name != "": // the name the person gave: it is the one the server answers to (a port written with it is kept)
		if _, _, err := net.SplitHostPort(name); err != nil && port != "" {
			name = net.JoinHostPort(strings.Trim(name, "[]"), port)
		}
	case host == "" || host == "0.0.0.0" || host == "::" || host == "[::]": // every interface: the loopback address would not do from another machine
		h := ""
		if lan != nil {
			h = lan()
		}
		if h == "" {
			h = "127.0.0.1"
		}
		name = joinHostPort(h, port)
	default:
		name = joinHostPort(host, port)
	}
	u := "http://" + name + "/setup/"
	if token != "" {
		u += "?t=" + url.QueryEscape(token)
	}
	return u
}

func joinHostPort(host, port string) string {
	if port == "" {
		if strings.Contains(host, ":") {
			return "[" + strings.Trim(host, "[]") + "]"
		}
		return host
	}
	return net.JoinHostPort(strings.Trim(host, "[]"), port)
}

// lanAddress is the address of this machine on the network its default route uses: asking the system which address it would send from needs no traffic
// (a UDP "connection" sends nothing). "" when there is no network.
func lanAddress() string {
	c, err := net.Dial("udp", "192.0.2.1:9") // a documentation address: nothing is sent to it
	if err != nil {
		return ""
	}
	defer c.Close()
	if a, ok := c.LocalAddr().(*net.UDPAddr); ok && !a.IP.IsUnspecified() && !a.IP.IsLoopback() {
		return a.IP.String()
	}
	return ""
}
