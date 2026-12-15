package workspace

// hflicence.go says under what licence a model that arrives by a ComfyUI workflow is published, so that the download goes through the same licence check as
// a catalog entry. A workflow only records where a file is (a Hugging Face address); the licence is on the model's page, which is read (the public metadata,
// no key, five seconds at most) and kept for a while. A licence that lets anyone use the model for anything (Apache, MIT, BSD…) is only shown; any other, an
// unreadable page or another host needs the person's acceptance first, and a model that Hugging Face gates needs the key of an account that agreed to its terms.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"veritmo/internal/platform/licence"
	"veritmo/internal/project/installplan"
)

// hfAPI is where the metadata of a model is read (a variable so that a test can point it at its own server).
var hfAPI = "https://huggingface.co"

const (
	hfLookupTimeout = 5 * time.Second
	hfLookupBytes   = 1 << 20
	hfKeep          = 30 * time.Minute
)

type keptLicence struct {
	l  installplan.OutsideLicence
	at time.Time
}

var hfCache = struct {
	sync.Mutex
	m map[string]keptLicence
}{m: map[string]keptLicence{}}

// permissiveLicences are the licences (Hugging Face's ids) that allow any use with no condition worth a click: they are shown, not asked for.
var permissiveLicences = map[string]string{
	"apache-2.0": "Apache License 2.0", "mit": "MIT License", "bsd-2-clause": "BSD 2-Clause License", "bsd-3-clause": "BSD 3-Clause License",
	"isc": "ISC License", "unlicense": "The Unlicense", "cc0-1.0": "CC0 1.0", "cc-by-4.0": "Creative Commons Attribution 4.0",
}

// modelLicence is installplan.Env.OutsideLicence: the licence of the file at an address a workflow recorded.
func modelLicence(rawURL string) (installplan.OutsideLicence, bool) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return installplan.OutsideLicence{}, false
	}
	host := strings.ToLower(u.Hostname())
	if host != "huggingface.co" && host != "hf.co" {
		// Any other host (Civitai, GitHub): nothing can be read from here, so the person decides after seeing the address.
		return installplan.OutsideLicence{ID: "outside:" + host, Accept: true, Terms: licence.Terms{ID: "outside:" + host, Name: "unknown licence (" + host + ")",
			Commercial: licence.Unknown, Summary: "Veritmo cannot read the licence of a file from " + host + ": read it on the page of the model before you accept."}}, true
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return installplan.OutsideLicence{}, false
	}
	repo := parts[0] + "/" + parts[1]
	hfCache.Lock()
	k, ok := hfCache.m[repo]
	hfCache.Unlock()
	if ok && time.Since(k.at) < hfKeep {
		return k.l, true
	}
	l := readHFLicence(repo)
	hfCache.Lock()
	hfCache.m[repo] = keptLicence{l: l, at: time.Now()}
	hfCache.Unlock()
	return l, true
}

// readHFLicence reads the licence of a Hugging Face repository; whatever cannot be read is an unknown licence that has to be accepted.
func readHFLicence(repo string) installplan.OutsideLicence {
	page := "https://huggingface.co/" + repo
	unknown := installplan.OutsideLicence{ID: "hf:" + repo, Accept: true, Terms: licence.Terms{ID: "hf:" + repo, Name: "unknown licence (" + repo + ")", URL: page,
		Commercial: licence.Unknown, Summary: "Veritmo could not read the licence on the page of the model: read it there before you accept."}}
	ctx, cancel := context.WithTimeout(context.Background(), hfLookupTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, hfAPI+"/api/models/"+repo, nil)
	if err != nil {
		return unknown
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return unknown
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return unknown
	}
	var meta struct {
		Gated    json.RawMessage `json:"gated"`
		Tags     []string        `json:"tags"`
		CardData struct {
			License     json.RawMessage `json:"license"`
			LicenseName string          `json:"license_name"`
			LicenseLink string          `json:"license_link"`
		} `json:"cardData"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, hfLookupBytes)).Decode(&meta) != nil {
		return unknown
	}
	id := firstString(meta.CardData.License)
	if id == "" {
		for _, t := range meta.Tags {
			if strings.HasPrefix(t, "license:") {
				id = strings.TrimPrefix(t, "license:")
				break
			}
		}
	}
	gated := strings.TrimSpace(string(meta.Gated))
	out := installplan.OutsideLicence{ID: "hf:" + repo, Gated: gated != "" && gated != "false" && gated != "null"}
	if id == "" {
		unknown.Gated = out.Gated
		return unknown
	}
	name, permissive := permissiveLicences[id]
	if !permissive {
		name = meta.CardData.LicenseName
		if name == "" {
			name = id
		}
	}
	link := meta.CardData.LicenseLink
	if !strings.HasPrefix(link, "https://") {
		link = page
	}
	t := licence.Terms{ID: out.ID, Name: name, URL: link, Commercial: commercialOf(id, permissive)}
	if permissive {
		t.Summary = "Published on " + page + " under a licence that allows any use."
	} else {
		t.Summary = "Published on " + page + " under «" + name + "»: read it before you accept, it may limit commercial use or where and how the model is used."
	}
	out.Terms, out.Accept = t, !permissive
	return out
}

// commercialOf is what a licence id says about commercial use: yes for the permissive ones, no for the non-commercial ones, conditions for the rest.
func commercialOf(id string, permissive bool) string {
	switch {
	case permissive:
		return licence.Yes
	case strings.Contains(id, "-nc") || strings.Contains(id, "non-commercial") || strings.Contains(id, "noncommercial"):
		return licence.No
	}
	return licence.Conditions
}

// firstString reads a JSON string, or the first string of a list of them.
func firstString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var l []string
	if json.Unmarshal(raw, &l) == nil && len(l) > 0 {
		return strings.TrimSpace(l[0])
	}
	return ""
}
