// What a shape of the diagram does on its own, said with its lines: how it moves (dx, dy, rot, sx, sy) and the strokes it adds (M, L and C in the box of
// the shape, from -50 to 50). The same moment gives the same picture. The kit's own shapes are here and the commonest things of songs among the drawings.
(function () {
  var sin = Math.sin, cos = Math.cos, abs = Math.abs, PI = Math.PI;
  var seg = function (a, b, c, d) { return ['M', a, b, 'L', c, d]; };
  var each = function (n, f) { var out = []; for (var i = 0; i < n; i++) out.push(f(i)); return out; };
  var frac = function (v) { return v - Math.floor(v); };

  var sway = function (deg, speed) { return { at: function (t) { return { rot: sin(t * speed) * deg }; } }; };
  var float = function (high, speed) { return { at: function (t) { return { dx: sin(t * speed * 0.6) * high, dy: sin(t * speed) * high }; } }; };
  var beat = function (much) { return { at: function (t, o) { var k = 1 + o.beat * much; return { sx: k, sy: k }; } }; };
  // drive goes forward leaving lines behind
  var drive = { at: function (t, o) {
    return { dx: (t / o.duration - 0.5) * 60, dy: -abs(sin(t * 10)) * 2,
      lines: each(3, function (i) { var p = frac(t * 2.4 + i / 3); return seg(-52 - p * 22, -8 + i * 17, -66 - p * 22, -8 + i * 17); }) };
  } };
  var waves = function (t, y) {
    var d = ['M', -46, y];
    for (var i = 0; i < 4; i++) {
      var x = -46 + i * 23, k = sin(t * 4 + i * PI) * 5;
      d.push('C', x + 8, y - k, x + 15, y + k, x + 23, y);
    }
    return d;
  };
  var row = { at: function (t) { return { rot: sin(t * 2) * 5, dy: sin(t * 4) * 2, lines: [waves(t, 49)] }; } };
  var fire = { at: function (t) {
    var k = 1 + 0.1 * sin(t * 17) + 0.06 * sin(t * 31);
    return { sx: 2 - k, sy: k, lines: each(3, function (i) { var p = frac(t * 1.6 + i / 3), x = -16 + i * 16 + sin(t * 9 + i) * 5; return seg(x, -48 - p * 18, x + 3, -54 - p * 18); }) };
  } };
  var falls = { at: function (t) {
    return { dy: sin(t * 1.3) * 3, lines: each(5, function (i) { var p = frac(t * 1.5 + i * 0.37), x = -30 + i * 15; return seg(x - p * 6, 30 + p * 34, x - 4 - p * 6, 40 + p * 34); }) };
  } };
  var drop = { at: function (t) { var p = frac(t * 1.1); return { dy: p * p * 30 - 8, lines: p > 0.75 ? [seg(-14, 46, -26, 40), seg(14, 46, 26, 40)] : [] }; } };
  var rings = function (t, x, y) {
    var out = [];
    each(2, function (i) {
      var r = 10 + frac(t * 1.2 + i / 2) * 18;
      out.push(['M', x + r * 0.7, y - r * 0.7, 'C', x + r, y - r * 0.3, x + r, y + r * 0.3, x + r * 0.7, y + r * 0.7]);
      out.push(['M', x - r * 0.7, y - r * 0.7, 'C', x - r, y - r * 0.3, x - r, y + r * 0.3, x - r * 0.7, y + r * 0.7]);
    });
    return out;
  };
  var sound = { at: function (t, o) { return { rot: sin(t * 2.2) * 3, lines: rings(t, 0, -24).map(function (c) { return c.map(function (v, i) { return typeof v === 'number' && i % 2 === 1 ? v * 1.5 : v; }); }) }; } };
  var ringing = { at: function (t) {
    var p = frac(t * 0.9), k = p < 0.45 ? sin(p / 0.45 * PI) : 0;
    return { dx: sin(t * 75) * 4 * k, lines: k > 0.2 ? [seg(-42, -30, -52, -38), seg(-44, -14, -57, -16), seg(42, -30, 52, -38), seg(44, -14, 57, -16)] : [] };
  } };
  var rise = { at: function (t) { return { dy: -abs(sin(t * 2.2)) * 9, rot: sin(t * 2.2) * 5 }; } };
  var shine = { at: function (t, o) {
    var r = 58 + o.beat * 9;
    return { lines: each(8, function (i) { var a = i * PI / 4 + t * 0.35; return seg(cos(a) * r, sin(a) * r, cos(a) * (r + 11), sin(a) * (r + 11)); }) };
  } };
  var twinkle = { at: function (t, o) {
    var k = 1 + o.beat * 0.14;
    return { rot: sin(t * 1.8) * 10, sx: k, sy: k, lines: each(3, function (i) {
      var p = sin(t * 3 + i * 2.1), x = [-52, 50, 38][i], y = [-22, -40, 40][i], r = 3 + 6 * abs(p);
      return seg(x - r, y, x + r, y).concat(seg(x, y - r, x, y + r));
    }) };
  } };
  // lights: the lit parts come on and go off with the bars
  var lit = function (name) { return { lights: function (t, bar) { return (bar + name) % 2 === 0 ? 1 : 0; }, at: function (t, o) { return { lines: [] }; } }; };
  var clock = { at: function (t) {
    var hand = function (a, r) { return seg(0, 0, sin(a) * r, -cos(a) * r); };
    return { lines: [hand(t * 4.2, 32), hand(t * 0.55 + 0.7, 21)] };
  } };
  var page = { at: function (t) { var p = frac(t * 0.8); return { rot: sin(t * 2.6) * 2.5, lines: [seg(-20, -36, -20 + 40 * p, -36)] }; } };
  var frameLife = { at: function (t) { return { rot: sin(t * 2.2) * 4, lines: [seg(0, -50, -14, -36), seg(0, -50, 14, -36)] }; } };
  var hop = { at: function (t) {
    var p = frac(t * 1.35), up = p < 0.45 ? sin(p / 0.45 * PI) : 0;
    return { dy: -up * 18, rot: -up * 7, lines: up > 0.3 ? [seg(-34, 40, -46, 44), seg(30, 40, 42, 44)] : [] };
  } };
  var strings = { at: function (t, o) { return { rot: sin(t * 1.9) * 3, lines: o.beat > 0.25 ? [['M', -26, -22, 'C', -18, -30, -4, -30, 4, -22], ['M', -26, 22, 'C', -18, 30, -4, 30, 4, 22]] : [] }; } };
  var door = { at: function (t) { var k = 0.5 - 0.5 * cos(t * 1.9); return { lines: [seg(-18, -40, -18 + 26 * k, -34), seg(-18 + 26 * k, -34, -18 + 26 * k, 40)] }; } };

  var TABLE = {
    figure: { at: function () { return { lines: [] }; } }, // its movement is its take
    house: lit(0), window: lit(1), home: lit(0), building: lit(1), frame: frameLife, page: page, clock: clock, note: float(7, 3.1), music: float(7, 3.1), guitar: strings,
    leaf: sway(14, 2.4), feather: sway(14, 2), bird: hop,
    heart: beat(0.16), moon: sway(9, 1.5), sun: shine, 'sun-high': shine, star: twinkle, cloud: float(7, 1.4), 'cloud-rain': falls, droplet: drop, flame: fire, campfire: fire, candle: fire,
    bulb: { lights: function (t) { return sin(t * 13) + sin(t * 29) > -0.9 ? 1 : 0; }, at: function (t) { return { rot: sin(t * 2) * 5, lines: [] }; } }, lamp: lit(1),
    tree: sway(5, 1.7), trees: sway(5, 1.7), flower: sway(9, 2.3), car: drive, train: drive, bike: drive, ship: row, sailboat: row, plane: float(9, 2.3),
    'device-mobile': ringing, phone: ringing, umbrella: sway(11, 2), key: sway(20, 1.7), lock: { at: function (t) { var p = frac(t * 0.6); return { dy: p > 0.5 ? -sin((p - 0.5) * 2 * PI) * 7 : 0 }; } },
    door: door, bell: { at: function (t) { return { rot: sin(t * 8) * 14 }; } }, microphone: sound, radio: sound, wind: { at: function (t) { return { dx: sin(t * 3) * 9 }; } },
    mail: rise, book: page, road: { at: function (t) { return { lines: each(3, function (i) { var p = frac(t * 0.9 + i / 3); return seg(0, -30 + p * 75, 0, -22 + p * 75); }) }; } },
    mountain: { at: function (t, o) { var x = -46 + frac(t / o.duration + 0.2) * 92; return { lines: [['M', x - 10, -40, 'C', x - 8, -50, x + 8, -50, x + 10, -40, 'L', x - 10, -40]] }; } },
    vinyl: { at: function (t) { return { rot: (t * 90) % 360 }; } }, 'cash-banknote': sway(6, 2), coins: hop, jacket: sway(5, 1.7), record: { at: function (t) { return { rot: (t * 90) % 360 }; } }, coat: sway(5, 1.7), mirror: sway(3, 1.4), lantern: sway(9, 2), shoe: hop, globe: sway(8, 1.3),
    ripple: row, anchor: sway(10, 1.8), eye: { at: function (t) { var p = frac(t * 0.55); return { sy: p > 0.9 ? 0.15 : 1 }; } }, balloon: float(10, 1.9),
    butterfly: { at: function (t) { return { sx: 1 - 0.45 * abs(sin(t * 7)), dy: sin(t * 2.6) * 8 }; } }
  };

  Looks.lines = function (name) { return Object.prototype.hasOwnProperty.call(TABLE, name) ? TABLE[name] : null; };
  Looks.lively = Object.keys(TABLE);
})();
