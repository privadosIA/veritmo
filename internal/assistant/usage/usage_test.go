package usage

import (
	"bytes"
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"veritmo/internal/assistant/llm"
	"veritmo/internal/platform/store"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	reg := store.NewRegistry()
	RegisterStore(reg)
	st, err := store.OpenMemory(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	return New(st)
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func call(model string, remote bool, in, cached, out int) llm.Call {
	return llm.Call{Time: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC), Task: "storyboard", ProviderID: "p", ProviderName: "P", Remote: remote, Model: model,
		TokensIn: in, TokensCached: cached, TokensOut: out, Duration: time.Second, Result: llm.ResultOK, Project: "clip"}
}

func TestTheCostOfARemoteCallComesFromTheDatedPriceTable(t *testing.T) {
	s := newStore(t)
	// gpt-4.1: 2 USD in, 0.5 cached, 8 out per million: 800k not cached + 200k cached + 100k out = 1.6 + 0.1 + 0.8
	s.RecordCall(call("gpt-4.1", true, 1_000_000, 200_000, 100_000), nil)
	rep, err := s.Report(Filter{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Totals.CostUSD == nil || !near(*rep.Totals.CostUSD, 2.5) {
		t.Fatalf("cost = %v, want 2.5", rep.Totals.CostUSD)
	}
	if rep.PricesAsOf == "" || rep.AllLocal {
		t.Errorf("as_of %q all_local %v", rep.PricesAsOf, rep.AllLocal)
	}
	// a dated version of the model has its price; a different model (mini) has its own
	s.RecordCall(call("gpt-4.1-2025-04-14", true, 1_000_000, 0, 0), nil)
	s.RecordCall(call("gpt-4.1-mini", true, 1_000_000, 0, 0), nil)
	s.RecordCall(call("openai/gpt-4.1", true, 1_000_000, 0, 0), nil)
	rep, _ = s.Report(Filter{}, "model")
	got := map[string]float64{}
	for _, g := range rep.Groups {
		got[g.Key] = *g.CostUSD
	}
	if !near(got["gpt-4.1-2025-04-14"], 2) || !near(got["gpt-4.1-mini"], 0.4) || !near(got["openai/gpt-4.1"], 2) {
		t.Errorf("costs by model = %v", got)
	}
}

func TestALocalCallCostsNothingAndShowsItsTokensAndTime(t *testing.T) {
	s := newStore(t)
	c := call("gemma4:26b", false, 5000, 0, 800)
	c.Device = "gpu"
	s.RecordCall(c, nil)
	rep, _ := s.Report(Filter{}, "")
	if rep.Totals.CostUSD == nil || *rep.Totals.CostUSD != 0 || !rep.AllLocal || rep.Totals.TokensIn != 5000 || rep.Totals.DurationMS != 1000 {
		t.Errorf("%+v", rep.Totals)
	}
	if len(rep.WithoutCost) != 0 {
		t.Errorf("a local model is never without price: %+v", rep.WithoutCost)
	}
}

func TestARemoteModelWithoutAPriceHasNoCostAndIsListed(t *testing.T) {
	s := newStore(t)
	s.RecordCall(call("some-new-model", true, 1000, 0, 100), nil)
	s.RecordCall(call("some-new-model", true, 1000, 0, 100), nil)
	rep, _ := s.Report(Filter{}, "")
	if rep.Totals.CostUSD != nil {
		t.Errorf("cost = %v, want none", *rep.Totals.CostUSD)
	}
	if len(rep.WithoutCost) != 1 || rep.WithoutCost[0].Model != "some-new-model" || rep.WithoutCost[0].Calls != 2 {
		t.Fatalf("without price: %+v", rep.WithoutCost)
	}
	// setting the price lists it no more for new calls and does not rewrite the old ones...
	if err := s.SetOverrides([]Price{{Model: "some-new-model", Input: 1, Output: 2}}); err != nil {
		t.Fatal(err)
	}
	s.RecordCall(call("some-new-model", true, 1_000_000, 0, 1_000_000), nil)
	rep, _ = s.Report(Filter{}, "")
	if rep.Totals.CostUSD == nil || !near(*rep.Totals.CostUSD, 3) || len(rep.WithoutCost) != 1 || rep.WithoutCost[0].Calls != 2 {
		t.Fatalf("after the price: cost %v, without %+v", rep.Totals.CostUSD, rep.WithoutCost)
	}
	// ...until asked to, on purpose
	n, err := s.Recalculate()
	if err != nil || n != 3 {
		t.Fatalf("recalculated %d (%v)", n, err)
	}
	rep, _ = s.Report(Filter{}, "")
	if len(rep.WithoutCost) != 0 || rep.Totals.CostUSD == nil || !near(*rep.Totals.CostUSD, 3+2*(1000*1+100*2)/1e6) {
		t.Errorf("after recalculating: cost %v, without %+v", rep.Totals.CostUSD, rep.WithoutCost)
	}
}

func TestAPriceChangeDoesNotRewriteHistory(t *testing.T) {
	s := newStore(t)
	s.RecordCall(call("gpt-4.1", true, 1_000_000, 0, 0), nil) // 2 USD
	if err := s.SetOverrides([]Price{{Model: "gpt-4.1", Input: 10, Output: 10}}); err != nil {
		t.Fatal(err)
	}
	s.RecordCall(call("gpt-4.1", true, 1_000_000, 0, 0), nil) // 10 USD
	rep, _ := s.Report(Filter{}, "")
	if !near(*rep.Totals.CostUSD, 12) {
		t.Errorf("cost = %v, want 12 (2 + 10)", *rep.Totals.CostUSD)
	}
	if err := s.SetOverrides(nil); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Prices().Find("gpt-4.1"); p.Input != 2 || p.Custom {
		t.Errorf("without overrides the shipped price is back: %+v", p)
	}
}

func TestThePriceTheProviderReportedWins(t *testing.T) {
	s := newStore(t)
	c := call("gpt-4.1", true, 1_000_000, 0, 0)
	cost := 0.123
	c.ProviderCost = &cost
	s.RecordCall(c, nil)
	rep, _ := s.Report(Filter{}, "")
	if !near(*rep.Totals.CostUSD, 0.123) {
		t.Errorf("cost = %v", *rep.Totals.CostUSD)
	}
	if n, _ := s.Recalculate(); n != 0 {
		t.Errorf("a cost the provider gave is never recalculated: %d", n)
	}
}

func TestTheReportGroupsAndFilters(t *testing.T) {
	s := newStore(t)
	day := func(d int) time.Time { return time.Date(2026, 12, d, 9, 0, 0, 0, time.UTC) }
	add := func(d int, task, project, model string, remote bool, result string) {
		c := call(model, remote, 1000, 0, 100)
		c.Time, c.Task, c.Project, c.Result = day(d), task, project, result
		s.RecordCall(c, nil)
	}
	add(1, "storyboard", "a", "gpt-4.1", true, llm.ResultOK)
	add(2, "writer", "a", "gpt-4.1", true, llm.ResultOK)
	add(2, "review", "b", "gemma", false, llm.ResultOK)
	add(3, "storyboard", "b", "gpt-4.1", true, llm.ResultError)

	rep, _ := s.Report(Filter{Project: "a"}, "task")
	if rep.Totals.Calls != 2 || len(rep.Groups) != 2 {
		t.Errorf("project a by task: %+v", rep)
	}
	rep, _ = s.Report(Filter{From: "2026-12-02", To: "2026-12-02"}, "day")
	if rep.Totals.Calls != 2 || len(rep.Groups) != 1 || rep.Groups[0].Key != "2026-12-02" {
		t.Errorf("one day: %+v", rep)
	}
	rep, _ = s.Report(Filter{}, "day")
	if len(rep.Groups) != 3 || rep.Groups[0].Key != "2026-12-01" || rep.Totals.Errors != 1 {
		t.Errorf("by day: %+v", rep.Groups)
	}
	yes := true
	rep, _ = s.Report(Filter{Remote: &yes}, "provider")
	if rep.Totals.Calls != 3 || rep.Groups[0].Key != "p" || rep.Groups[0].Label != "P" {
		t.Errorf("remote by provider: %+v", rep.Groups)
	}
	rep, _ = s.Report(Filter{}, "project")
	if len(rep.Groups) != 2 {
		t.Errorf("by project: %+v", rep.Groups)
	}
	if _, err := s.Report(Filter{}, "nope"); err == nil {
		t.Error("an unknown grouping is refused")
	}
	if _, err := s.Report(Filter{From: "yesterday"}, ""); err == nil {
		t.Error("a date that is not a day is refused")
	}
	if _, err := s.Report(Filter{From: "2026-12-05", To: "2026-12-01"}, ""); err == nil {
		t.Error("from after to is refused")
	}
}

func TestOldCallsAreSummedAndStillCount(t *testing.T) {
	s := newStore(t)
	now := time.Date(2027, 12, 20, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	for i := 0; i < 3; i++ {
		c := call("gpt-4.1", true, 1000, 0, 100) // 2026-12-10: more than a year before
		s.RecordCall(c, nil)
	}
	recent := call("gpt-4.1", true, 1000, 0, 100)
	recent.Time = now.AddDate(0, 0, -1)
	s.RecordCall(recent, nil)
	before, _ := s.Report(Filter{}, "")
	if err := s.Compact(RetentionDays); err != nil {
		t.Fatal(err)
	}
	after, _ := s.Report(Filter{}, "")
	if after.Totals.Calls != 4 || after.Totals.TokensIn != before.Totals.TokensIn || !near(*after.Totals.CostUSD, *before.Totals.CostUSD) {
		t.Errorf("before %+v after %+v", before.Totals, after.Totals)
	}
	var rows int64
	s.db.Model(&Row{}).Count(&rows)
	if rows != 2 {
		t.Errorf("rows = %d, want 2 (one summed day and the recent call)", rows)
	}
	n, err := s.Forget("2027-01-01")
	if err != nil || n != 1 {
		t.Errorf("forgot %d (%v)", n, err)
	}
	if _, err := s.Forget("last year"); err == nil {
		t.Error("a date that is not a day is refused")
	}
}

func TestTheExportHasOneRowPerCallAndNoText(t *testing.T) {
	s := newStore(t)
	c := call("gpt-4.1", true, 1000, 0, 100)
	c.Project = "=cmd|' /C calc'!A0"
	s.RecordCall(c, nil)
	s.RecordCall(call("gemma", false, 10, 0, 1), nil)
	var b bytes.Buffer
	if err := s.ExportCSV(&b, Filter{}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "time,task,provider,") {
		t.Fatalf("csv:\n%s", b.String())
	}
	if strings.Contains(b.String(), ",=cmd") || !strings.Contains(b.String(), "'=cmd") {
		t.Errorf("a cell that starts with = must be quoted:\n%s", b.String())
	}
}

func TestNoTextIsStored(t *testing.T) {
	// the tables hold counts: no column of any of them can carry a prompt or an answer
	for _, m := range append([]any{&Row{}, &PriceRow{}}, extraModels()...) {
		tx := newStore(t).db.Model(m)
		if err := tx.Statement.Parse(m); err != nil {
			t.Fatal(err)
		}
		for _, f := range tx.Statement.Schema.Fields {
			if f.Size > 255 || strings.Contains(strings.ToLower(f.Name), "text") || strings.Contains(strings.ToLower(f.Name), "prompt") || strings.Contains(strings.ToLower(f.Name), "answer") {
				t.Errorf("%s.%s could hold text (size %d)", tx.Statement.Schema.Table, f.Name, f.Size)
			}
		}
	}
}

func TestEveryCallOfTheLLMLayerIsRecordedWithoutItsText(t *testing.T) {
	s := newStore(t)
	release := Install(s)
	defer release()
	ctx := llm.WithUsage(context.Background(), "clip-1", "job-9")
	p, j := llm.UsageFrom(ctx)
	if p != "clip-1" || j != "job-9" {
		t.Errorf("usage from context = %q %q", p, j)
	}
}

func TestTheClaude55PricesAreInTheTable(t *testing.T) {
	p := NewPrices(nil)
	for model, want := range map[string]Price{
		"claude-opus-5-5":             {Input: 4, CachedInput: 0.2, Output: 20},
		"claude-sonnet-5-5":           {Input: 2, CachedInput: 0.1, Output: 10},
		"anthropic/claude-sonnet-5.5": {Input: 2, CachedInput: 0.1, Output: 10}, // as OpenRouter names it
		"anthropic/claude-opus-5.5":   {Input: 4, CachedInput: 0.2, Output: 20},
		"claude-sonnet-5-5-20261201":  {Input: 2, CachedInput: 0.1, Output: 10}, // a dated version
	} {
		got, ok := p.Find(model)
		if !ok || got.Input != want.Input || got.CachedInput != want.CachedInput || got.Output != want.Output {
			t.Errorf("%s: %+v (%v), want %+v", model, got, ok, want)
		}
	}
	// 1M in (200k of them cached) and 100k out on Sonnet 5.5: 0.8M x 2 + 0.2M x 0.1 + 0.1M x 10
	s, _ := p.Find("claude-sonnet-5-5")
	if c := s.Cost(1_000_000, 200_000, 100_000); !near(c, 1.6+0.02+1.0) {
		t.Errorf("cost = %v", c)
	}
}

func TestTheGeminiPricesAreInTheTableAndTheIntroductoryOneEnds(t *testing.T) {
	p := NewPrices(nil)
	for model, want := range map[string][3]float64{
		"gemini-4-carbon":   {4, 0.20, 20},
		"gemini-4-neon":     {3, 0.15, 15},
		"gemini-4-hydrogen": {1.5, 0.075, 7.5},
	} {
		got, ok := p.Find(model)
		if !ok || got.Input != want[0] || got.CachedInput != want[1] || got.Output != want[2] {
			t.Errorf("%s: %+v (%v)", model, got, ok)
		}
	}
	// gemini-3.8-flash is cheaper until the end of 2026
	p.now = func() time.Time { return time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC) }
	if got, _ := p.Find("gemini-3.8-flash"); got.Input != 0.75 || got.Output != 3.75 || got.CachedInput != 0.075 {
		t.Errorf("until the end of 2026: %+v", got)
	}
	p.now = func() time.Time { return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) }
	if got, _ := p.Find("gemini-3.8-flash"); got.Input != 1.5 || got.Output != 7.5 || got.CachedInput != 0.15 || got.Model != "gemini-3.8-flash" {
		t.Errorf("from 2027: %+v", got)
	}
}

// An alias is answered by a real model: the call is priced by the one that answered.
func TestAnAliasIsPricedByTheModelThatAnswered(t *testing.T) {
	s := newStore(t)
	c := call("gemini-pro-latest", true, 1_000_000, 0, 1_000_000)
	c.ModelUsed = "models/gemini-4-carbon"
	s.RecordCall(c, nil)
	rep, _ := s.Report(Filter{}, "model")
	if len(rep.Groups) != 1 || rep.Groups[0].Key != "gemini-pro-latest" || rep.Groups[0].CostUSD == nil || !near(*rep.Groups[0].CostUSD, 24) {
		t.Fatalf("%+v", rep.Groups)
	}
	// one that does not say is priced by the alias itself, if the person set its price
	s.RecordCall(call("gemini-flash-latest", true, 1_000_000, 0, 0), nil)
	rep, _ = s.Report(Filter{}, "")
	if len(rep.WithoutCost) != 1 || rep.WithoutCost[0].Model != "gemini-flash-latest" {
		t.Errorf("without price: %+v", rep.WithoutCost)
	}
	if err := s.SetOverrides([]Price{{Model: "gemini-flash-latest", Input: 1.5, Output: 7.5}}); err != nil {
		t.Fatal(err)
	}
	s.RecordCall(call("gemini-flash-latest", true, 1_000_000, 0, 0), nil)
	rep, _ = s.Report(Filter{Model: "gemini-flash-latest"}, "")
	if rep.Totals.CostUSD == nil || !near(*rep.Totals.CostUSD, 1.5) {
		t.Errorf("cost = %v", rep.Totals.CostUSD)
	}
}
