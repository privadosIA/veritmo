package setup

import (
	"testing"

	"veritmo/internal/platform/licence"
)

// Every licence that carries a summary, territory, policy or request in English has it in Spanish, and none in Spanish is left over: the page in Spanish never shows
// the English of a licence that was translated (it was seen in English on the Spanish page).
func TestEveryLicenceWithTermsIsReadInSpanish(t *testing.T) {
	for _, id := range []string{licence.MiniMaxH3Community, licence.Krea2Community, licence.FluxDevNonCommercial, licence.FluxNonCommercial, licence.AceMusicFlashCommunity,
		licence.Yue2NonCommercial, licence.NvidiaOpenModel, licence.Llama3Community, licence.StabilityCommunity} {
		en, ok := licence.Known(id)
		if !ok {
			t.Fatalf("%s: not a known licence", id)
		}
		es, ok := spanishLicences[id]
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
	if len(spanishLicences) != 9 {
		t.Errorf("a licence was added to the Spanish ones or taken out of the test: %d", len(spanishLicences))
	}
}
