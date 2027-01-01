package looks

import (
	"bytes"
	"context"
	"image/png"
	"testing"
)

// A film asked for at 1920x1080 fills the frame: the page is drawn at 1280x720 and captured larger. At 1280x720 nothing changes.
func TestAFilmAt1920x1080FillsTheFrame(t *testing.T) {
	browser := browserPath(t)
	for _, look := range []string{Diagram, Comic, Miniature} {
		plan, song := sheetFilm(t, look, []sheetScene{{set: "street", light: "night", shot: "orbit", does: "wait", text: "te espero aquí", objects: []string{Figure, "car"}}})
		song.Vertical = false
		codes := []string{RuleCode(look, plan.Scenes[0])}
		history, err := History(context.Background(), browser, look, song, codes)
		if err != nil {
			t.Fatal(look, err)
		}
		p, err := ScenePage(look, song, codes, 0, history)
		if err != nil {
			t.Fatal(look, err)
		}
		Extend(&p)
		if p.Scale != 0 || p.Width != Width {
			t.Fatalf("%s: a page of 1280x720 is changed: %d at %v", look, p.Width, p.Scale)
		}
		p.Width, p.Height = 1920, 1080 // as the render, the frame and the preview do: the size of the piece, and then Extend
		Extend(&p)
		s := session(t, p)
		picture, err := png.Decode(bytes.NewReader(frame(t, s, 3)))
		s.Close()
		if err != nil {
			t.Fatal(look, err)
		}
		if size := picture.Bounds().Size(); size.X != 1920 || size.Y != 1080 {
			t.Fatalf("%s: the frame is %v", look, size)
		}
		white := 0
		for y := 740; y < 1060; y += 20 {
			for x := 1300; x < 1900; x += 20 {
				if r, g, b, _ := picture.At(x, y).RGBA(); r == 0xffff && g == 0xffff && b == 0xffff {
					white++
				}
			}
		}
		if white > 20 {
			t.Errorf("%s: %d of 480 points past 1280x720 are white: the picture does not fill the frame", look, white)
		}
	}
}
