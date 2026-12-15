package main

import "testing"

func TestSetupAddressPrintedOpensAsPrinted(t *testing.T) {
	lan := func() string { return "192.168.1.20" }
	none := func() string { return "" }
	for _, c := range []struct {
		name          string
		listen, token string
		allowed       []string
		lan           func() string
		want          string
	}{
		{"loopback without a token", "127.0.0.1:4666", "", nil, lan, "http://127.0.0.1:4666/setup/"},
		{"every interface with a token", "0.0.0.0:4666", "s3cr3t", nil, lan, "http://192.168.1.20:4666/setup/?t=s3cr3t"},
		{"empty host", ":4666", "tok", nil, lan, "http://192.168.1.20:4666/setup/?t=tok"},
		{"every interface and no network", "0.0.0.0:4666", "tok", nil, none, "http://127.0.0.1:4666/setup/?t=tok"},
		{"IPv6 any", "[::]:4666", "tok", nil, lan, "http://192.168.1.20:4666/setup/?t=tok"},
		{"a named allowed host", "0.0.0.0:4666", "tok", []string{"veritmo.example.org"}, lan, "http://veritmo.example.org:4666/setup/?t=tok"},
		{"a named host with its own port", "127.0.0.1:4666", "tok", []string{"veritmo.example.com:8443"}, lan, "http://veritmo.example.com:8443/setup/?t=tok"},
		{"a given address", "10.0.0.5:4666", "tok", nil, lan, "http://10.0.0.5:4666/setup/?t=tok"},
		{"a token with odd characters", "127.0.0.1:4666", "a b&c", nil, lan, "http://127.0.0.1:4666/setup/?t=a+b%26c"},
	} {
		if got := setupAddress(c.listen, c.token, c.allowed, c.lan); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
