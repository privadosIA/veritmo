package setup

import (
	"net/http"
	"testing"
)

// Served by the server of the install (veritmo serve), the management screen knows what a page on its own cannot: the server that answers is this install's (it is
// not "a server I cannot tell about"), the page was opened with an address that is the one to give back, and a container with no screen has no icon to talk about.
func TestManageOfAnEmbeddedPageKnowsItsServerItsAddressAndHasNoDesktop(t *testing.T) {
	old := hasDesktop
	hasDesktop = func(string) bool { return false }
	t.Cleanup(func() { hasDesktop = old })

	s, _ := newTestServer(t, &fakeEnv{})
	s.Embedded() // mounts it inside another server: the flag is what the answer reads
	var m ManageState
	w := call(s.mux, s, "GET", "/setup/api/manage?dir="+s.d.DefaultDir, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	decode(t, w, &m)
	if !m.Embedded || !m.Server.Running || !m.Server.Serving || !m.Server.Here {
		t.Errorf("the server that serves the page is known to be this install's: %+v embedded %v", m.Server, m.Embedded)
	}
	if m.Desktop {
		t.Errorf("a machine with no desktop has no icon to remake")
	}

	// another folder is not the one this server runs in: nothing is claimed about a server there
	var other ManageState
	w = call(s.mux, s, "GET", "/setup/api/manage?dir="+t.TempDir(), nil)
	decode(t, w, &other)
	if other.Server.Serving {
		t.Errorf("a folder that is not the one of this server: %+v", other.Server)
	}

	// the page on its own (veritmo setup) is not embedded
	alone, _ := newTestServer(t, &fakeEnv{})
	var m2 ManageState
	decode(t, call(alone.mux, alone, "GET", "/setup/api/manage?dir="+alone.d.DefaultDir, nil), &m2)
	if m2.Embedded || m2.Server.Serving {
		t.Errorf("not embedded: %+v", m2)
	}
}
