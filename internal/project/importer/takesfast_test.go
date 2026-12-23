package importer

import "testing"

func TestAClipAsksForFastSpeechOnlyWhenItsLinesNeedIt(t *testing.T) {
	line := "one two three four five six seven eight nine ten eleven twelve thirteen"
	for _, c := range []struct {
		text string
		fast bool
	}{{"one two three", false}, {line, true}} {
		s := &sceneSettings{duration: 5, timedLines: []timedLine{{kind: "dialogue", text: c.text}}}
		if s.fastSpeech() != c.fast {
			t.Errorf("%q: fast %v", c.text, !c.fast)
		}
	}
}
