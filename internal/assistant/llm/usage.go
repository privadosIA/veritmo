package llm

// usage.go: the meter of the language-model calls (change add-usage-costs). Every provider of this package records what each of its calls cost in
// tokens and time, through the Recorder the program installs: never the prompt or the answer, only counts. A provider built by For knows its task and
// its provider (CallMeta); one built by hand records the call under the task "other".

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Results of a call, as they are recorded.
const (
	ResultOK      = "ok"
	ResultRefused = "refused" // the provider refused the key or asked to slow down
	ResultError   = "error"
)

// TaskOther is the task of a call whose provider was not built by For.
const TaskOther = "other"

// CallMeta says whose call it is: the provider's task and identity. It is set by For on the providers it builds.
type CallMeta struct {
	Task         string
	ProviderID   string
	ProviderName string
	// Remote is true when the provider is not this machine.
	Remote bool
}

// Call is what is recorded of one chat call. Tokens are the provider's own figures; when it gives none the characters are recorded and Estimated is
// true (tokens are then characters / 4).
type Call struct {
	Time         time.Time
	Task         string
	ProviderID   string
	ProviderName string
	Remote       bool
	Model        string
	// ModelUsed is the model that answered when the provider says so and it is not the one asked for (an alias): its price is looked up first.
	ModelUsed    string
	TokensIn     int
	TokensCached int
	TokensOut    int
	CharsIn      int
	CharsOut     int
	Estimated    bool
	Duration     time.Duration
	Result       string
	// ProviderCost is the cost in USD the provider itself reported (OpenRouter), nil when it did not.
	ProviderCost *float64
	Project      string
	Job          string
	// Device is where a local model ran: "gpu", "split" or "cpu"; empty when it is not known or the call was remote.
	Device string
}

// Compression is what is recorded of one compression of a prompt by the compressor of the build (the private build's).
type Compression struct {
	Time      time.Time
	Tool      string
	Kind      string
	Profile   string
	Engine    string
	Result    string
	CharsIn   int
	CharsOut  int
	TokensIn  int
	TokensOut int
	Duration  time.Duration
	EventID   string
}

// Results of a compression.
const (
	CompressionShrunk    = "shrunk"
	CompressionNotShrunk = "not_shrunk"
	CompressionDown      = "down"
	CompressionRefused   = "refused"
	CompressionTooLarge  = "too_large"
)

// Recorder keeps the calls and the compressions. RecordCall gets the compressions that fed the call (their saving is counted at the price of its
// model); RecordCompression is for one that fed no call. Both must be quick and must never fail the call: a recorder that cannot write logs it.
type Recorder interface {
	RecordCall(c Call, fed []Compression)
	RecordCompression(c Compression)
}

var (
	recMu     sync.RWMutex
	installed Recorder
)

// SetRecorder installs the meter every provider reports to; nil removes it.
func SetRecorder(r Recorder) {
	recMu.Lock()
	installed = r
	recMu.Unlock()
}

// ReleaseRecorder removes the meter if r is still the one installed (another server may have installed its own since).
func ReleaseRecorder(r Recorder) {
	recMu.Lock()
	if installed == r {
		installed = nil
	}
	recMu.Unlock()
}

func currentRecorder() Recorder {
	recMu.RLock()
	defer recMu.RUnlock()
	return installed
}

type usageKey struct{}

type usageTag struct{ project, job string }

// WithUsage tags the calls made under the context with the project and the job they belong to (either may be empty).
func WithUsage(ctx context.Context, project, job string) context.Context {
	if project == "" && job == "" {
		return ctx
	}
	if t, ok := ctx.Value(usageKey{}).(usageTag); ok { // keep what an outer caller said when this one says less
		if project == "" {
			project = t.project
		}
		if job == "" {
			job = t.job
		}
	}
	return context.WithValue(ctx, usageKey{}, usageTag{project, job})
}

// UsageFrom is the project and the job a context was tagged with.
func UsageFrom(ctx context.Context) (project, job string) {
	t, _ := ctx.Value(usageKey{}).(usageTag)
	return t.project, t.job
}

type collectorKey struct{}

// collector gathers the compressions of one call while its request is prepared.
type collector struct {
	mu  sync.Mutex
	got []Compression
}

// NoteCompression records a compression: when it happens while a call is prepared it is kept with that call, else it is recorded on its own.
func NoteCompression(ctx context.Context, c Compression) {
	if c.Time.IsZero() {
		c.Time = time.Now().UTC()
	}
	if col, ok := ctx.Value(collectorKey{}).(*collector); ok {
		col.mu.Lock()
		col.got = append(col.got, c)
		col.mu.Unlock()
		return
	}
	if r := currentRecorder(); r != nil {
		r.RecordCompression(c)
	}
}

// metering is one call being measured.
type metering struct {
	rec   Recorder
	meta  CallMeta
	start time.Time
	col   *collector
}

// startMeter begins measuring a call; it returns the context to send the call under (which gathers the compressions) and the meter, or the context
// unchanged and nil when no recorder is installed.
func startMeter(ctx context.Context, meta *CallMeta) (context.Context, *metering) {
	rec := currentRecorder()
	if rec == nil {
		return ctx, nil
	}
	m := &metering{rec: rec, start: time.Now(), col: &collector{}}
	if meta != nil {
		m.meta = *meta
	}
	if m.meta.Task == "" {
		m.meta.Task = TaskOther
	}
	return context.WithValue(ctx, collectorKey{}, m.col), m
}

// finish records the call. req is the request as it was sent (after the compression), resp what came back, err the failure of the call.
func (m *metering) finish(ctx context.Context, req Request, resp Response, err error, device string) {
	if m == nil {
		return
	}
	project, job := UsageFrom(ctx)
	c := Call{
		Time: m.start.UTC(), Task: m.meta.Task, ProviderID: m.meta.ProviderID, ProviderName: m.meta.ProviderName, Remote: m.meta.Remote, Model: req.Model, ModelUsed: usedModel(req.Model, resp.Model),
		TokensIn: resp.TokensIn, TokensCached: resp.TokensCached, TokensOut: resp.TokensOut, CharsIn: len(req.System) + len(req.User), CharsOut: len(resp.Text),
		Duration: time.Since(m.start), Result: ResultOK, ProviderCost: resp.Cost, Project: project, Job: job, Device: device,
	}
	switch {
	case err == nil:
	case errors.Is(err, ErrKeyRejected), errors.Is(err, ErrRateLimited):
		c.Result = ResultRefused
	default:
		c.Result = ResultError
	}
	if c.Result == ResultOK && c.TokensIn == 0 && c.TokensOut == 0 {
		// the provider reported no usage: characters / 4, and the page says so
		c.Estimated = true
		c.TokensIn, c.TokensOut = (c.CharsIn+3)/4, (c.CharsOut+3)/4
	}
	m.col.mu.Lock()
	fed := m.col.got
	m.col.mu.Unlock()
	m.rec.RecordCall(c, fed)
}

// usedModel is the model the provider says answered, when it differs from the one asked for.
func usedModel(asked, answered string) string {
	if answered == "" || answered == asked {
		return ""
	}
	return answered
}
