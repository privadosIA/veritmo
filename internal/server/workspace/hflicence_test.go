package workspace

import (
	"testing"

	"veritmo/internal/platform/licence"
)

func TestModelLicence(t *testing.T) {
	fakeHuggingFace(t, map[string]string{
		"a/open":    `{"cardData": {"license": "mit"}}`,
		"a/nc":      `{"cardData": {"license": "cc-by-nc-4.0"}, "tags": ["license:cc-by-nc-4.0"]}`,
		"a/tagonly": `{"tags": ["region:us", "license:openrail"]}`,
		"a/none":    `{"cardData": {}}`,
		"a/gone":    "",
		"a/listed":  `{"cardData": {"license": ["apache-2.0", "mit"]}}`,
	})
	const base = "https://huggingface.co/"
	cases := []struct {
		url            string
		accept, gated  bool
		commercial, id string
	}{
		{base + "a/open/resolve/main/x.safetensors", false, false, licence.Yes, "hf:a/open"},
		{base + "a/listed/resolve/main/x.safetensors", false, false, licence.Yes, "hf:a/listed"},
		{base + "a/nc/resolve/main/x.safetensors", true, false, licence.No, "hf:a/nc"},
		{base + "a/tagonly/resolve/main/x.safetensors", true, false, licence.Conditions, "hf:a/tagonly"},
		{base + "a/none/resolve/main/x.safetensors", true, false, licence.Unknown, "hf:a/none"},
		{base + "a/gone/resolve/main/x.safetensors", true, false, licence.Unknown, "hf:a/gone"},
		{"https://civitai.com/api/download/models/12", true, false, licence.Unknown, "outside:civitai.com"},
	}
	for _, c := range cases {
		l, ok := modelLicence(c.url)
		if !ok || l.Accept != c.accept || l.Gated != c.gated || l.Terms.Commercial != c.commercial || l.ID != c.id {
			t.Errorf("%s: %+v ok=%v", c.url, l, ok)
		}
		if l.Terms.Name == "" || l.Terms.Summary == "" {
			t.Errorf("%s: a licence is always described: %+v", c.url, l.Terms)
		}
	}
	if _, ok := modelLicence("not an address"); ok {
		t.Error("a bad address has no licence line")
	}
}

// A model Hugging Face gates is marked so, and a page that cannot be read is an unknown licence that has to be accepted, never a free pass.
func TestModelLicence_GatedAndUnreachable(t *testing.T) {
	fakeHuggingFace(t, map[string]string{"g/model": `{"cardData": {"license": "apache-2.0"}, "gated": "manual"}`})
	if l, _ := modelLicence("https://huggingface.co/g/model/resolve/main/x.safetensors"); !l.Gated || l.Accept {
		t.Errorf("gated: %+v", l)
	}
	old := hfAPI
	hfAPI = "http://127.0.0.1:1" // nothing listens
	hfCache.Lock()
	hfCache.m = map[string]keptLicence{}
	hfCache.Unlock()
	defer func() { hfAPI = old }()
	if l, ok := modelLicence("https://huggingface.co/u/x/resolve/main/x.safetensors"); !ok || !l.Accept || l.Terms.Commercial != licence.Unknown {
		t.Errorf("unreachable: %+v", l)
	}
}
