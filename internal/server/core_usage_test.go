package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"veritmo/internal/assistant/llm"
	"veritmo/internal/assistant/usage"
)

func usageDo(t *testing.T, s *Server, method, path, body string) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func usageCall(model string, remote bool, project string) llm.Call {
	return llm.Call{Time: time.Now().UTC(), Task: "assistant", ProviderID: "p", ProviderName: "P", Remote: remote, Model: model, TokensIn: 1_000_000, TokensOut: 0,
		Duration: time.Second, Result: llm.ResultOK, Project: project}
}

func TestUsage_APIReportsPricesAndExports(t *testing.T) {
	s := newTestServer(t)
	s.usage.RecordCall(usageCall("gpt-4.1", true, "clip"), nil)
	s.usage.RecordCall(usageCall("unknown-model", true, "clip"), nil)
	s.usage.RecordCall(usageCall("gemma", false, ""), nil)

	code, body := usageDo(t, s, http.MethodGet, "/api/usage?group=model", "")
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	var rep usage.Report
	if err := json.Unmarshal(body, &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Totals.Calls != 3 || rep.AllLocal || len(rep.Groups) != 3 || len(rep.WithoutCost) != 1 || rep.WithoutCost[0].Model != "unknown-model" {
		t.Fatalf("%+v", rep)
	}
	if rep.Totals.CostUSD == nil || *rep.Totals.CostUSD != 2 {
		t.Errorf("cost = %v, want 2 (gpt-4.1 at 2 USD per million input tokens)", rep.Totals.CostUSD)
	}
	for q, want := range map[string]int64{"?project=clip": 2, "?remote=false": 1, "?task=nothing": 0, "?model=gemma": 1} {
		_, b := usageDo(t, s, http.MethodGet, "/api/usage"+q, "")
		var r usage.Report
		_ = json.Unmarshal(b, &r)
		if r.Totals.Calls != want {
			t.Errorf("%s: %d calls, want %d", q, r.Totals.Calls, want)
		}
	}
	for _, bad := range []string{"?group=nope", "?from=yesterday", "?remote=maybe"} {
		if code, _ := usageDo(t, s, http.MethodGet, "/api/usage"+bad, ""); code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", bad, code)
		}
	}

	// the price of the unknown model, set by the person
	code, body = usageDo(t, s, http.MethodPut, "/api/usage/prices", `{"prices":[{"model":"unknown-model","input":1,"output":2}]}`)
	var pv usagePricesView
	_ = json.Unmarshal(body, &pv)
	if code != http.StatusOK || len(pv.Overrides) != 1 || pv.AsOf == "" || len(pv.Defaults) == 0 {
		t.Fatalf("prices: %d %s", code, body)
	}
	if code, _ := usageDo(t, s, http.MethodPut, "/api/usage/prices", `{"prices":[{"model":"x","input":-1,"output":2}]}`); code != http.StatusBadRequest {
		t.Errorf("a negative price: %d", code)
	}
	code, body = usageDo(t, s, http.MethodPost, "/api/usage/recalculate", "")
	if code != http.StatusOK || !strings.Contains(string(body), `"recalculated":2`) {
		t.Errorf("recalculate: %d %s", code, body)
	}

	code, body = usageDo(t, s, http.MethodGet, "/api/usage/export.csv?project=clip", "")
	if code != http.StatusOK || strings.Count(string(body), "\n") != 3 {
		t.Errorf("export: %d\n%s", code, body)
	}

	if code, _ := usageDo(t, s, http.MethodDelete, "/api/usage", ""); code != http.StatusBadRequest {
		t.Errorf("forget without a day: %d", code)
	}
	code, body = usageDo(t, s, http.MethodDelete, "/api/usage?before=2999-01-01", "")
	if code != http.StatusOK || !strings.Contains(string(body), `"deleted":3`) {
		t.Errorf("forget: %d %s", code, body)
	}
}

