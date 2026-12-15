package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"veritmo/internal/platform/settings"
)

// memRecorder keeps what the meter reports.
type memRecorder struct {
	mu    sync.Mutex
	calls []Call
	fed   [][]Compression
	alone []Compression
}

func (m *memRecorder) RecordCall(c Call, fed []Compression) {
	m.mu.Lock()
	m.calls, m.fed = append(m.calls, c), append(m.fed, fed)
	m.mu.Unlock()
}
func (m *memRecorder) RecordCompression(c Compression) {
	m.mu.Lock()
	m.alone = append(m.alone, c)
	m.mu.Unlock()
}

func installMem(t *testing.T) *memRecorder {
	t.Helper()
	m := &memRecorder{}
	SetRecorder(m)
	t.Cleanup(func() { SetRecorder(nil) })
	return m
}

func replyUsage(w http.ResponseWriter, usage map[string]any) {
	out := map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": "the answer"}, "finish_reason": "stop"}}}
	if usage != nil {
		out["usage"] = usage
	}
	_ = jsonEncode(w, out)
}

func TestMeter_OpenAIUsageIsRecordedWithTheTaskAndNoText(t *testing.T) {
	m := installMem(t)
	rec := &recorder{answer: func(n int, b map[string]any, w http.ResponseWriter) {
		replyUsage(w, map[string]any{"prompt_tokens": 1200, "completion_tokens": 80, "prompt_tokens_details": map[string]any{"cached_tokens": 1000}})
	}}
	srv := rec.server(t)
	o := NewOpenAI(srv.URL, "sk")
	o.Meta = &CallMeta{Task: "storyboard", ProviderID: "openai", ProviderName: "OpenAI", Remote: true}
	ctx := WithUsage(context.Background(), "clip-1", "job-2")
	if _, err := o.Chat(ctx, Request{Model: "gpt-4.1", System: "SECRET SYSTEM", User: "SECRET PROMPT"}); err != nil {
		t.Fatal(err)
	}
	if len(m.calls) != 1 {
		t.Fatalf("calls = %d", len(m.calls))
	}
	c := m.calls[0]
	if c.Task != "storyboard" || c.ProviderID != "openai" || !c.Remote || c.Model != "gpt-4.1" || c.TokensIn != 1200 || c.TokensCached != 1000 || c.TokensOut != 80 || c.Estimated ||
		c.Result != ResultOK || c.Project != "clip-1" || c.Job != "job-2" || c.Duration <= 0 || c.CharsIn != len("SECRET SYSTEM")+len("SECRET PROMPT") || c.CharsOut != len("the answer") {
		t.Errorf("call = %+v", c)
	}
}

func TestMeter_AProviderThatReportsNothingIsEstimatedFromCharacters(t *testing.T) {
	m := installMem(t)
	rec := &recorder{answer: func(n int, b map[string]any, w http.ResponseWriter) { replyUsage(w, nil) }}
	srv := rec.server(t)
	o := NewOpenAI(srv.URL, "")
	if _, err := o.Chat(context.Background(), Request{Model: "m", User: strings.Repeat("x", 400)}); err != nil {
		t.Fatal(err)
	}
	c := m.calls[0]
	if !c.Estimated || c.TokensIn != 100 || c.TokensOut != 3 || c.Task != TaskOther {
		t.Errorf("call = %+v", c)
	}
}

func TestMeter_OpenRouterIsAskedForItsCostAndGivesIt(t *testing.T) {
	m := installMem(t)
	var asked bool
	rec := &recorder{answer: func(n int, b map[string]any, w http.ResponseWriter) {
		u, _ := b["usage"].(map[string]any)
		asked = u["include"] == true
		replyUsage(w, map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "cost": 0.00042})
	}}
	srv := rec.server(t)
	o := NewOpenAI(srv.URL, "")
	if _, err := o.Chat(context.Background(), Request{Model: "m", User: "x"}); err != nil {
		t.Fatal(err)
	}
	if asked {
		t.Fatal("a provider that is not OpenRouter is not sent the option")
	}
	// OpenRouter itself: the base names it; the test server answers whatever the path
	o2 := &OpenAI{Base: "https://openrouter.ai/api/v1", Key: "k", HTTP: &http.Client{Transport: redirectTo(srv.URL)}}
	if _, err := o2.Chat(context.Background(), Request{Model: "m", User: "x"}); err != nil {
		t.Fatal(err)
	}
	c := m.calls[len(m.calls)-1]
	if !asked || c.ProviderCost == nil || *c.ProviderCost != 0.00042 {
		t.Errorf("asked=%v cost=%v", asked, c.ProviderCost)
	}
}

