package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"veritmo/internal/capability"
	"veritmo/internal/platform/machine"
	"veritmo/internal/setup"
)

const machineUsage = `Usage: veritmo machine [--json] [--device auto|cpu|gpu:N] [--lang es|en] [--table-markdown|--tiers-markdown]

Gives the machine its tier (Mierder, Apañao, Majo or Bestia, with what works and what does not), then says what this computer is
(system, RAM, CPU, graphic cards) and what Veritmo can do with it, feature by feature:
yes, tight, yes-slow or tight-slow (they need part of the model in RAM and are slower), no, experimental, cpu-slow, cpu-impractical or not-measured, each with its reason. It reads the system
only; it installs and changes nothing. The same answer is served at GET /api/machine.

Flags:
`

// detectMachine reads the machine; a test replaces it with a recorded one.
var detectMachine = func(ctx context.Context) machine.Machine { return machine.Detect(ctx) }

// runMachine implements `veritmo machine`.
func runMachine(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("machine", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the report as JSON (the same as GET /api/machine)")
	device := fs.String("device", "", "auto (the first card, or the CPU without one), cpu (the view of a machine without a card) or gpu:N; by default the device the install in this folder was made for, and auto when there is none")
	lang := fs.String("lang", defaultLang(), "es or en")
	tiersMD := fs.Bool("tiers-markdown", false, "print the table of tiers of the README (in English) and exit; it reads no machine")
	tableMD := fs.Bool("table-markdown", false, "print the table of docs/INSTALL.md (in English) and exit; it reads no machine")
	fs.Usage = func() { fmt.Fprint(stderr, machineUsage); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(stderr, "machine: unexpected arguments")
		return 2
	}
	if *lang != "es" && *lang != "en" {
		fmt.Fprintf(stderr, "machine: --lang %q: use es or en\n", *lang)
		return 2
	}
	table, err := capability.Load()
	if err != nil {
		fmt.Fprintf(stderr, "machine: %v\n", err)
		return 1
	}
	if *tiersMD {
		fmt.Fprint(stdout, capability.TiersMarkdown(table))
		return 0
	}
	if *tableMD {
		fmt.Fprint(stdout, capability.Markdown(table))
		return 0
	}
	prefer := ""
	if *device == "" {
		*device = "auto"
		if rec, ok := setup.LoadRecord("."); ok && rec.Device != "" {
			*device, prefer = rec.Device, rec.Backend
		} else if ok {
			prefer = rec.Backend
		}
	}
	rep, err := capability.BuildReportFor(table, detectMachine(context.Background()), *device, prefer)
	if err != nil {
		fmt.Fprintf(stderr, "machine: %v\n", err)
		return 2
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			fmt.Fprintf(stderr, "machine: %v\n", err)
			return 1
		}
		return 0
	}
	writeMachineText(stdout, rep, *lang)
	return 0
}

// defaultLang is Spanish when the environment says so, English otherwise.
func defaultLang() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			if strings.HasPrefix(strings.ToLower(v), "es") {
				return "es"
			}
			return "en"
		}
	}
	return "en"
}

func pick(t capability.Text, lang string) string {
	if lang == "es" {
		return t.ES
	}
	return t.EN
}

func writeMachineText(w io.Writer, rep capability.Report, lang string) {
	es := lang == "es"
	say := func(esText, enText string) string {
		if es {
			return esText
		}
		return enText
	}
	// the tier first: headline, the invitation when it rests on the experimental, what works, what does not; the block ends at the first blank
	// line (the installer shows it as the top of its report)
	fmt.Fprintln(w, pick(rep.Tier.Headline, lang))
	if rep.Tier.Experimental {
		fmt.Fprintln(w, pick(rep.Tier.Invite, lang)) // the tier rests on the Vulkan builds, which nobody has run yet: it asks for a machine report
	}
	fmt.Fprintln(w, pick(rep.Tier.Can, lang))
	fmt.Fprintln(w, pick(rep.Tier.Cannot, lang))
	if rep.Tier.Slow != nil {
		fmt.Fprintln(w, pick(*rep.Tier.Slow, lang))
	}
	fmt.Fprintln(w)
	m := rep.Machine
	fmt.Fprintf(w, "%s: %s/%s, %s, %s\n", say("Máquina", "Machine"), m.OS, m.Arch, orUnknown(m.CPUModel, es), say(fmt.Sprintf("%d núcleos", m.Cores), fmt.Sprintf("%d cores", m.Cores)))
	fmt.Fprintf(w, "RAM: %s\n", gbText(m.RAMMB, es))
	if len(m.GPUs) == 0 {
		fmt.Fprintln(w, say("Tarjetas gráficas: ninguna", "Graphic cards: none"))
	}
	for i, g := range m.GPUs {
		x := ""
		if g.Experimental {
			x = say(" (experimental)", " (experimental)")
		}
		unified := ""
		if g.Unified {
			unified = say(", memoria unificada", ", unified memory")
		}
		if g.ComputeCap != "" {
			unified += say(", capacidad de cálculo ", ", compute capability ") + g.ComputeCap
		}
		fmt.Fprintf(w, "GPU %d: %s, %s%s, backend %s%s\n", i, g.Name, gbPtr(g.VRAMMB, es), unified, g.Backend, x)
	}
	if m.Vulkan {
		fmt.Fprintln(w, say("Vulkan: presente", "Vulkan: present"))
	}
	for _, n := range m.Notes {
		fmt.Fprintf(w, "%s %s\n", say("Nota:", "Note:"), n)
	}
	name := rep.Device.Name
	if name == "" {
		name = "-"
	}
	fmt.Fprintf(w, "%s: %s (%s)\n", say("Dispositivo", "Device"), rep.Device.Resolved, name)
	for _, a := range rep.Areas {
		fmt.Fprintf(w, "\n%s\n", pick(a.Title, lang))
		for _, v := range a.Verdicts {
			fmt.Fprintf(w, "  %-16s %s: %s\n", v.Verdict, pick(v.Title, lang), pick(v.Reason, lang))
		}
	}
	if rep.CPUNote != nil {
		// in both languages, the chosen one first: the installer shows this line as it is
		other := "es"
		if es {
			other = "en"
		}
		fmt.Fprintf(w, "\n%s\n%s\n", pick(*rep.CPUNote, lang), pick(*rep.CPUNote, other))
	}
}

func orUnknown(s string, es bool) string {
	if s == "" {
		if es {
			return "CPU desconocida"
		}
		return "unknown CPU"
	}
	return s
}

func gbText(mb int, es bool) string {
	if mb == 0 {
		if es {
			return "desconocida"
		}
		return "unknown"
	}
	return fmt.Sprintf("%.1f GB", float64(mb)/1024)
}

func gbPtr(mb *int, es bool) string {
	if mb == nil {
		if es {
			return "memoria desconocida"
		}
		return "memory unknown"
	}
	return gbText(*mb, es)
}
