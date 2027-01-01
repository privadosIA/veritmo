// The shots of a scene. A scene chooses one and says which piece is its main one; the kit puts the places, the sizes and the camera.
//
// A shot is written in units of the height of the main piece, which stands at 0 with x to the right, y up and z towards who looks. A view of the camera is
// the point it follows (`to`), how much of the picture the main piece is tall (`tall`), where on the picture that point falls (`sx`, and `dy` from where the
// kit puts the middle of a piece), and how much from above and from the side it looks (`tilt`, `yaw`, in degrees). The camera goes from the first view to the
// one of the word of the main piece, where that piece is whole, and on to the last one: it never stops.
(function () {
  var clamp = Looks.clamp, num = Looks.num;
  var ORDER = ['close', 'travelling', 'low', 'reveal', 'orbit', 'pair', 'overhead', 'crossing'];
  var view = function (x, y, z, tall, sx, dy, tilt, yaw) { return { to: [x, y, z], tall: tall, sx: sx, dy: dy, tilt: tilt, yaw: yaw || 0 }; };
  // side gives the places at the sides and behind, for the pieces that only keep company
  var side = function (i, far, depth, h) { return { x: (i % 2 ? 1 : -1) * (far + Math.floor(i / 2) * 0.8), z: depth - Math.floor(i / 2) * 0.3, h: h }; };
  var each = function (n, f) { var out = []; for (var i = 0; i < n; i++) out.push(f(i)); return out; };

  // SHOTS: stage(n others, {word, duration, apart}) gives their places (one with `path` moves on its own) and the three views.
  var SHOTS = {
    // the camera goes along a row of pieces and ends on the main one
    travelling: function (n) {
      var places = each(n, function (i) { return { x: -(1.25 * (n - i) + 0.15), z: 0, h: 0.6 }; });
      var from = n ? places[0].x : -2.2;
      return { places: places, views: [view(from, 0.4, 0, 0.44, 0.45, 0.02, 24), view(0, 0.5, 0, 0.54, 0.66, 0, 24), view(0, 0.5, 0, 0.62, 0.6, 0, 22)] };
    },
    // it starts wide and ends very close to the main one
    close: function (n) {
      return { places: each(n, function (i) { return side(i, 1.4, -0.7, 0.5); }),
        views: [view(0, 0.5, 0, 0.4, 0.33, 0, 36), view(0, 0.5, 0, 0.55, 0.4, 0, 28), view(0, 0.62, 0, 1.3, 0.52, 0, 18)] };
    },
    // it starts on a detail and opens until everything is seen
    reveal: function (n) {
      return { places: each(n, function (i) { return side(i, 1.5, -0.5, 0.58); }),
        views: [view(0.05, 0.75, 0, 2.1, 0.5, -0.05, 20), view(0, 0.5, 0, 0.54, 0.63, 0, 30), view(0, 0.5, -0.3, 0.34, 0.55, 0.02, 40)] };
    },
    // from above, and down to the table
    overhead: function (n) {
      return { places: each(n, function (i) { return { x: (i % 2 ? 1 : -1) * (1.15 + Math.floor(i / 2) * 0.45), z: i % 4 < 2 ? 0.35 - i * 0.05 : -0.6, h: 0.45 }; }),
        views: [view(0, 0.3, 0, 0.36, 0.5, 0, 80), view(0, 0.5, 0, 0.54, 0.39, 0, 32), view(0, 0.5, 0, 0.62, 0.37, 0.01, 22)] };
    },
    // round the main one
    orbit: function (n) {
      return { places: each(n, function (i) { return side(i, 1.3, -1.1, 0.52); }),
        views: [view(0, 0.5, 0, 0.4, 0.34, 0, 30, -42), view(0, 0.5, 0, 0.54, 0.46, 0, 26, 0), view(0, 0.5, 0, 0.68, 0.64, 0, 22, 42)] };
    },
    // something goes across the picture in front of the rest: never over the main one at its word
    crossing: function (n, o) {
      // it goes by after the word, or before it: never in the last 1.4 s, which the join to the next scene covers
      var at = o.word + 1.1 < o.duration - 1.4 || o.word < 1.3 ? o.word + 1.1 : o.word - 1.1;
      var away = 2.1 / Math.max(0.3, Math.abs(at - o.word));
      var speed = at > o.word ? away : -away;
      return { places: each(n, function (i) {
        if (i === 0) return { x: -2.6, z: 0.55, h: 0.8, path: function (t) { return [clamp((t - at) * speed, -5, 5), 0.55]; } };
        return side(i - 1, 1.5, -0.9, 0.5);
      }), views: [view(0, 0.5, 0, 0.38, 0.72, -0.06, 30), view(0, 0.5, 0, 0.5, 0.6, -0.05, 27), view(0, 0.5, 0, 0.68, 0.38, -0.03, 23)] };
    },
    // on the level of the table, the main one huge
    low: function (n) {
      return { places: each(n, function (i) { return side(i, 1.5, -1.8, 0.45); }),
        views: [view(0, 0.5, 0, 0.66, 0.28, -0.02, 19, -8), view(0, 0.5, 0, 0.6, 0.34, 0, 19), view(0, 0.55, 0, 0.95, 0.4, -0.02, 18.5, 8)] };
    },
    // two pieces that come together or go apart
    pair: function (n, o) {
      var near = 1.1, far = 2.7, from = o.apart ? near : far, to = o.apart ? far : near;
      var x = function (t) { return from + (to - from) * Looks.ease.inOut(t / Math.max(0.5, o.duration - 0.2)); };
      return { places: each(n, function (i) {
        if (i === 0) return { x: from, z: 0, h: 0.82, path: function (t) { return [x(t), 0]; } };
        return side(i - 1, 1.9, -1.2, 0.42);
      }), views: [view(from / 2, 0.5, 0, 0.42, 0.5, 0, 26), view(Math.min(x(o.word), 1.4) / 2, 0.5, 0, 0.5, 0.52, 0, 25), view(to / 2, 0.5, 0, 0.58, 0.48, 0, 23)] };
    }
  };
  var NEEDS_TWO = { travelling: 1, crossing: 1, pair: 1 };

  // direct settles what a scene asked for: the shot and the main piece, which are never those of the scene before.
  // pieces are {name, id, role}; asked is what look.shot said; previous is what this gave for the scene before.
  function direct(index, asked, pieces, previous) {
    asked = asked || {};
    if (!asked.name) Looks.warn('scene ' + (index + 1) + ' chose no shot with look.shot: the kit chose one');
    var shot = Looks.pick('shot', asked.name, SHOTS, ORDER[index % ORDER.length]);
    var fits = function (s) { return !(previous && previous.shot === s) && !(NEEDS_TWO[s] && pieces.length < 2); };
    if (!fits(shot)) {
      var other = ORDER.slice(ORDER.indexOf(shot) + 1).concat(ORDER).filter(fits)[0];
      Looks.warn('shot "' + shot + '" ' + (NEEDS_TWO[shot] && pieces.length < 2 ? 'needs two pieces' : 'is the one of the scene before') + ': "' + other + '" instead');
      shot = other;
    }
    var main = -1;
    pieces.forEach(function (p, i) { if (main < 0 && asked.main !== undefined && (p.id === asked.main || p.name === asked.main)) main = i; });
    if (main < 0 && asked.main !== undefined) Looks.warn('shot: there is no piece "' + asked.main + '" to be the main one');
    pieces.forEach(function (p, i) { if (main < 0 && p.role === 'main') main = i; });
    if (main < 0 && pieces.length) main = 0;
    // the figure is who the film is about: when there is one it is the main piece, also in two scenes in a row
    pieces.forEach(function (p, i) { if (p.name === 'figure' && (main < 0 || pieces[main].name !== 'figure')) main = i; });
    if (main >= 0 && previous && previous.main === pieces[main].name && pieces[main].name !== 'figure') {
      var another = -1;
      pieces.forEach(function (p, i) { if (another < 0 && p.name !== previous.main) another = i; });
      if (another >= 0) { Looks.warn('"' + previous.main + '" was the main piece of the scene before: "' + pieces[another].name + '" is it now'); main = another; }
      else Looks.warn('"' + previous.main + '" is the main piece of two scenes in a row: this one has no other');
    }
    return { shot: shot, main: main >= 0 ? pieces[main].name : null, index: main, apart: !!asked.apart };
  }

  // wordOf is when the word of the main piece is sung: the one the shot names, else the key word of the line, else when the piece was to appear.
  function wordOf(scene, asked, accent, appears) {
    var word = (asked && asked.word) || accent;
    var t = word ? scene.when(word) : appears;
    if (typeof t !== 'number' || (!word && !(t > 0))) t = scene.duration * 0.45;
    return clamp(t, 0, scene.duration);
  }

  // stage gives the places of the other pieces and the camera of the shot: camera(t) is a view.
  function stage(shot, others, word, duration, apart) {
    var made = SHOTS[shot](others, { word: word, duration: duration, apart: apart });
    var v = made.views;
    if (Looks.frame.tall) { // half as wide: what keeps company comes closer, and the camera looks nearer the middle
      var close = function (p) { return { x: p.x * 0.45, z: p.z, h: p.h, path: p.path && function (t) { var q = p.path(t); return [q[0] * 0.45, q[1]]; } }; };
      made = { places: made.places.map(close) };
      v = v.map(function (a) { return { to: [a.to[0] * 0.45, a.to[1], a.to[2]], tall: a.tall * 0.8, sx: 0.5 + (a.sx - 0.5) * 0.35, dy: a.dy, tilt: a.tilt, yaw: a.yaw }; });
    }
    // the camera is on the word when it is sung; a word sung at once finds it there from the start
    var on = clamp(word, 0, Math.max(0, duration - 0.3));
    var first = on < 0.6 ? v[1] : v[0];
    var blend = function (a, b, u) {
      var e = 0.45 * u + 0.55 * u * u * (3 - 2 * u); // eased, and still moving at both ends
      var mix = function (p, q) { return p + (q - p) * e; };
      return { to: [mix(a.to[0], b.to[0]), mix(a.to[1], b.to[1]), mix(a.to[2], b.to[2])], tall: a.tall * Math.pow(b.tall / a.tall, e),
        sx: mix(a.sx, b.sx), dy: mix(a.dy, b.dy), tilt: mix(a.tilt, b.tilt), yaw: mix(a.yaw, b.yaw) };
    };
    return {
      places: made.places, word: word,
      camera: function (t) {
        t = clamp(t, 0, duration);
        // a row whose main piece is sung early: from it, back along the row, and to it again
        if (shot === 'travelling' && on < duration * 0.45) {
          var leave = on + 0.3, turn = leave + (duration - leave) * 0.5;
          if (t <= leave) return v[1];
          return t < turn ? blend(v[1], v[0], (t - leave) / (turn - leave)) : blend(v[0], v[2], (t - turn) / (duration - turn));
        }
        if (on < 0.6) return blend(first, v[2], t / duration);
        return t < on ? blend(first, v[1], t / on) : blend(v[1], v[2], (t - on) / Math.max(0.3, duration - on));
      }
    };
  }

  Looks.shots = { names: ORDER, direct: direct, wordOf: wordOf, stage: stage };
})();
