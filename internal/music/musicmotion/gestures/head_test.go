package gestures

// In the diagram the parts of the figure are flat shapes painted one over another: the head is to be seen whenever nothing is truly in front of it.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/video/motion"
)

// headProbe asks the drawing what is painted on points of the line round the head, and the pose whether that is in front of the head there. It
// answers how many points were asked, how many are covered by a part that is behind the head (and which), and how many by what is not the figure.
const headProbe = `(function(){
  var out = {asked: 0, lost: 0, by: {}, other: 0};
  var head = [].slice.call(document.querySelectorAll('[data-part="trunku7"]')).filter(function (e) { return e.getClientRects().length; })[0];
  if (!head) return out;
  var fig = head.closest('g').parentNode; while (fig && !fig.pose) fig = fig.parentNode;
  var J = fig.pose.P, Q = fig.pose.Q, m = head.getScreenCTM(), rot = window.Looks.figure.rot;
  var d = head.getAttribute('d').split(/[ ]+/), c = [+d[1], +d[2]], wide = +head.getAttribute('stroke-width');
  var up = rot(Q[6], [0, 0.105, 0.012]), H = [J[6][0] + up[0], J[6][1] + up[1], J[6][2] + up[2]];
  var ppm = (wide - 2 * +fig.lineWidth) / 0.24, lw = +fig.lineWidth, ring = 0.12 * ppm + lw / 2;
  // where a point of the body is on the sheet, from the head of the drawing
  var P = function (v) { return [c[0] + (v[0] - H[0]) * ppm, c[1] - (v[1] - H[1]) * ppm + (v[2] - H[2]) * ppm * 0.12]; };
  var mid = function (a, b) { return [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2, (a[2] + b[2]) / 2]; };
  var caps = [];
  var cap = function (a, b, w, arm) { caps.push([a, b, w / 2, arm]); };
  [22, 26].forEach(function (at) { cap(J[at], J[at + 1], 0.12); cap(J[at + 1], J[at + 2], 0.085); cap(J[at + 2], J[at + 3], 0.065); });
  [11, 17].forEach(function (at) {
    var w = J[at + 2], tip = J[at + 4], palm = [0, 1, 2].map(function (k) { return w[k] * 0.35 + tip[k] * 0.65; });
    cap(J[at], J[at + 1], 0.082, true); cap(J[at + 1], w, 0.062, true); cap(w, palm, 0.07, true);
  });
  cap(J[0], J[3], 0.19); cap(J[3], J[4], 0.17); [[11, 17], [17, 26], [26, 22], [22, 11]].forEach(function (s) { cap(J[s[0]], J[s[1]], 0.09); });
  cap(mid(J[11], J[17]), mid(J[26], J[22]), 0.19);
  var on = function (j, v) { var r = rot(Q[j], v); return [J[j][0] + r[0], J[j][1] + r[1], J[j][2] + r[2]]; };
  var knot = on(4, [0, -0.005, 0.085]);
  cap(on(4, [0.075, 0.02, 0.03]), knot, 0.055); cap(knot, on(4, [-0.075, 0.02, 0.03]), 0.055); cap(knot, on(3, [0.07, 0.03, 0.17]), 0.055);
  var face = rot(Q[6], [0, 0, 1]);
  var atFace = function (k) { // an arm against the face of a head that looks our way is in front of it
    var x = [0, 1, 2].map(function (n) { return k[1][n] - k[0][n]; }), len = x[0] * x[0] + x[1] * x[1] + x[2] * x[2];
    var u = len ? Math.max(0, Math.min(1, [0, 1, 2].reduce(function (s, n) { return s + (H[n] - k[0][n]) * x[n]; }, 0) / len)) : 0;
    var from = [0, 1, 2].map(function (n) { return k[0][n] + u * x[n] - H[n]; });
    return face[2] > -0.2 && Math.hypot(from[0], from[1], from[2]) < 0.2 && from[0] * face[0] + from[1] * face[1] + from[2] * face[2] > 0.04;
  };
  var inFront = function (q) { // is there a part of the body nearer than the head at this point of the sheet?
    return caps.some(function (k) {
      var a = P(k[0]), b = P(k[1]), x = b[0] - a[0], y = b[1] - a[1], len = x * x + y * y;
      var u = len ? Math.max(0, Math.min(1, ((q[0] - a[0]) * x + (q[1] - a[1]) * y) / len)) : 0;
      var far = Math.hypot(q[0] - a[0] - u * x, q[1] - a[1] - u * y) / ppm, r = k[2] + lw / ppm;
      if (far >= r) return false;
      // a part whose middle is no farther than half a head behind the middle of the head is beside it or in front of it
      return k[0][2] + u * (k[1][2] - k[0][2]) > H[2] - 0.06 || (!!k[3] && atFace(k));
    });
  };
  for (var i = 0; i < 72; i++) {
    var q = [c[0] + ring * Math.cos(i * Math.PI / 36), c[1] + ring * Math.sin(i * Math.PI / 36)];
    var e = document.elementFromPoint(m.a * q[0] + m.c * q[1] + m.e, m.b * q[0] + m.d * q[1] + m.f);
    if (!e) continue;
    out.asked++;
    var part = e.getAttribute('data-part');
    if (part === null) { out.other++; continue; }
    if (/(u|o)[67]$/.test(part) || /^head/.test(part)) continue; // the head and its neck
    // a head held up over its neck is one line with the chest: the torso may cover the arc of the line that the neck joins
    var root = P(J[4]), turn = Math.atan2(root[1] - c[1], root[0] - c[0]) - i * Math.PI / 36;
    if (/trunk[uo][12]?$|body|scarf/.test(part) && Math.hypot(root[0] - c[0], root[1] - c[1]) >= 0.13 * ppm && Math.cos(turn) >= 0.5) continue;
    if (!inFront(q)) { out.lost++; out.by[part] = (out.by[part] || 0) + 1; }
  }
  return out;
})()`

