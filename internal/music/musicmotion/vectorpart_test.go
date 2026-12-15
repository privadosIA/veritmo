package musicmotion

import "testing"

func TestPart_IsVectorLooksForTheModelScriptOnly(t *testing.T) {
	for frag, want := range map[string]bool{
		`<div></div><script type="application/json" data-vector-model>{}</script>`: true,
		`<SCRIPT data-vector-model="1">{"a":1}</SCRIPT>`:                           true,
		"<script\n  data-vector-model\n>{}</script>":                               true,
		`<script>window.__partSeek=function(){};</script>`:                         false,
		`<div data-vector-model></div>`:                                            false,
		`<script data-vector-modelx>{}</script>`:                                   false,
		``:                                                                         false,
	} {
		if got := (Part{Fragment: frag}).IsVector(); got != want {
			t.Errorf("%q: IsVector = %v, want %v", frag, got, want)
		}
	}
}
