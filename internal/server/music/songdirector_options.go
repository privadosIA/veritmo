package music

// songdirector_options.go: when the director's pieces end with faults the model did not put right, the answer lists what the person can use instead: the
// models installed in Ollama that are larger than the one that wrote, and every provider saved in the settings (with its model). Nothing here is typed from
// memory by the person: each option is what this server has, and the request that writes the prompts takes its `provider` and `model` as they are.

import (
	"context"
	"fmt"
	"slices"
	"time"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/assistant/llm"
	"veritmo/internal/music/director"
	"veritmo/internal/platform/edition"
	"veritmo/internal/platform/settings"
)

// directorOption is a model the director could write with: pass `provider` and `model` in the request that writes the prompts.
type directorOption struct {
	// Provider is the id of the provider ("ollama" is the built-in one) and Name what the settings call it.
	Provider string `json:"provider"`
	Name     string `json:"name"`
	// Model is what to send as `model`: an Ollama model or the text model saved with the provider.
	Model string `json:"model"`
	// Remote is true when the provider is not this machine: the prompts, the lyrics and the idea leave it. Consented says whether the person agreed to send
	// data to its address (without it the request is refused until they do, in the routing settings).
	Remote    bool `json:"remote"`
	Consented bool `json:"consented,omitempty"`
	// SizeBytes and Fits are of an Ollama model: Fits is whether it passes the assistant's memory rule with the memory free now.
	SizeBytes int64 `json:"size_bytes,omitempty"`
	Fits      *bool `json:"fits,omitempty"`
	// Default is true on the option that is what a request with no `provider` and `model` uses: the one the assistant task is routed to now.
	Default bool `json:"default,omitempty"`
}

// maxLocalOptions is how many Ollama models are offered: the ones that fit first, the largest first.
const maxLocalOptions = 4

// directorOptions is what can write the pieces better than what did: the Ollama models larger than the one that wrote the faulty pieces (all of them when
// that one is not an Ollama model here) and the saved providers that have a text model. Models that cannot be listed (Ollama is not answering) are left
// out, so the list is never made of guesses.
func (h *Handler) directorOptions(ctx context.Context, d director.Direction) []directorOption {
	_, out := h.directorChoices(ctx, d)
	return out
}

// defaultDirector is the model a request that names none writes with: the provider the assistant task is routed to, with the text model it declares, or the
// Ollama model of the server (VERITMO_ASSIST_MODEL, otherwise the default one) for the built-in provider. Nil when the routing cannot be resolved.
func defaultDirector() *directorOption {
	res, err := llm.For(settings.TaskAssistant, "")
	if err != nil {
		return nil
	}
	model := res.Model
	if model == "" {
		model = assist.FromEnv("").Model
	}
	o := &directorOption{Provider: res.ID, Name: res.Name, Model: model, Remote: res.Remote, Default: true}
	o.Consented = res.Remote && settings.Acknowledged(res.ID, res.Host)
	return o
}

// directorChoices is the model that writes by default and the options (see directorOptions).
func (h *Handler) directorChoices(ctx context.Context, d director.Direction) (*directorOption, []directorOption) {
	wrote, writer := faultyWriter(d)
	var out []directorOption
	def := defaultDirector()

	list := h.directorModels
	if list == nil {
		list = func(ctx context.Context) ([]assist.ModelInfo, error) { return assist.FromEnv("").ListModels(ctx) }
	}
	lctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	models, err := list(lctx)
	cancel()
	if err == nil {
		var floor int64 // the size of the model that wrote: only larger ones are an improvement
		if writer == "" || writer == settings.BuiltinID {
			for _, m := range models {
				if m.Name == wrote {
					floor = m.SizeBytes
				}
			}
		}
		var local []directorOption
		ol := settings.Ollama()
		for _, m := range models {
			if m.SizeBytes <= floor || (writer == "" || writer == settings.BuiltinID) && m.Name == wrote {
				continue
			}
			fits := m.Fits
			local = append(local, directorOption{Provider: settings.BuiltinID, Name: "Ollama", Model: m.Name, Remote: ol.Remote, Consented: ol.Remote && settings.Acknowledged(settings.BuiltinID, ol.Host), SizeBytes: m.SizeBytes, Fits: &fits})
		}
		slices.SortStableFunc(local, func(a, b directorOption) int {
			if *a.Fits != *b.Fits {
				if *a.Fits {
					return -1
				}
				return 1
			}
			switch {
			case a.SizeBytes > b.SizeBytes:
				return -1
			case a.SizeBytes < b.SizeBytes:
				return 1
			}
			return 0
		})
		if len(local) > maxLocalOptions {
			local = local[:maxLocalOptions]
		}
		out = append(out, local...)
	}
	for _, p := range settings.Providers() {
		if p.TextModel == "" || !edition.ProviderHostAllowed(p.BaseURL) || (p.ID == writer && p.TextModel == wrote) {
			continue
		}
		remote := settings.Remote(p.BaseURL)
		out = append(out, directorOption{Provider: p.ID, Name: p.Name, Model: p.TextModel, Remote: remote, Consented: remote && settings.Acknowledged(p.ID, p.BaseURL)})
	}
	if def != nil {
		for i := range out {
			out[i].Default = out[i].Provider == def.Provider && out[i].Model == def.Model
		}
	}
	return def, out
}

// faultyWriter is the model (and its provider) that wrote the pieces that ended with faults, the one that appears the most; empty when none says.
func faultyWriter(d director.Direction) (model, provider string) {
	type key struct{ model, provider string }
	count := map[key]int{}
	var best key
	for _, p := range d.Pieces {
		if len(p.Review) == 0 || p.Model == "" {
			continue
		}
		k := key{p.Model, p.Provider}
		count[k]++
		if count[k] > count[best] {
			best = k
		}
	}
	return best.model, best.provider
}

// suggestionFor says what the answer offers: the options when there are some, and where to get one when there are none.
func suggestionFor(review, fallback int, options []directorOption) string {
	head := fmt.Sprintf("%d pieces have faults the model did not put right and %d were written by the fallback: the model that wrote them is too small for the director", review, fallback)
	if len(options) > 0 {
		return head + "; `default` is the model a request with none uses: write them again with one of `options` (send its `provider` and `model` in the request that writes the prompts, with `only_review: true` to write again just the pieces of `review_pieces`, or `pieces: [..]` for the ones you choose), or route the assistant task to it in the routing settings"
	}
	return head + ", and this server has no larger model to offer: install one in Ollama (a 27B to 32B if it fits the GPUs) or add a provider with a text model in the settings, then write them again"
}
