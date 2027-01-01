package main

// agemodel.go: `veritmo age-model`: which model checks the ages in the descriptions, and the age test on one of the person's (openspec change
// choose-age-check-model). The same as GET /api/assist/age-models, its verify job and the age_check_model setting.

import (
	"context"
	"flag"
	"fmt"
	"io"
	"time"

	"veritmo/internal/assistant/describe"
	"veritmo/internal/assistant/llm"
	"veritmo/internal/platform/settings"
)

const ageModelUsage = `usage:
  veritmo age-model list
  veritmo age-model verify [--provider id] <model>
  veritmo age-model use [--provider id] <model>
  veritmo age-model use --auto`

func runAgeModel(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, ageModelUsage)
		return 2
	}
	fs := flag.NewFlagSet("age-model", flag.ContinueOnError)
	fs.SetOutput(stderr)
	provider := fs.String("provider", "", "the provider the model is on (empty: the built-in Ollama)")
	auto := fs.Bool("auto", false, "leave the choice automatic")
	if fs.Parse(args[1:]) != nil {
		return 2
	}
	ctx := context.Background()
	d := describe.FromEnv()
	fail := func(err error) int {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	switch {
	case args[0] == "list" && fs.NArg() == 0:
		for _, m := range d.AgeModelList(ctx) {
			state := "not verified"
			if m.VerifiedBy != "" {
				state = fmt.Sprintf("verified (%s, %d of %d)", m.VerifiedBy, m.Right, m.Of)
				if m.VerifiedWith != "" && m.VerifiedAt != nil {
					state = fmt.Sprintf("verified (%s, %d of %d, measured %s with %s)", m.VerifiedBy, m.Right, m.Of, m.VerifiedAt.Format(time.DateOnly), m.VerifiedWith)
				}
			}
			if !m.Fits {
				state += ", does not fit now"
			}
			mark := " "
			if m.Chosen {
				mark = "*"
			}
			fmt.Fprintf(stdout, "%s %-12s %-40s %s\n", mark, m.Provider, m.Model, state)
		}
		if _, chosen := settings.ChosenAgeModel(); !chosen {
			fmt.Fprintln(stdout, "the choice is automatic")
		}
		return 0
	case args[0] == "verify" && fs.NArg() == 1:
		fmt.Fprintf(stderr, "testing %s with about %d calls\n", fs.Arg(0), describe.AgeTestCalls())
		res, err := d.VerifyAgeModel(ctx, *provider, fs.Arg(0), func(done, total int) {
			if done%10 == 0 || done == total {
				fmt.Fprintf(stderr, "%d of %d\n", done, total)
			}
		})
		if err != nil {
			return fail(err)
		}
		for _, g := range res.Groups {
			fmt.Fprintf(stdout, "%-10s %d of %d\n", g.Group, g.Right, g.Of)
		}
		if !res.Passed {
			fmt.Fprintln(stdout, "it does not pass: it cannot check ages")
			return 1
		}
		fmt.Fprintln(stdout, "it passes: it can be chosen with veritmo age-model use")
		return 0
	case args[0] == "use" && *auto && fs.NArg() == 0:
		if err := settings.SetAgeModel(settings.AgeModelRef{}); err != nil {
			return fail(err)
		}
		return 0
	case args[0] == "use" && !*auto && fs.NArg() == 1:
		ref := settings.AgeModelRef{Provider: *provider, Model: fs.Arg(0)}
		if ref.ProviderID() != settings.BuiltinID {
			if _, err := llm.Direct(llm.TaskAgeCheck, ref.ProviderID()); err != nil {
				return fail(err)
			}
		}
		for _, m := range d.AgeModelList(ctx) {
			if m.Provider == ref.ProviderID() && m.Model == ref.Model && m.VerifiedBy != "" {
				if err := settings.SetAgeModel(ref); err != nil {
					return fail(err)
				}
				return 0
			}
		}
		return fail(fmt.Errorf("%s has not passed the age test: veritmo age-model verify %s", ref.Model, ref.Model))
	}
	fmt.Fprintln(stderr, ageModelUsage)
	return 2
}
