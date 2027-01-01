package capability

import (
	"strings"

	"veritmo/internal/platform/machine"
)

// MachineReportURL is where a machine report goes: the form of the public repository. One constant: the invitation of `veritmo machine` and the
// setup page (which opens it, never uploads anything) both give this address.
const MachineReportURL = "https://github.com/privadosIA/veritmo/issues/new?template=machine-report.yml"

// Tier is the one line a machine gets before any detail: how far it goes with Veritmo, in a name with a joke and two plain sentences.
//
// TONE. The joke is in the NAME of the tier and it is about the MACHINE ("Potato"), never about the person. Everything else (the headline
// apart from the name, "can" and "cannot") is plain and kind: it says what works and what does not, and never speaks of the user's skill,
// taste or money. Keep it so when changing the strings below (the spec, openspec/specs/machine-capabilities, says the same).
// The mark "(experimental: ...)" is a plain statement about the engine, and the invitation to send a machine report is kind and about trying
// it out: neither says anything about the person.
type Tier struct {
	Level    int  `json:"level"` // 1 to 4
	Name     Text `json:"name"`
	Headline Text `json:"headline"` // "Tu equipo es nivel Mierder 🥔"; with the mark when Experimental
	// Invite asks for a machine report; empty unless Experimental.
	Invite Text `json:"invite"`
	Can    Text `json:"can"`    // what works, from the areas with something that fits
	Cannot Text `json:"cannot"` // what does not, from the areas where nothing fits
	// Experimental is true when the tier rests on a row that fits only as `experimental`: the Vulkan builds, which no card has run yet.
	Experimental bool `json:"experimental"`
	// Slow lists, apart, what runs only in the low-VRAM mode (part of the model in RAM, slower); empty when nothing does.
	Slow *Text `json:"slow,omitempty"`
}

// tierNames are the four tiers, from the first (every machine reaches it) to the last.
var tierNames = [5]Text{
	{},
	{ES: "Mierder 🥔", EN: "Potato 🥔"},
	{ES: "Apañao", EN: "Decent"},
	{ES: "Majo", EN: "Solid"},
	{ES: "Bestia", EN: "Beast"},
}

// areaNames are what each area is called in the summary: the AI ones are named so, because motion graphics and lyrics work anywhere.
var areaNames = map[string]Text{
	"pictures": {ES: "imágenes con IA", EN: "AI pictures"},
	"retouch":  {ES: "retoque con IA", EN: "AI retouch"},
	"video":    {ES: "vídeo con IA", EN: "AI video"},
	"music":    {ES: "música con IA", EN: "AI music"},
	"3d":       {ES: "modelos 3D", EN: "3D models"},
	"motion":   {ES: "gráficos animados", EN: "motion graphics"},
	"lyrics":   {ES: "letras de canciones", EN: "song lyrics"},
}

// areasOnAnything are the areas that need no video memory: a row of them fitting says nothing about the card.
var areasOnAnything = map[string]bool{"motion": true, "lyrics": true}

// fits says whether a verdict is a way the feature runs on this machine: yes, tight, experimental (Vulkan not yet measured) or either of them in the slow mode.
func fits(v string) bool {
	return v == Yes || v == Tight || v == Experimental || v == YesSlow || v == TightSlow
}

// ComputeTier gives the machine its tier from the verdicts of the table: the highest tier whose anchor rows, and those of every lower
// tier, all fit. Tier 1 has no anchors. A row that is not measured does not fit, so a backend the table lacks keeps a machine below the tier of
// the rows that need it. MiniMax H3 is not an anchor (its licence excludes four territories, so no tier depends on it); where a row has a lower-resolution figure, that verdict is `no`.
func ComputeTier(t Table, vs []Verdict) Tier {
	verdict := map[string]string{}
	for _, v := range vs {
		verdict[v.ID] = v.Verdict
	}
	level := 1
	for n := 2; n <= 4; n++ {
		ok := true
		for _, r := range t {
			if r.Tier != 0 && r.Tier <= n && !fits(verdict[r.ID]) {
				ok = false
				break
			}
		}
		if !ok {
			break
		}
		level = n
	}
	// the tier rests on the experimental if an anchor it needed (its own or a lower tier's) fits only as such; only Vulkan gives that verdict
	experimental := false
	for _, r := range t {
		if r.Tier != 0 && r.Tier <= level && verdict[r.ID] == Experimental {
			experimental = true
		}
	}
	can, cannot := summary(t, verdict)
	name := tierNames[level]
	tr := Tier{
		Level:    level,
		Name:     name,
		Headline: Text{ES: "Tu equipo es nivel " + name.ES, EN: "Your machine is " + name.EN + " tier"},
		Can:      can,
		Cannot:   cannot,
	}
	var slowES, slowEN []string
	for _, r := range t {
		if v := verdict[r.ID]; v == YesSlow || v == TightSlow {
			slowES, slowEN = append(slowES, r.Title.ES), append(slowEN, r.Title.EN)
		}
	}
	if len(slowES) > 0 {
		tr.Slow = &Text{
			ES: "Va más lento, con parte del modelo en la RAM: " + strings.Join(slowES, "; ") + ".",
			EN: "Slower, with part of the model in RAM: " + strings.Join(slowEN, "; ") + ".",
		}
	}
	if experimental {
		tr.Experimental = true
		tr.Headline.ES += " (experimental: Vulkan sin probar en tu tarjeta)"
		tr.Headline.EN += " (experimental: Vulkan untested on your card)"
		tr.Invite = Text{
			ES: "Si lo pruebas, mándanos un informe de equipo: " + MachineReportURL,
			EN: "If you try it, send us a machine report: " + MachineReportURL,
		}
	}
	return tr
}

