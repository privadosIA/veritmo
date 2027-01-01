package capability

import (
	"fmt"
	"strings"
)

// summary.go: what a folder of models is worth on this machine, in a line: «38 models: 25 ready, 6 tight, 4 need another program, 3 do not fit», with the
// detail behind it. It is shown where a folder is chosen (the installer page, the check of the panel).

// SummaryItem is one model of the folder with what it does here.
type SummaryItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	NameEN string `json:"name_en,omitempty"`
	Fit    Fit    `json:"fit"`
}

// Summary counts the models of a folder by what they do on this machine. A model counts once, in the first of: needs another program, incomplete, does not
// fit, unknown, tight, ready. Others are the files that belong to no model of the catalog: nobody knows what they need.
type Summary struct {
	Total       int           `json:"total"`
	Ready       int           `json:"ready"`
	Tight       int           `json:"tight"`
	NeedProgram int           `json:"need_program"`
	Incomplete  int           `json:"incomplete"`
	Unfit       int           `json:"unfit"`
	Unknown     int           `json:"unknown"`
	Others      int           `json:"others"`
	Text        Text          `json:"text"`
	Items       []SummaryItem `json:"items"`
}

// Summarize counts the items and writes the line in both languages.
func Summarize(items []SummaryItem, others int) Summary {
	s := Summary{Items: items, Others: others, Total: len(items)}
	for _, it := range items {
		switch {
		case hasCode(it.Fit, ReasonMissingProgram):
			s.NeedProgram++
		case hasCode(it.Fit, ReasonIncompleteFile) || hasCode(it.Fit, ReasonMissingFiles):
			s.Incomplete++
		case it.Fit.Status == FitUnfit:
			s.Unfit++
		case it.Fit.Status == FitUnknown:
			s.Unknown++
		case it.Fit.Status == FitTight:
			s.Tight++
		default:
			s.Ready++
		}
	}
	one := func(n int, many, single string) string {
		if n == 1 {
			return single
		}
		return many
	}
	var es, en []string
	for _, p := range []struct {
		n                int
		es, es1, en, en1 string
	}{
		{s.Ready, "listos", "listo", "ready", "ready"},
		{s.Tight, "justos", "justo", "tight", "tight"},
		{s.NeedProgram, "necesitan otro programa", "necesita otro programa", "need another program", "needs another program"},
		{s.Incomplete, "incompletos", "incompleto", "incomplete", "incomplete"},
		{s.Unfit, "no caben", "no cabe", "do not fit", "does not fit"},
		{s.Unknown, "que no sabemos si irán", "que no sabemos si irá", "we do not know whether they will run", "we do not know whether it will run"},
	} {
		if p.n > 0 {
			es = append(es, fmt.Sprintf("%d %s", p.n, one(p.n, p.es, p.es1)))
			en = append(en, fmt.Sprintf("%d %s", p.n, one(p.n, p.en, p.en1)))
		}
	}
	switch {
	case s.Total == 0 && others == 0:
		s.Text = Text{ES: "No hay modelos en esa carpeta.", EN: "There are no models in that folder."}
	case s.Total == 0:
		s.Text = Text{
			ES: fmt.Sprintf("%d %s: no sabemos si irán.", others, one(others, "archivos que no son de ningún modelo del catálogo", "archivo que no es de ningún modelo del catálogo")),
			EN: fmt.Sprintf("%d %s: we do not know whether they will run.", others, one(others, "files that belong to no model of the catalog", "file that belongs to no model of the catalog"))}
	default:
		s.Text = Text{
			ES: fmt.Sprintf("%d %s: %s.", s.Total, one(s.Total, "modelos", "modelo"), strings.Join(es, ", ")),
			EN: fmt.Sprintf("%d %s: %s.", s.Total, one(s.Total, "models", "model"), strings.Join(en, ", "))}
		if others > 0 {
			s.Text.ES += fmt.Sprintf(" Y %d %s.", others, one(others, "archivos más que no son de ningún modelo del catálogo", "archivo más que no es de ningún modelo del catálogo"))
			s.Text.EN += fmt.Sprintf(" And %d more %s.", others, one(others, "files that belong to no model of the catalog", "file that belongs to no model of the catalog"))
		}
	}
	return s
}
