package licence

import (
	"encoding/json"
	"strings"
	"testing"
)

var withTerms = []string{MiniMaxH3Community, Krea2Community, FluxDevNonCommercial, FluxNonCommercial, AceMusicFlashCommunity, Yue2NonCommercial, NvidiaOpenModel, Llama3Community, StabilityCommunity}

// Every licence that carries a summary, territory, policy or request in English has it in Spanish, and none in Spanish is left over: the page in Spanish never shows
// the English of a licence that was translated (it was seen in English on the Spanish page).
func TestEveryLicenceWithTermsIsReadInSpanish(t *testing.T) {
	for _, id := range withTerms {
		en, ok := Known(id)
		if !ok {
			t.Fatalf("%s: not a known licence", id)
		}
		es, ok := Spanish(id)
		if !ok {
			t.Errorf("%s: no Spanish", id)
			continue
		}
		for _, p := range []struct{ name, en, es string }{{"summary", en.Summary, es.Summary}, {"territory", en.Territory, es.Territory}, {"policy", en.Policy, es.Policy}, {"request", en.Request, es.Request}} {
			if (p.en == "") != (p.es == "") {
				t.Errorf("%s %s: English there %v, Spanish there %v: one is there and the other is not", id, p.name, p.en != "", p.es != "")
			}
		}
	}
	if len(spanish) != len(withTerms) {
		t.Errorf("a licence was added to the Spanish ones or taken out of the test: %d", len(spanish))
	}
}

// The Terms carry the Spanish wherever they come from (Known, or the variable the engines and the songs use), and it is the one source: the same text.
func TestTheTermsCarryTheSpanishOfTheOnlySource(t *testing.T) {
	for _, id := range withTerms {
		k, _ := Known(id)
		es, _ := Spanish(id)
		if k.SummaryES != es.Summary || k.TerritoryES != es.Territory || k.PolicyES != es.Policy || k.RequestES != es.Request {
			t.Errorf("%s: the Terms and the table say different things: %+v", id, k)
		}
		if k.Summary == "" || k.SummaryES == "" {
			t.Errorf("%s: no summary in both languages", id)
		}
	}
	// the variables that are used directly are the same as Known
	for name, v := range map[string]Terms{"stability": StabilityCommunityTerms, "minimax": MiniMaxH3CommunityTerms} {
		if v.SummaryES == "" {
			t.Errorf("%s: a direct use of the Terms has no Spanish", name)
		}
	}
	if MiniMaxH3CommunityTerms.TerritoryES == "" || MiniMaxH3CommunityTerms.PolicyES == "" || !strings.Contains(MiniMaxH3CommunityTerms.RequestES, MiniMaxH3RequestURL) {
		t.Errorf("MiniMax says its territory, policy and request in Spanish: %+v", MiniMaxH3CommunityTerms)
	}
	// English stays what it was: the English of MiniMax is the text that counts
	if !strings.HasPrefix(MiniMaxH3CommunityTerms.Territory, "Licensed only for the Applicable Territory") {
		t.Error("the English is not touched")
	}
}

// They go out as territory_es, policy_es and request_es, and only where there is something: a licence with no Spanish has none of them.
func TestTheSpanishGoesOutInItsOwnFieldsAndOnlyWhenThereIsSome(t *testing.T) {
	raw, err := json.Marshal(MiniMaxH3CommunityTerms)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	for _, k := range []string{"summary_es", "territory_es", "policy_es", "request_es", "territory", "policy", "request"} {
		if s, _ := m[k].(string); s == "" {
			t.Errorf("%s is not sent", k)
		}
	}
	raw, _ = json.Marshal(Terms{ID: "x", Name: "X", Commercial: Yes, Summary: "s"})
	for _, k := range []string{"territory_es", "policy_es", "request_es", "summary_es"} {
		if strings.Contains(string(raw), k) {
			t.Errorf("%s is sent with nothing in it: %s", k, raw)
		}
	}
	// a licence of the catalog that is not in the table keeps what it had
	if got := withSpanish(Terms{ID: "other", SummaryES: "la nota del catálogo"}); got.SummaryES != "la nota del catálogo" {
		t.Errorf("%+v", got)
	}
}
