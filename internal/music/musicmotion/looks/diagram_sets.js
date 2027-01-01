// The sets of the diagram: what sets.js lays out, drawn with the pen of the kit on paper, and the four lights as four papers and inks. The drawing is
// made at PPM pixels a metre, the floor where the kit has its ground; what is farther stands a little higher and smaller.
Looks.diagramSets = (function () {
  var PPM = 150, DEPTH = 0.22; // how much higher what is a metre farther stands, in metres

  var PALETTES = {
    day: { paper: '#f4efe4', ink: '#1d2433', soft: '#7a8294', accent: '#d4472a', glow: '#f2c14e' },
    night: { paper: '#141a30', ink: '#ece6d6', soft: '#8b95b4', accent: '#ffb23e', glow: '#ffc75a' },
    dawn: { paper: '#f8ddc9', ink: '#3a2438', soft: '#94707c', accent: '#d4472a', glow: '#ff9a4a' },
    rain: { paper: '#d6dde3', ink: '#1f2c3c', soft: '#667687', accent: '#2e6da8', glow: '#f2c14e' }
  };

  function box(x, y, w, h) { return ['M', x, y, 'L', x + w, y, 'L', x + w, y + h, 'L', x, y + h, 'Z']; }
  function seg(a, b, c, d) { return ['M', a, b, 'L', c, d]; }
  function circle(x, y, r) {
    var k = r * 0.5523;
    return ['M', x, y - r, 'C', x + k, y - r, x + r, y - k, x + r, y, 'C', x + r, y + k, x + k, y + r, x, y + r, 'C', x - k, y + r, x - r, y + k, x - r, y,
      'C', x - r, y - k, x - k, y - r, x, y - r, 'Z'];
  }
  function poly() {
    var out = ['M', arguments[0], arguments[1]];
    for (var i = 2; i < arguments.length; i += 2) out.push('L', arguments[i], arguments[i + 1]);
    return out;
  }
  var f = function (d, extra) { var part = { d: d, fill: true }; for (var k in extra) part[k] = extra[k]; return part; };
  var l = function (d) { return { d: d }; };

  // the things of the sets, in a box of 100 around 0,0 that stands on its lowest point
  var SHAPES = {
    'stood-guitar': [f(['M', 0, 4, 'C', 14, 4, 20, 14, 14, 22, 'C', 28, 30, 26, 46, 0, 46, 'C', -26, 46, -28, 30, -14, 22, 'C', -20, 14, -14, 4, 0, 4, 'Z']), f(circle(0, 26, 6)),
      f(box(-4, -36, 8, 42)), f(box(-7, -50, 14, 14)), l(seg(-10, 38, 10, 38))],
    building: [f(box(-24, -48, 48, 96)), f(box(-28, -52, 56, 4)), f(box(-16, -38, 10, 13), { lit: true }), f(box(6, -38, 10, 13)), f(box(-16, -16, 10, 13)),
      f(box(6, -16, 10, 13), { lit: true }), f(box(-16, 6, 10, 13), { lit: true }), f(box(6, 6, 10, 13)), f(box(-7, 28, 14, 20))],
    streetlamp: [l(seg(0, -34, 0, 46)), f(box(-6, 44, 12, 4)), f(poly(-9, -46, 9, -46, 6, -34, -6, -34, -9, -46), { lit: true }), l(poly(-12, -46, 0, -52, 12, -46)), l(seg(-7, -20, 7, -20))],
    car: [f(poly(-48, 24, -48, 4, -30, 0, -18, -18, 18, -18, 32, 0, 48, 6, 48, 24, -48, 24)), l(poly(-24, 0, -15, -13, -2, -13, -2, 0, -24, 0)), l(poly(5, 0, 5, -13, 15, -13, 25, 0, 5, 0)),
      f(circle(-27, 26, 10)), f(circle(27, 26, 10))],
    bed: [f(box(-48, 4, 96, 22)), f(box(-52, -26, 8, 70)), f(box(44, -6, 8, 50)), f(box(-42, -8, 26, 12)), l(poly(-16, 4, -8, -6, 44, -6, 44, 4)), l(seg(-44, 26, -44, 44)), l(seg(44, 26, 44, 44))],
    table: [f(box(-48, -10, 96, 8)), l(seg(-40, -2, -40, 44)), l(seg(40, -2, 40, 44)), l(seg(-30, -2, -30, 34)), l(seg(30, -2, 30, 34))],
    chair: [f(box(-22, 0, 44, 7)), f(box(-22, -48, 7, 92)), f(box(-22, -44, 34, 20)), l(seg(18, 7, 18, 44)), l(seg(-6, 7, -6, 36))],
    door: [f(box(-24, -48, 48, 96)), l(box(-19, -43, 38, 91)), f(circle(11, 4, 3), { lit: true })],
    piano: [f(box(-46, -40, 92, 62)), f(box(-50, -46, 100, 6)), f(box(-46, 6, 92, 10)), l(seg(-30, 6, -30, 16)), l(seg(-14, 6, -14, 16)), l(seg(2, 6, 2, 16)), l(seg(18, 6, 18, 16)), l(seg(34, 6, 34, 16)),
      l(box(-18, -28, 36, 24)), l(seg(-40, 22, -40, 46)), l(seg(40, 22, 40, 46))],
    microphone: [f(circle(0, -36, 11)), l(seg(-9, -30, 9, -30)), l(seg(0, -25, 0, 44)), l(poly(-18, 46, 0, 40, 18, 46))],
    drum: [f(box(-40, -12, 80, 46)), f(['M', -40, -12, 'C', -40, -24, 40, -24, 40, -12, 'C', 40, 0, -40, 0, -40, -12, 'Z']), l(poly(-40, -2, -20, 30, 0, -2, 20, 30, 40, -2)), l(seg(-44, -38, -8, -16)), l(seg(44, -38, 8, -16)), l(seg(-30, 34, -34, 46)), l(seg(30, 34, 34, 46))],
    radio: [f(box(-44, -8, 88, 52)), f(circle(-20, 18, 16)), l(seg(6, 6, 34, 6)), l(seg(6, 18, 34, 18)), f(circle(24, 32, 5), { lit: true }), l(seg(20, -8, 38, -40))],
    tree: [l(seg(0, 46, 0, 8)), f(['M', -16, 14, 'C', -44, 14, -46, -16, -26, -18, 'C', -34, -44, -6, -56, 4, -36, 'C', 26, -50, 46, -24, 28, -12, 'C', 46, 4, 28, 20, 10, 12, 'C', 2, 22, -12, 22, -16, 14, 'Z']), l(seg(0, 24, -10, 12)), l(seg(0, 18, 11, 8))],
    mountain: [f(poly(-70, 46, -28, -26, -8, 4, 14, -44, 70, 46, -70, 46)), l(poly(4, -26, 12, -20, 18, -30, 24, -27)), l(poly(-34, -15, -28, -18, -23, -11))],
    fence: [f(poly(-42, 46, -42, -6, -34, -16, -26, -6, -26, 46, -42, 46)), f(poly(-8, 46, -8, -6, 0, -16, 8, -6, 8, 46, -8, 46)), f(poly(26, 46, 26, -6, 34, -16, 42, -6, 42, 46, 26, 46)), l(seg(-48, 8, 48, 8)), l(seg(-48, 30, 48, 30))],
    flower: [l(seg(0, 46, 0, -6)), l(['M', 0, 30, 'C', -10, 20, -18, 20, -22, 24, 'C', -16, 32, -8, 34, 0, 30]), f(circle(0, -26, 9), { lit: true }), f(circle(0, -44, 9)), f(circle(17, -31, 9)), f(circle(11, -13, 9)), f(circle(-11, -13, 9)), f(circle(-17, -31, 9))],
    rowboat: [f(poly(-48, 10, 48, 10, 32, 40, -32, 40, -48, 10)), l(seg(-40, 22, 40, 22)), l(seg(-10, 10, -30, -16)), l(seg(12, 10, 36, -14))],
    boat: [f(poly(-48, 18, 48, 18, 32, 44, -34, 44, -48, 18)), l(seg(0, 18, 0, -48)), f(poly(4, -44, 36, 10, 4, 10, 4, -44)), f(poly(-4, -32, -28, 10, -4, 10, -4, -32))],
    anchor: [f(circle(0, -34, 9)), l(seg(0, -25, 0, 40)), l(seg(-18, -12, 18, -12)), l(['M', -34, 12, 'C', -30, 40, -10, 44, 0, 42, 'C', 10, 44, 30, 40, 34, 12]), l(poly(-40, 22, -34, 10, -24, 18)), l(poly(40, 22, 34, 10, 24, 18))],
    island: [f(['M', -48, 40, 'C', -30, 10, 30, 10, 48, 40, 'Z']), l(seg(4, 18, 12, -30)), l(['M', 12, -30, 'C', 0, -44, -18, -38, -22, -22]), l(['M', 12, -30, 'C', 24, -46, 40, -38, 44, -22]), l(['M', 12, -30, 'C', 12, -48, 28, -52, 34, -48])],
    umbrella: [f(['M', -46, -6, 'C', -46, -60, 46, -60, 46, -6, 'C', 36, -16, 24, -16, 16, -6, 'C', 8, -16, -8, -16, -16, -6, 'C', -24, -16, -36, -16, -46, -6, 'Z'], { lit: true }),
      l(seg(0, -46, 0, -52)), l(['M', 0, -10, 'L', 0, 34, 'C', 0, 48, -18, 48, -18, 36])],
    sun: [l(seg(0, -4, 0, 46)), f(box(-14, 42, 28, 4)), f(circle(0, -24, 22), { lit: true })],
    candle: [f(box(-16, -8, 32, 54)), f(['M', 0, -46, 'C', 14, -28, 12, -16, 0, -14, 'C', -12, -16, -14, -28, 0, -46, 'Z'], { lit: true }), l(seg(0, -14, 0, -8))],
    cup: [f(poly(-32, -6, 24, -6, 16, 44, -24, 44, -32, -6)), l(['M', 24, 2, 'C', 46, 2, 44, 28, 20, 28]), l(['M', -14, -18, 'C', -22, -30, -6, -34, -14, -46]), l(['M', 6, -18, 'C', -2, -30, 14, -34, 6, -46])],
    book: [f(['M', 0, -16, 'C', -14, -28, -34, -28, -48, -20, 'L', -48, 36, 'C', -34, 28, -14, 28, 0, 40, 'Z']), f(['M', 0, -16, 'C', 14, -28, 34, -28, 48, -20, 'L', 48, 36, 'C', 34, 28, 14, 28, 0, 40, 'Z']), l(seg(0, -16, 0, 40)), l(seg(-38, -6, -12, -6)), l(seg(12, -6, 38, -6)), l(seg(-38, 8, -12, 8)), l(seg(12, 8, 38, 8))]
  };

  // point is where a place of the set falls on the drawing: x, the floor under it and how large things are there
  function point(x, z, ground, middle) {
    var near = Math.max(0.55, Math.min(1.25, 1 + z * 0.055));
    return { x: middle + x * PPM, foot: ground + z * DEPTH * PPM, scale: near };
  }

  // back draws what is behind and under the set with `stroke` (a path of the kit's pen, `colour`, and the width in times of its line).
  function back(layout, k) {
    var spec = layout.spec, chance = Looks.rng(29), G = k.ground, M = k.middle;
    var X = function (m) { return M + m * PPM; }, Y = function (m) { return G - m * PPM; };
    var line = function (pts, colour, opacity) {
      var d = '';
      for (var i = 0; i < pts.length; i += 2) d += (i ? ' L ' : 'M ') + pts[i].toFixed(1) + ' ' + pts[i + 1].toFixed(1);
      k.path(d, colour || 'soft', opacity);
    };
    var indoor = spec.back === 'wall' || spec.back === 'curtain', night = layout.light === 'night';
    var far = G - 0.66 * PPM; // where the floor ends behind
    if (indoor) {
      line([X(-12), far, X(12), far]);
      line([X(-5.2), far, X(-5.2), Y(4)]);
      line([X(5.2), far, X(5.2), Y(4)]);
      line([X(-5.2), far, X(-7.4), G + 1.3 * PPM]);
      line([X(5.2), far, X(7.4), G + 1.3 * PPM]);
      if (spec.back === 'wall') k.path('M ' + X(-1.5) + ' ' + (G + 14) + ' C ' + X(-1.5) + ' ' + (G - 40) + ' ' + X(1.5) + ' ' + (G - 40) + ' ' + X(1.5) + ' ' + (G + 14) + ' C ' + X(1.5) + ' ' + (G + 68) + ' ' + X(-1.5) + ' ' + (G + 68) + ' ' + X(-1.5) + ' ' + (G + 14), 'soft', 0.6);
    }
    if (spec.back === 'curtain') for (var c = -24; c <= 24; c++) {
      var x = X(c * 0.42);
      k.path('M ' + x + ' ' + Y(3.9) + ' C ' + (x + 16) + ' ' + Y(2.6) + ' ' + (x - 16) + ' ' + Y(1.4) + ' ' + x + ' ' + far, 'accent', 0.55);
    }
    if (!indoor && spec.ground !== 'table') line([X(-14), far - 30, X(14), far - 30], 'soft', 0.55);
    if (spec.back === 'city') {
      var pts = [X(-14), far - 30];
      for (var i = 0; i < 28; i++) {
        var a = X(-14 + i), top = far - 30 - (0.7 + chance() * 1.7) * PPM;
        pts.push(a, top, a + PPM * 0.8, top, a + PPM * 0.8, far - 30);
        for (var w = 0; w < 3; w++) if (chance() < 0.5) k.pane(a + PPM * 0.3, top + 30 + w * 55, 18, 24, night || layout.light === 'rain');
      }
      line(pts, 'soft', 0.45);
      line([X(-14), G - 0.28 * PPM, X(14), G - 0.28 * PPM], 'soft');
      for (var d = -12; d <= 12; d += 1.4) line([X(d), G + 0.42 * PPM, X(d + 0.6), G + 0.42 * PPM], 'soft', 0.7);
    }
    if (spec.back === 'sea') for (var r = 0; r < 7; r++) {
      var y = far - 24 + r * 9, pts2 = '';
      for (var s = -14; s < 14; s += 1.2) pts2 += (s === -14 ? 'M ' : ' Q ' + X(s - 0.6) + ' ' + (y - 9) + ' ') + X(s + (r % 2) * 0.5) + ' ' + y;
      if (r % 2 === 0) k.path(pts2, 'soft', 0.7);
    }
    if (spec.ground === 'grass' || spec.ground === 'sand' || spec.ground === 'snow') for (var g = 0; g < 70; g++) {
      var gx = X(-9 + chance() * 18), gy = G - 0.3 * PPM + chance() * 0.75 * PPM;
      if (spec.ground === 'grass') line([gx - 7, gy - 12, gx, gy, gx + 6, gy - 14], 'soft', 0.6);
      else k.path('M ' + gx + ' ' + gy + ' L ' + (gx + 2) + ' ' + gy, 'soft', 0.8);
    }
    if (spec.ground === 'table') {
      line([X(-14), far - 20, X(14), far - 20], 'soft', 0.5);
      line([X(-14), G + 0.25 * PPM, X(14), G + 0.25 * PPM], 'soft', 0.35);
    }
    var near = Looks.frame.tall ? 0.25 : 1; // the moon and the sun of dawn are within a vertical picture too
    if (night && !indoor) {
      for (var st = 0; st < 60; st++) k.dot(X(-10 + chance() * 20), Y(1.4 + chance() * 3), 1.4 + chance() * 1.8, 'ink', 0.8);
      k.dot(X(3.2 * near), Y(2.9 - (1 - near)), 34, 'glow', 0.95);
      k.dot(X(3.2 * near + 0.12), Y(2.98 - (1 - near)), 30, 'paper', 1);
    }
    if (layout.light === 'dawn' && !indoor) {
      k.dot(X(-2.6 * near), far - 30, 70, 'glow', 0.7);
    }
    if (Looks.frame.tall) underfoot(layout, k, X, line);
  }

  // underfoot draws the floor of the place under the figure, which a vertical picture shows much of: boards, slabs, grass, sand, snow or the
  // grain of a table, and puddles when it rains. Faint, so that the line of the song over it is what is read.
  function underfoot(layout, k, X, line) {
    var spec = layout.spec, G = k.ground, chance = Looks.rng(31), kind = spec.ground;
    var Z = function (m) { return G + m * PPM; }, rows = [0.3, 0.55, 0.85, 1.2, 1.6, 2.05, 2.6];
    if (kind === 'boards' || kind === 'stage') rows.forEach(function (r) {
      line([X(-7), Z(r), X(7), Z(r)], 'soft', 0.4);
      for (var x = -7 + chance() * 1.6; x < 7; x += 1.7) line([X(x), Z(r), X(x * 1.04), Z(r + 0.27)], 'soft', 0.4);
    });
    else if (kind === 'street') [0.55, 0.95, 1.45, 2.05, 2.75].forEach(function (r, n) {
      line([X(-7), Z(r), X(7), Z(r)], 'soft', 0.4);
      for (var x = -7 + (n % 2) * 0.45; x < 7; x += 0.9) line([X(x), Z(r), X(x * 1.08), Z(r + 0.45)], 'soft', 0.35);
    });
    else if (kind === 'table') rows.forEach(function (r, n) {
      var y = Z(r), x = -6 + chance() * 2, d = 'M ' + X(x) + ' ' + y;
      for (var s = 0; s < 6; s++, x += 1.8) d += ' Q ' + X(x + 0.9) + ' ' + (y + (s % 2 ? 14 : -14)) + ' ' + X(x + 1.8) + ' ' + y;
      k.path(d, 'soft', n % 2 ? 0.3 : 0.45);
    });
    else for (var i = 0; i < 90; i++) {
      var gx = X(-6 + chance() * 12), gy = Z(0.4 + chance() * 2.1);
      if (kind === 'grass') line([gx - 9, gy - 16, gx, gy, gx + 8, gy - 18], 'soft', 0.5);
      else if (kind === 'sand' && i % 3) k.dot(gx, gy, 2.2, 'soft', 0.6);
      else if (kind === 'sand') k.path('M ' + (gx - 26) + ' ' + gy + ' Q ' + gx + ' ' + (gy - 9) + ' ' + (gx + 26) + ' ' + gy, 'soft', 0.45);
      else if (i % 4 === 0) k.path('M ' + (gx - 70) + ' ' + gy + ' Q ' + gx + ' ' + (gy - 22) + ' ' + (gx + 70) + ' ' + gy, 'soft', 0.4);
      else k.dot(gx, gy, 2.6, 'soft', 0.45);
    }
    if (layout.light === 'rain' && spec.back !== 'wall' && spec.back !== 'curtain' && kind !== 'table') [[-0.9, 0.6, 0.55], [0.85, 1.05, 0.7], [-0.4, 1.75, 0.85]].forEach(function (p) {
      var x = X(p[0]), y = Z(p[1]), w = p[2] * PPM / 2, h = w * 0.22;
      k.path('M ' + (x - w) + ' ' + y + ' C ' + (x - w) + ' ' + (y - h * 1.3) + ' ' + (x + w) + ' ' + (y - h * 1.3) + ' ' + (x + w) + ' ' + y + ' C ' + (x + w) + ' ' + (y + h * 1.3) + ' ' + (x - w) + ' ' + (y + h * 1.3) + ' ' + (x - w) + ' ' + y, 'soft', 0.55);
      k.path('M ' + (x - w * 0.5) + ' ' + y + ' Q ' + x + ' ' + (y + h * 0.6) + ' ' + (x + w * 0.5) + ' ' + y, 'soft', 0.35);
    });
  }

  return { PPM: PPM, DEPTH: DEPTH, shapes: SHAPES, palettes: PALETTES, point: point, back: back };
})();