// summary says what works and what does not, area by area. An AI area works when one of its rows that needs video memory fits; motion
// graphics and lyrics work when any row of them does. Music videos are named when both of those work, which is what makes one.
func summary(t Table, verdict map[string]string) (can, cannot Text) {
	works := map[string]bool{}
	for _, r := range t {
		if !fits(verdict[r.ID]) {
			continue
		}
		if areasOnAnything[r.Area] || (r.VRAMMB != nil && *r.VRAMMB > 0) {
			works[r.Area] = true
		}
	}
	var yes, no []Text
	if works["motion"] && works["lyrics"] {
		yes = append(yes, Text{ES: "videoclips de música", EN: "music videos"})
	}
	for _, a := range areaOrder {
		if _, known := areaNames[a.id]; !known {
			continue
		}
		if works[a.id] {
			yes = append(yes, areaNames[a.id])
		} else {
			no = append(no, areaNames[a.id])
		}
	}
	can = Text{ES: "Funciona: " + list(yes, true) + ".", EN: "It runs: " + list(yes, false) + "."}
	if len(no) == 0 {
		return can, Text{ES: "Ninguna de las áreas se queda fuera (que algún modelo grande no quepa es otra cosa).", EN: "No area is left out (a big model that does not fit is another matter)."}
	}
	return can, Text{ES: "No cabe: " + list(no, true) + ".", EN: "It does not fit: " + list(no, false) + "."}
}

// list joins names as "a, b y c" (Spanish) or "a, b and c".
func list(ts []Text, es bool) string {
	names := make([]string, len(ts))
	for i, t := range ts {
		names[i] = t.EN
		if es {
			names[i] = t.ES
		}
	}
	and := " and "
	if es {
		and = " y "
	}
	switch len(names) {
	case 0:
		return "-"
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + and + names[len(names)-1]
}

// TiersMarkdown is the table of tiers of the README, in English: for each tier its name, the anchor rows that must fit and a minimum as an
// example (the smallest NVIDIA card, with plenty of RAM, that reaches it, and the RAM its anchors need). It is worked out from the anchors of
// the table, so it changes with them; `veritmo machine --tiers-markdown` prints it and scripts/check-capability-table.sh compares it with the README.
func TiersMarkdown(t Table) string {
	var b strings.Builder
	b.WriteString("| Tier | Name | Reached when these run | A machine that gets there, for example |\n|---|---|---|---|\n")
	for n := 1; n <= 4; n++ {
		name := tierNames[n].EN + " (" + strings.TrimSuffix(tierNames[n].ES, " 🥔") + ")"
		var anchors []string
		ramMB := 0
		for _, r := range t {
			if r.Tier != n {
				continue
			}
			anchors = append(anchors, r.Title.EN)
		}
		for _, r := range t {
			if r.Tier != 0 && r.Tier <= n && r.RAMMB > ramMB {
				ramMB = r.RAMMB
			}
		}
		if n == 1 {
			b.WriteString("| 1 | " + name + " | Motion graphics, music videos and song lyrics: they run on anything | any machine, with a card or without one |\n")
			continue
		}
		reached := strings.Join(anchors, "; ")
		if n > 2 {
			reached = "Everything of tier " + itoa(n-1) + ", and " + reached
		}
		min := "a card with " + itoa(minCardGB(t, n)) + " GB of video memory"
		if ramMB > 8*1024 {
			min += " and " + gb(ramMB) + " of RAM"
		}
		b.WriteString("| " + itoa(n) + " | " + name + " | " + reached + " | " + min + " |\n")
	}
	return b.String()
}

// cardSizesGB are the video memory sizes cards are sold with: a minimum is stated as one of them, not as an odd figure ("a card with 8 GB").
var cardSizesGB = []int{2, 3, 4, 6, 8, 10, 12, 16, 20, 24, 32, 48, 64, 96}

// minCardGB is the smallest card of the usual sizes, an NVIDIA one with 64 GB of RAM around it, that reaches the tier.
func minCardGB(t Table, tier int) int {
	for _, g := range cardSizesGB {
		m := machine.Machine{RAMMB: 64 * 1024, Vulkan: true, GPUs: []machine.GPU{{Vendor: machine.VendorNVIDIA, Name: "NVIDIA", VRAMMB: intp(g * 1024), Backend: machine.BackendCUDA}}}
		if ComputeTier(t, Evaluate(t, m, &m.GPUs[0])).Level >= tier {
			return g
		}
	}
	return 0
}