func TestMeter_FailuresAreRecordedAsRefusedOrError(t *testing.T) {
	m := installMem(t)
	status := http.StatusUnauthorized
	rec := &recorder{answer: func(n int, b map[string]any, w http.ResponseWriter) { w.WriteHeader(status) }}
	srv := rec.server(t)
	o := NewOpenAI(srv.URL, "k")
	if _, err := o.Chat(context.Background(), Request{Model: "m", User: "x"}); !errors.Is(err, ErrKeyRejected) {
		t.Fatal(err)
	}
	status = http.StatusTooManyRequests
	_, _ = o.Chat(context.Background(), Request{Model: "m", User: "x"})
	status = http.StatusInternalServerError
	_, _ = o.Chat(context.Background(), Request{Model: "m", User: "x"})
	got := []string{m.calls[0].Result, m.calls[1].Result, m.calls[2].Result}
	if got[0] != ResultRefused || got[1] != ResultRefused || got[2] != ResultError {
		t.Errorf("results = %v", got)
	}
	if m.calls[2].TokensIn != 0 || m.calls[2].Estimated {
		t.Errorf("a failed call has no tokens: %+v", m.calls[2])
	}
}

func TestMeter_OllamaCountsAndWhereItRan(t *testing.T) {
	m := installMem(t)
	srv := (&recorder{answer: func(n int, b map[string]any, w http.ResponseWriter) {
		_ = jsonEncode(w, map[string]any{"message": map[string]any{"content": "hi"}, "done_reason": "stop", "prompt_eval_count": 321, "eval_count": 45, "eval_duration": 2e9})
	}}).server(t)
	o := NewOllama(srv.URL)
	o.Meta = &CallMeta{Task: "assistant", ProviderID: settings.BuiltinID, ProviderName: "Ollama"}
	if _, err := o.Chat(context.Background(), Request{Model: "gemma", User: "x", Local: &LocalOptions{CPUOnly: true}}); err != nil {
		t.Fatal(err)
	}
	c := m.calls[0]
	if c.TokensIn != 321 || c.TokensOut != 45 || c.Remote || c.Device != "cpu" || c.Estimated {
		t.Errorf("call = %+v", c)
	}
}

func TestMeter_CompressionsThatFedACallTravelWithIt(t *testing.T) {
	m := installMem(t)
	SetPreparer(preparerFunc(func(ctx context.Context, req Request) Request {
		NoteCompression(ctx, Compression{Result: CompressionShrunk, TokensIn: 900, TokensOut: 400, Engine: "e"})
		req.User = "short"
		return req
	}))
	t.Cleanup(func() { SetPreparer(nil) })
	srv := (&recorder{answer: func(n int, b map[string]any, w http.ResponseWriter) {
		replyUsage(w, map[string]any{"prompt_tokens": 400, "completion_tokens": 1})
	}}).server(t)
	o := NewOpenAI(srv.URL, "")
	if _, err := o.Chat(context.Background(), Request{Model: "m", User: strings.Repeat("long ", 500)}); err != nil {
		t.Fatal(err)
	}
	if len(m.fed[0]) != 1 || m.fed[0][0].TokensIn != 900 || len(m.alone) != 0 {
		t.Fatalf("fed %+v alone %+v", m.fed, m.alone)
	}
	if m.calls[0].CharsIn != len("short") {
		t.Errorf("the characters counted are the ones sent: %d", m.calls[0].CharsIn)
	}
	// outside a call it is recorded on its own
	NoteCompression(context.Background(), Compression{Result: CompressionDown})
	if len(m.alone) != 1 || m.alone[0].Time.IsZero() || time.Since(m.alone[0].Time) > time.Minute {
		t.Errorf("alone = %+v", m.alone)
	}
}

type preparerFunc func(context.Context, Request) Request

func (f preparerFunc) Prepare(ctx context.Context, r Request) Request { return f(ctx, r) }

