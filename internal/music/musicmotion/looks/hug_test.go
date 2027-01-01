package looks

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"testing"
)

// Two who hug look at each other, their heads side by side and never past one another, each with its wrists round the back of the other, and no
// forearm through it (add-vertical-films, the owner's review of group 3).
func TestTwoWhoHug(t *testing.T) {
	s := open(t, Diagram, "look.shape({name:'figure', does:'hug'});look.shape({name:'figure', does:'hug'});")
	frame(t, s, 1)
	var got []struct{ At, Heads, Ahead, Reach, Through float64 }
	if err := s.EvalJSON(context.Background(), `JSON.stringify((function () {
		var F = Looks.figure, a = F.make({ does: 'hug', hug: 'first' }), b = F.make({ does: 'hug', hug: 'second' });
		b.move(F.HUG.gap, -F.HUG.side);
		return [2.5, 4, 6, 9, 14].map(function (at) {
			var A = a.at(at).P, B = b.at(at).P, through = 0;
			// a forearm of one in the trunk of the other: an ellipse 10 cm deep and 15 wide round its spine
			[[A, B], [B, A]].forEach(function (two) {
				[[12, 13], [18, 19]].forEach(function (arm) {
					for (var i = 0; i <= 20; i++) {
						var p = [0, 1, 2].map(function (c) { return two[0][arm[0]][c] * (1 - i / 20) + two[0][arm[1]][c] * i / 20; });
						for (var k = 0; k <= 20; k++) {
							var c = [0, 1, 2].map(function (n) { return two[1][0][n] * (1 - k / 20) + two[1][5][n] * k / 20; });
							if (Math.abs(p[1] - c[1]) > 0.02) continue;
							through = Math.max(through, 1 - Math.hypot((p[0] - c[0]) / 0.10, (p[2] - c[2]) / 0.15));
						}
					}
				});
			});
			return {
				At: at, Heads: Math.hypot(A[6][0] - B[6][0], A[6][1] - B[6][1], A[6][2] - B[6][2]), Ahead: B[6][0] - A[6][0],
				// how far the wrists of each are past the spine of the other, the least of the four
				Reach: Math.min(A[13][0] - B[3][0], A[19][0] - B[3][0], A[3][0] - B[13][0], A[3][0] - B[19][0]), Through: through
			};
		});
	})())`, &got); err != nil {
		t.Fatal(err)
	}
	for _, g := range got {
		if g.Heads < 0.15 || g.Heads > 0.35 || g.Ahead < 0.03 || g.Reach < -0.08 || g.Through > 0.4 {
			t.Errorf("at %.1f s: heads %.2f m apart, the second %.2f m ahead, wrists %.2f m past the spine, %.2f of the way through", g.At, g.Heads, g.Ahead, g.Reach, g.Through)
		}
	}
}

// A vertical picture of the miniature's bare table is as bright as the wide one in the same light (add-vertical-films, the owner's review of
// group 3): the line of the song has no band there, and what is behind it takes half the picture.
func TestTheVerticalTableIsNotDarker(t *testing.T) {
	browser := browserPath(t)
	var all []sheetScene
	for _, light := range []string{"day", "dawn", "night", "rain"} {
		all = append(all, sheetScene{name: light, set: "table", light: light, shot: "crossing", does: "wait", text: "queda una taza y una vela", objects: []string{Figure, "candle", "cup"}})
	}
	var bright [2][]float64
	for way, tall := range []bool{false, true} {
		plan, song := sheetFilm(t, Miniature, all)
		song.Vertical = tall
		var codes []string
		for _, one := range plan.Scenes {
			codes = append(codes, RuleCode(Miniature, one))
		}
		history, err := History(context.Background(), browser, Miniature, song, codes)
		if err != nil {
			t.Fatal(err)
		}
		for i := range all {
			p, err := ScenePage(Miniature, song, codes, i, history)
			if err != nil {
				t.Fatal(err)
			}
			s := session(t, p)
			img, err := png.Decode(bytes.NewReader(frame(t, s, sheetSeconds-1.2)))
			if err != nil {
				t.Fatal(err)
			}
			s.Close()
			whole := img.Bounds()
			if !tall { // the picture, without the band of its line
				whole.Max.Y = whole.Min.Y + whole.Dy()*(Height-104)/Height
			}
			bright[way] = append(bright[way], meanGrey(img, whole))
		}
	}
	for i, s := range all {
		if wide, tall := bright[0][i], bright[1][i]; tall < wide {
			t.Errorf("%s: %.1f of 100 vertical and %.1f wide", s.light, tall, wide)
		}
	}
}

// meanGrey is the mean grey of a part of a picture, from 0 to 100.
func meanGrey(img image.Image, part image.Rectangle) float64 {
	var sum float64
	for y := part.Min.Y; y < part.Max.Y; y++ {
		for x := part.Min.X; x < part.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			sum += 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
		}
	}
	return sum / float64(part.Dx()*part.Dy()) / 0xffff * 100
}