// A server that hides adult content never names a project it hides in its usage.
func TestUsage_AHiddenProjectIsNotCounted(t *testing.T) {
	s := newTestServer(t)
	s.content = ContentStrict // nothing is shown unless it is marked as fine
	s.usage.RecordCall(usageCall("gemma", false, "ghost-adult"), nil)
	s.usage.RecordCall(usageCall("gemma", false, ""), nil)
	_, body := usageDo(t, s, http.MethodGet, "/api/usage?group=project", "")
	var rep usage.Report
	_ = json.Unmarshal(body, &rep)
	for _, g := range rep.Groups {
		if g.Key == "ghost-adult" {
			t.Errorf("a project that is not shown is named: %+v", rep.Groups)
		}
	}
	if rep.Totals.Calls != 1 {
		t.Errorf("calls = %d, want 1 (the one that belongs to no project)", rep.Totals.Calls)
	}
}

// What a project's route tells the meter: the calls made while it answers count for that project.
func TestUsage_ARouteOfAProjectTagsItsCalls(t *testing.T) {
	var got string
	h := tagUsage("POST /api/projects/{id}/songs/direct", func(w http.ResponseWriter, r *http.Request) { got, _ = llm.UsageFrom(r.Context()) })
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/projects/{id}/songs/direct", h)
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/projects/clip-1/songs/direct", nil))
	if got != "clip-1" {
		t.Errorf("project = %q", got)
	}
}

func TestUsage_PricesPageSearchAndSortInTheServer(t *testing.T) {
	s := newTestServer(t)
	get := func(query string) (usagePricesView, http.Header, int) {
		req := httptest.NewRequest(http.MethodGet, "/api/usage/prices"+query, nil)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		var v usagePricesView
		_ = json.Unmarshal(rec.Body.Bytes(), &v)
		return v, rec.Header(), rec.Code
	}
	whole, hdr, code := get("")
	if code != 200 || len(whole.Effective) < 10 || len(whole.Defaults) == 0 || hdr.Get("X-Total-Count") != "" {
		t.Fatalf("with no parameters it is the whole view: %d %d %v", code, len(whole.Effective), hdr)
	}
	// a page: the first 5 by model, the total of the table, the shipped table not repeated
	page, hdr, _ := get("?limit=5")
	if len(page.Effective) != 5 || hdr.Get("X-Total-Count") != strconv.Itoa(len(whole.Effective)) || len(page.Defaults) != 0 || hdr.Get("Link") == "" {
		t.Fatalf("%d prices, %v", len(page.Effective), hdr)
	}
	for i := 1; i < len(page.Effective); i++ {
		if page.Effective[i-1].Model > page.Effective[i].Model {
			t.Fatalf("not sorted by model: %v", page.Effective)
		}
	}
	// the second page continues where the first stopped
	second, _, _ := get("?limit=5&offset=5")
	if len(second.Effective) != 5 || second.Effective[0].Model <= page.Effective[4].Model {
		t.Fatalf("the second page: %+v", second.Effective)
	}
	// a search in the model and in the provider, without regard to case
	found, hdr, _ := get("?q=GPT&limit=500")
	if len(found.Effective) == 0 || hdr.Get("X-Total-Count") != strconv.Itoa(len(found.Effective)) {
		t.Fatalf("q=GPT: %d %v", len(found.Effective), hdr)
	}
	for _, p := range found.Effective {
		if !strings.Contains(strings.ToLower(p.Model+" "+p.Provider), "gpt") {
			t.Errorf("%s/%s does not match", p.Provider, p.Model)
		}
	}
	// sorted by provider, descending
	byProvider, _, _ := get("?sort=-provider&limit=500")
	for i := 1; i < len(byProvider.Effective); i++ {
		if byProvider.Effective[i-1].Provider < byProvider.Effective[i].Provider {
			t.Fatalf("not sorted by provider, descending: %s then %s", byProvider.Effective[i-1].Provider, byProvider.Effective[i].Provider)
		}
	}
	for _, bad := range []string{"?sort=input", "?limit=0", "?limit=501", "?offset=-1"} {
		if _, _, code := get(bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
	if beyond, hdr, code := get("?offset=100000"); code != 200 || len(beyond.Effective) != 0 || hdr.Get("X-Total-Count") == "" {
		t.Fatalf("beyond the end: %d %d %v", code, len(beyond.Effective), hdr)
	}
}
