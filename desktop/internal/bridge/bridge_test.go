package bridge

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

type fakeHost struct {
	picked, opened, savedName string
	saved                     []byte
	folder, path              string
	err                       error
}

func (f *fakeHost) PickFolder(start string) (string, error) { f.picked = start; return f.folder, f.err }
func (f *fakeHost) OpenExternal(a string) error             { f.opened = a; return f.err }
func (f *fakeHost) SaveFile(name string, d []byte) (string, error) {
	f.savedName, f.saved = name, d
	return f.path, f.err
}

const me = "http://127.0.0.1:53121"

func TestPickFolderAsksTheDialogAndAnswersTheFolderOrCancelled(t *testing.T) {
	h := &fakeHost{folder: "/home/a/Veritmo"}
	js, ok := Handle(h, me, me, `{"v":1,"id":7,"cmd":"pickFolder","start":"/home/a"}`)
	if !ok || h.picked != "/home/a" || js != `window.veritmoDesktopReply && window.veritmoDesktopReply(7,{"cancelled":false,"path":"/home/a/Veritmo"})` {
		t.Fatalf("%v %q %q", ok, h.picked, js)
	}
	h.folder = ""
	js, _ = Handle(h, me, me, `{"v":1,"id":8,"cmd":"pickFolder"}`)
	if !strings.Contains(js, `"cancelled":true`) {
		t.Errorf("cancelled: %s", js)
	}
	h.err = errors.New("no dialog")
	js, _ = Handle(h, me, me, `{"v":1,"id":9,"cmd":"pickFolder"}`)
	if !strings.Contains(js, `"error":"no dialog"`) || strings.Contains(js, "cancelled") {
		t.Errorf("an error is not a cancel: %s", js)
	}
}

func TestOnlyThePageOfTheProgramTheAppStartedMayAsk(t *testing.T) {
	h := &fakeHost{folder: "/x"}
	for _, origin := range []string{"", "http://evil.example", "http://127.0.0.1:9999", "https://127.0.0.1:53121", "http://localhost:53121"} {
		if js, ok := Handle(h, me, origin, `{"v":1,"id":1,"cmd":"pickFolder"}`); ok || js != "" || h.picked != "" {
			t.Errorf("origin %q was served", origin)
		}
	}
	if _, ok := Handle(h, "", "", `{"v":1,"id":1,"cmd":"pickFolder"}`); ok {
		t.Error("with no program started nobody may ask")
	}
}

func TestMessagesThatAreNotOursAreIgnored(t *testing.T) {
	h := &fakeHost{}
	for _, m := range []string{``, `hola`, `{}`, `{"v":2,"id":1,"cmd":"pickFolder"}`, `{"v":1,"id":0,"cmd":"pickFolder"}`, `{"v":1,"id":1,"cmd":"rm -rf"}`, `{"v":1,"id":1,"cmd":"exec"}`, `[1,2]`} {
		if _, ok := Handle(h, me, me, m); ok {
			t.Errorf("answered %q", m)
		}
	}
	if h.picked != "" || h.opened != "" || h.saved != nil {
		t.Error("something was done")
	}
}

func TestOpenExternalOpensOnlyWebAddresses(t *testing.T) {
	h := &fakeHost{}
	js, ok := Handle(h, me, me, `{"v":1,"id":2,"cmd":"openExternal","url":"https://github.com/x/issues/new"}`)
	if !ok || h.opened != "https://github.com/x/issues/new" || !strings.Contains(js, `"opened":true`) {
		t.Fatalf("%q %q", h.opened, js)
	}
	for _, bad := range []string{"file:///etc/passwd", "javascript:alert(1)", "ftp://x/y", "/relative", "mailto:a@b.c", "http://", "calc.exe", ""} {
		h.opened = ""
		js, _ := Handle(h, me, me, `{"v":1,"id":3,"cmd":"openExternal","url":"`+bad+`"}`)
		if h.opened != "" || !strings.Contains(js, `"error"`) {
			t.Errorf("%q was opened (%s)", bad, js)
		}
	}
}

func TestSaveFileWritesWhereTheDialogSaysWithAPlainName(t *testing.T) {
	h := &fakeHost{path: "/home/a/Descargas/r.json"}
	data := base64.StdEncoding.EncodeToString([]byte(`{"a":1}`))
	js, ok := Handle(h, me, me, `{"v":1,"id":4,"cmd":"saveFile","name":"../../etc/passwd","data":"`+data+`"}`)
	if !ok || h.savedName != "passwd" || string(h.saved) != `{"a":1}` || !strings.Contains(js, `"path":"/home/a/Descargas/r.json"`) {
		t.Fatalf("%q %q %s", h.savedName, h.saved, js)
	}
	for in, want := range map[string]string{`C:\\Users\\a\\x.json`: "x.json", "": "veritmo-report.json", "..": "veritmo-report.json", "informe.json": "informe.json"} {
		h.savedName = ""
		Handle(h, me, me, `{"v":1,"id":5,"cmd":"saveFile","name":"`+in+`","data":"`+data+`"}`)
		if h.savedName != want {
			t.Errorf("name %q became %q, want %q", in, h.savedName, want)
		}
	}
	// a cancelled dialog is not an error
	h.path = ""
	if js, _ := Handle(h, me, me, `{"v":1,"id":6,"cmd":"saveFile","name":"r.json","data":"`+data+`"}`); !strings.Contains(js, `"cancelled":true`) {
		t.Errorf("%s", js)
	}
	// not base64, or too big: refused before the dialog
	h.saved = nil
	if js, _ := Handle(h, me, me, `{"v":1,"id":7,"cmd":"saveFile","name":"r","data":"***"}`); !strings.Contains(js, `"error"`) || h.saved != nil {
		t.Errorf("%s", js)
	}
	big := base64.StdEncoding.EncodeToString(make([]byte, MaxFile+1))
	if js, _ := Handle(h, me, me, `{"v":1,"id":8,"cmd":"saveFile","name":"r","data":"`+big+`"}`); !strings.Contains(js, "too big") || h.saved != nil {
		t.Errorf("too big: %.80s", js)
	}
}