// Every provider For builds knows its task and provider, so no routed task can skip the meter.
func TestMeter_EveryRoutedTaskIsMetered(t *testing.T) {
	m := installMem(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := (&recorder{answer: func(n int, b map[string]any, w http.ResponseWriter) {
		replyUsage(w, map[string]any{"prompt_tokens": 7, "completion_tokens": 3})
		_ = n
	}}).server(t)
	if _, err := settings.AddProvider(settings.Provider{ID: "lan", Name: "LAN", Type: settings.TypeOpenAI, BaseURL: srv.URL + "/v1", TextModel: "t", VisionModel: "v"}); err != nil {
		t.Fatal(err)
	}
	routing := map[string]string{}
	for _, task := range settings.Tasks {
		routing[task] = "lan"
	}
	if err := settings.SetRouting(routing); err != nil {
		t.Fatal(err)
	}
	for _, task := range settings.Tasks {
		r, err := For(task, "")
		if err != nil {
			t.Fatalf("%s: %v", task, err)
		}
		if _, err := r.Provider.Chat(context.Background(), Request{Model: r.Model, User: "x"}); err != nil {
			t.Fatalf("%s: %v", task, err)
		}
	}
	if len(m.calls) != len(settings.Tasks) {
		t.Fatalf("%d calls for %d tasks", len(m.calls), len(settings.Tasks))
	}
	for i, task := range settings.Tasks {
		if m.calls[i].Task != task || m.calls[i].ProviderID != "lan" || m.calls[i].TokensIn != 7 {
			t.Errorf("%s: %+v", task, m.calls[i])
		}
	}
}

func jsonEncode(w http.ResponseWriter, v any) error { return json.NewEncoder(w).Encode(v) }

// redirectTo sends every request to the test server, whatever the address in it.
type redirectTo string

func (r redirectTo) RoundTrip(req *http.Request) (*http.Response, error) {
	u, _ := url.Parse(string(r))
	req = req.Clone(req.Context())
	req.URL.Scheme, req.URL.Host = u.Scheme, u.Host
	return http.DefaultTransport.RoundTrip(req)
}

func TestMeter_OllamaDeviceComesFromWhatIsLoaded(t *testing.T) {
	for name, tc := range map[string]struct {
		size, vram int64
		want       string
	}{"gpu": {100, 100, "gpu"}, "split": {100, 40, "split"}, "cpu": {100, 0, "cpu"}} {
		t.Run(name, func(t *testing.T) {
			m := installMem(t)
			srv := httptestServer(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/ps" {
					_ = jsonEncode(w, map[string]any{"models": []map[string]any{{"name": "gemma:latest", "size": tc.size, "size_vram": tc.vram}}})
					return
				}
				_ = jsonEncode(w, map[string]any{"message": map[string]any{"content": "hi"}, "prompt_eval_count": 1, "eval_count": 1})
			}, t)
			o := NewOllama(srv)
			if _, err := o.Chat(context.Background(), Request{Model: "gemma", User: "x"}); err != nil {
				t.Fatal(err)
			}
			if m.calls[0].Device != tc.want {
				t.Errorf("device = %q, want %q", m.calls[0].Device, tc.want)
			}
		})
	}
}

func httptestServer(h http.HandlerFunc, t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestMeter_TheModelThatAnsweredIsRecordedWhenItIsNotTheOneAsked(t *testing.T) {
	m := installMem(t)
	srv := (&recorder{answer: func(n int, b map[string]any, w http.ResponseWriter) {
		_ = jsonEncode(w, map[string]any{"model": "models/gemini-4-carbon", "choices": []map[string]any{{"message": map[string]any{"content": "x"}, "finish_reason": "stop"}},
			"usage": map[string]any{"prompt_tokens": 5, "completion_tokens": 1}})
	}}).server(t)
	if _, err := NewOpenAI(srv.URL, "").Chat(context.Background(), Request{Model: "gemini-pro-latest", User: "x"}); err != nil {
		t.Fatal(err)
	}
	if c := m.calls[0]; c.Model != "gemini-pro-latest" || c.ModelUsed != "models/gemini-4-carbon" {
		t.Errorf("call = %+v", c)
	}
	// the same name is not repeated
	if usedModel("gpt-4.1", "gpt-4.1") != "" || usedModel("a", "") != "" {
		t.Error("an answer that names the asked model adds nothing")
	}
}