// headSlack is how many of the 72 points round the head may fall under the edge of a line where two parts meet: the thickness of the line.
const headSlack = 2

type headSeen struct {
	Asked int            `json:"asked"`
	Lost  int            `json:"lost"`
	Other int            `json:"other"`
	By    map[string]int `json:"by"`
}

// seeHead asks headProbe of the frame on screen.
func seeHead(t *testing.T, s *motion.Session) headSeen {
	t.Helper()
	var h headSeen
	if err := s.EvalJSON(context.Background(), "JSON.stringify("+headProbe+")", &h); err != nil {
		t.Fatal(err, s.Problems())
	}
	return h
}

// Every movement of the house, drawn in the diagram as the screen is shown it.
func TestTheHeadIsSeenInTheMovementsOfTheHouse(t *testing.T) {
	chrome := browser(t)
	raw, err := os.ReadFile(filepath.Join("..", "looks", "tables.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tables struct {
		Gestures []struct{ Name string }
	}
	if err := json.Unmarshal(raw, &tables); err != nil || len(tables.Gestures) == 0 {
		t.Fatal("no movements", err)
	}
	for _, g := range tables.Gestures {
		page, seconds, there, err := looks.GesturePage(looks.Diagram, g.Name)
		if err != nil || !there {
			t.Fatal(g.Name, there, err)
		}
		s, err := motion.Open(context.Background(), chrome, page, motion.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		for at := 0.05; at < seconds; at += 0.25 {
			if _, err := s.Frame(context.Background(), at); err != nil {
				t.Fatal(err)
			}
			if h := seeHead(t, s); h.Asked == 0 {
				t.Errorf("%s at %.2f s: no head was found", g.Name, at)
			} else if h.Lost > headSlack {
				t.Errorf("%s at %.2f s: the head is lost at %d of 72 points, under %v", g.Name, at, h.Lost, h.By)
				break
			}
		}
		s.Close()
	}
}
