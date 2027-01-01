// Line diagram: warm paper, one weight of line that draws itself, one accent. SVG.
Looks.kit(function (stage) {
  var W = Looks.frame.w, H = Looks.frame.h, NS = 'http://www.w3.org/2000/svg';
  var COLOURS = { ink: '#1d2433', soft: '#5b6577', faint: '#5b6577', // a pale piece looks like a ghost of one
     accent: '#d4472a', paper: '#f4efe4' };
  // SKIN is what a look that draws over this one says in place of its own (see comic.js); with none, everything is as written here: font and weight
  // of the letters; ink and accent of the line; boxed, when the line stands in a box of its own and takes no edge of paper; big, how the large word
  // is lettered; fill(name, n), the colour of the n-th solid of a held thing; details(h), what else a held thing is told by.
  var SKIN = Looks.skin || {};
  var LINE = 3.2, FONT = SKIN.font || 'Fraunces';
  var TALL = Looks.frame.tall, BIG = TALL ? 0.22 : 0.155; // the height of the middle of the large word, a part of the frame
  var clamp = Looks.clamp, ease = Looks.ease, num = Looks.num;
  // how much of the width of the frame a large word takes at most: between the margins of the apps in a vertical one
  var WIDEST = TALL ? Looks.SAFE.right - Looks.SAFE.left - 0.02 : 0.86;

  function el(tag, attrs, parent) {
    var e = document.createElementNS(NS, tag);
    for (var k in attrs) e.setAttribute(k, attrs[k]);
    if (parent) parent.appendChild(e);
    return e;
  }

  var svg = el('svg', { width: W, height: H, viewBox: '0 0 ' + W + ' ' + H }, stage);
  var page = el('rect', { width: W, height: H, fill: COLOURS.paper }, svg);
  // the drawing sheet: a faint grid that follows the camera a little, and the corner marks, which do not move
  var sheet = el('g', { stroke: COLOURS.faint, 'stroke-width': 1, fill: 'none', opacity: 0.12 }, svg);
  for (var gx = -W / 2; gx < W * 1.5; gx += 40) el('line', { x1: gx, y1: -H / 2, x2: gx, y2: H * 1.5 }, sheet);
  for (var gy = -H / 2; gy < H * 1.5; gy += 40) el('line', { x1: -W / 2, y1: gy, x2: W * 1.5, y2: gy }, sheet);
  var world = el('g', {}, svg);
  var reading = el('g', { 'stroke-width': LINE }, svg); // the lines of the song, over the pieces
  var ahead = el('g', {}, svg); // the large words, over everything
  var corners = el('g', { stroke: COLOURS.faint, 'stroke-width': 2, fill: 'none', opacity: 0.6 }, svg);
  [[24, 24, 1, 1], [W - 24, 24, -1, 1], [24, H - 24, 1, -1], [W - 24, H - 24, -1, -1]].forEach(function (c) {
    el('path', { d: 'M' + (c[0] + 22 * c[2]) + ' ' + c[1] + 'L' + c[0] + ' ' + c[1] + 'L' + c[0] + ' ' + (c[1] + 22 * c[3]) }, corners);
  });
  var clip = el('clipPath', { id: 'pane' }, el('defs', {}, svg));
  el('rect', { x: 0, y: 0, width: W, height: H }, clip);

  // Shapes, in a box of 100 by 100 with its centre at 0,0. Each stroke is drawn in turn; a stroke may be filled.
  var K = 0.5523;
  function circle(x, y, r) {
    var k = r * K;
    return ['M', x, y - r, 'C', x + k, y - r, x + r, y - k, x + r, y, 'C', x + r, y + k, x + k, y + r, x, y + r,
      'C', x - k, y + r, x - r, y + k, x - r, y, 'C', x - r, y - k, x - k, y - r, x, y - r, 'Z'];
  }
  function box(x, y, w, h) { return ['M', x, y, 'L', x + w, y, 'L', x + w, y + h, 'L', x, y + h, 'Z']; }
  function seg(a, b, c, d) { return ['M', a, b, 'L', c, d]; }

  var SHAPES = {
    figure: [{ d: box(-30, -50, 60, 100) }], // only its size: a figure is drawn from its take
    house: [
      { d: ['M', -38, -8, 'L', -38, 44, 'L', 38, 44, 'L', 38, -8], fill: true },
      { d: ['M', -48, 0, 'L', 0, -42, 'L', 48, 0], fill: true },
      { d: ['M', 20, -25, 'L', 20, -40, 'L', 30, -40, 'L', 30, -16] },
      // the window is as wide as the frame of the video is: the camera goes through it
      { d: box(-32, 6, 36, 20.25), lit: true, pane: [-32, 6, 36, 20.25] }, { d: seg(-14, 6, -14, 26.25) }, { d: seg(-34, 29, 6, 29) },
      { d: ['M', 13, 44, 'L', 13, 14, 'L', 30, 14, 'L', 30, 44] },
      { d: seg(-50, 44, 50, 44) }
    ],
    window: [
      { d: box(-32, -42, 64, 80), fill: true, lit: true }, { d: seg(0, -42, 0, 38) }, { d: seg(-32, -4, 32, -4) }, { d: seg(-40, 40, 40, 40) }
    ],
    frame: [
      { d: box(-44, -34, 88, 68), fill: true }, { d: box(-36, -26, 72, 52) },
      { d: ['M', -36, 20, 'L', -14, -4, 'L', 0, 10, 'L', 13, -2, 'L', 36, 20] }, { d: circle(17, -13, 6), lit: true }
    ],
    page: [
      { d: ['M', -30, -42, 'L', 16, -42, 'L', 30, -28, 'L', 30, 42, 'L', -30, 42, 'Z'], fill: true },
      { d: ['M', 16, -42, 'L', 16, -28, 'L', 30, -28] },
      { d: seg(-20, -24, 6, -24) }, { d: seg(-20, -12, 20, -12) }, { d: seg(-20, 0, 14, 0) }, { d: seg(-20, 12, 20, 12) }, { d: seg(-20, 24, 4, 24) }
    ],
    clock: [
      { d: circle(0, 0, 46), fill: true }, { d: circle(0, 0, 41) },
      { d: seg(0, -41, 0, -33) }, { d: seg(41, 0, 33, 0) }, { d: seg(0, 41, 0, 33) }, { d: seg(-41, 0, -33, 0) },
      { d: seg(20.5, -35.5, 18, -31) }, { d: seg(35.5, -20.5, 31, -18) }, { d: seg(35.5, 20.5, 31, 18) }, { d: seg(20.5, 35.5, 18, 31) },
      { d: seg(-20.5, 35.5, -18, 31) }, { d: seg(-35.5, 20.5, -31, 18) }, { d: seg(-35.5, -20.5, -31, -18) }, { d: seg(-20.5, -35.5, -18, -31) }
    ],
    note: [
      { d: ['M', 2, 22, 'C', 2, 34, -30, 42, -30, 29, 'C', -30, 18, 2, 10, 2, 22, 'Z'], fill: true, lit: true },
      { d: seg(2, 22, 2, -36) }, { d: ['M', 2, -36, 'C', 6, -22, 30, -22, 24, 2] }
    ],
    guitar: [
      // its centre is the sound hole: the body to the right of it, the neck and the head to the left. The middle string is not here: it is a wave.
      { d: ['M', -20, 0, 'C', -20, -13, -15, -19, -8, -19, 'C', -1, -19, 0, -14, 5, -14, 'C', 11, -14, 11, -25, 22, -25, 'C', 32, -25, 36, -13, 36, 0,
        'C', 36, 13, 32, 25, 22, 25, 'C', 11, 25, 11, 14, 5, 14, 'C', 0, 14, -1, 19, -8, 19, 'C', -15, 19, -20, 13, -20, 0, 'Z'], fill: true },
      { d: circle(0, 0, 7.5), lit: true }, { d: circle(0, 0, 10) },
      { d: box(-66, -4, 54, 8), fill: true },
      { d: seg(-58, -4, -58, 4) }, { d: seg(-50, -4, -50, 4) }, { d: seg(-42, -4, -42, 4) }, { d: seg(-35, -4, -35, 4) }, { d: seg(-28, -4, -28, 4) }, { d: seg(-22, -4, -22, 4) },
      { d: ['M', -66, -4, 'L', -70, -6.5, 'L', -83, -7, 'C', -86, -7, -86, -5, -86, 0, 'C', -86, 5, -86, 7, -83, 7, 'L', -70, 6.5, 'L', -66, 4, 'Z'], fill: true },
      { d: seg(-73, -7, -73, -9.5) }, { d: circle(-73, -11.2, 1.7) }, { d: seg(-78, -7, -78, -9.5) }, { d: circle(-78, -11.2, 1.7) }, { d: seg(-83, -7, -83, -9.5) }, { d: circle(-83, -11.2, 1.7) },
      { d: seg(-73, 7, -73, 9.5) }, { d: circle(-73, 11.2, 1.7) }, { d: seg(-78, 7, -78, 9.5) }, { d: circle(-78, 11.2, 1.7) }, { d: seg(-83, 7, -83, 9.5) }, { d: circle(-83, 11.2, 1.7) },
      { d: box(20, -9, 3.5, 18), fill: true },
      { d: seg(-82, -2.4, 20, -2.4) }, { d: seg(-82, 2.4, 20, 2.4) }
    ],
    leaf: [
      { d: ['M', -34, 24, 'C', -30, -16, 2, -36, 38, -34, 'C', 36, 2, 10, 30, -34, 24, 'Z'], fill: true },
      { d: ['M', -44, 34, 'C', -20, 14, 0, -4, 24, -22] }
    ],
    // the set has no bird: this one is ours. It stands in profile, looking right.
    record: [
      { d: circle(0, 0, 44), fill: true }, { d: circle(0, 0, 35) }, { d: circle(0, 0, 27) }, { d: circle(0, 0, 16), fill: true, lit: true }, { d: circle(0, 0, 2.5) }
    ],
    coat: [
      { d: ['M', -14, -44, 'L', -30, -36, 'L', -44, 18, 'L', -30, 22, 'L', -22, -8, 'L', -30, 46, 'L', 30, 46, 'L', 22, -8, 'L', 30, 22, 'L', 44, 18, 'L', 30, -36, 'L', 14, -44, 'Z'], fill: true, lit: true },
      { d: ['M', -14, -44, 'L', 0, -20, 'L', 14, -44] }, { d: seg(0, -20, 0, 46) }, { d: circle(5, -6, 2) }, { d: circle(5, 8, 2) }, { d: circle(5, 22, 2) },
      { d: seg(-18, 22, -9, 22) }, { d: seg(10, 22, 19, 22) }
    ],
    globe: [
      { d: circle(0, -10, 30), fill: true, lit: true }, { d: seg(-30, -10, 30, -10) },
      { d: ['M', 0, -40, 'C', -20, -26, -20, 6, 0, 20] }, { d: ['M', 0, -40, 'C', 20, -26, 20, 6, 0, 20] },
      { d: ['M', 26, -38, 'C', 48, -10, 30, 30, -14, 28] }, { d: seg(0, 28, 0, 42) }, { d: seg(-20, 44, 20, 44) }
    ],
    mirror: [
      { d: circle(0, -8, 30), fill: true, lit: true }, { d: circle(0, -8, 25) }, { d: seg(-12, -18, 4, -28) },
      { d: seg(-38, 44, -38, -8) }, { d: seg(38, 44, 38, -8) }, { d: seg(-38, -8, -30, -8) }, { d: seg(30, -8, 38, -8) }, { d: seg(-46, 44, -28, 44) }, { d: seg(28, 44, 46, 44) }
    ],
    lantern: [
      { d: seg(-30, 46, -30, -46) }, { d: seg(-30, -46, 8, -46) }, { d: seg(8, -46, 8, -32) }, { d: seg(-42, 46, -18, 46) },
      { d: circle(8, -4, 24), fill: true, lit: true }, { d: box(-2, -34, 20, 8), fill: true }, { d: box(-2, 18, 20, 8), fill: true },
      { d: ['M', 8, -28, 'C', -8, -20, -8, 12, 8, 20] }, { d: ['M', 8, -28, 'C', 24, -20, 24, 12, 8, 20] }, { d: seg(8, 26, 8, 40) }
    ],
    bird: [
      { d: ['M', -30, 4, 'C', -30, 26, -12, 36, 6, 34, 'C', 24, 32, 32, 18, 32, 2, 'L', 32, -12, 'C', 32, -26, 24, -34, 12, -34, 'C', 1, -34, -7, -26, -7, -14,
        'C', -7, -4, -18, 2, -30, 4, 'Z'], fill: true },
      { d: ['M', 32, -20, 'L', 46, -14, 'L', 32, -9] },
      { d: circle(15, -20, 2.6), lit: true },
      { d: ['M', -30, 4, 'L', -48, 18, 'L', -26, 20] },
      { d: ['M', -12, 8, 'C', -2, 0, 16, 0, 18, 10, 'C', 14, 24, -4, 24, -12, 8, 'Z'] },
      { d: seg(-2, 34, -4, 46) }, { d: seg(12, 33, 14, 46) }, { d: seg(-12, 46, 22, 46) }
    ]
  };

  // drawingParts gives a drawing of the set as the parts of a shape: its grid of 24 in the box of 100 around 0,0. The first closed stroke is what lights.
  function drawingParts(name) {
    var lit = false, parts = [];
    Looks.drawings[name].forEach(function (d) {
      Looks.subpaths(d).forEach(function (cmds) {
        var closed = cmds[cmds.length - 1] === 'Z', part = { d: cmds.map(function (c) { return typeof c === 'string' ? c : (c - 12) * 100 / 24; }) };
        if (closed && !lit) part.lit = lit = true;
        parts.push(part);
      });
    });
    return parts;
  }

  function pathData(cmds, cx, cy, s) {
    var out = '', x = true;
    cmds.forEach(function (c) {
      if (typeof c === 'string') { out += c + ' '; x = true; return; }
      out += ((x ? cx : cy) + c * s).toFixed(2) + ' ';
      x = !x;
    });
    return out;
  }
  // the drawings that are of lines alone: what their lines close between them is no inside (between two rungs one sees the wall)
  var LINES = { ladder: 1, stairs: 1, 'building-bridge': 1, 'picnic-table': 1, route: 1, wind: 1, anchor: 1 };
  // insidesOf is what the lines of a drawing of the set close, one by one or between them, as rows in the box of 100 around 0,0: the paths are
  // inked on a canvas and what cannot be reached from outside is the inside. Without it a thing of the set is only lines, with the wall seen
  // through it.
  var INSIDE = {}, OPEN = /^cloud|^sailboat$/;
  function insidesOf(name, defs) {
    if (INSIDE[name] !== undefined) return INSIDE[name];
    var K = 3, HALF = 60, N = 2 * HALF * K, canvas = document.createElement('canvas');
    canvas.width = canvas.height = N;
    var g = canvas.getContext('2d', { willReadFrequently: true });
    g.setTransform(K, 0, 0, K, HALF * K, HALF * K);
    g.lineWidth = 2.2;
    g.lineCap = g.lineJoin = 'round';
    defs.forEach(function (part) {
      var path = new Path2D(pathData(part.d, 0, 0, 1)), n = part.d.filter(function (c) { return typeof c !== 'string'; }), end = n.length - 2;
      g.stroke(path);
      // the outline of a cloud that rains is open below, and the hull of the boat above the water: they are closed straight across
      var ys = n.filter(function (v, i) { return i % 2; });
      if (OPEN.test(name) && Math.abs(n[1] - n[end + 1]) < 2.5 && Math.abs(n[0] - n[end]) > 20 && Math.max.apply(null, ys) - Math.min.apply(null, ys) > 10) g.fill(path);
    });
    var inked = g.getImageData(0, 0, N, N).data, out = new Uint8Array(N * N), queue = [0];
    out[0] = 1;
    while (queue.length) { // the outside, from a corner
      var at = queue.pop(), x = at % N, y = (at - x) / N;
      [x > 0 ? at - 1 : -1, x < N - 1 ? at + 1 : -1, y > 0 ? at - N : -1, y < N - 1 ? at + N : -1].forEach(function (to) {
        if (to >= 0 && !out[to] && inked[4 * to + 3] < 110) {
          out[to] = 1;
          queue.push(to);
        }
      });
    }
    // the inside is what is farther from the outside than half a line: it reaches the middle of the line round it, and a line alone has none
    var deep = [0, 4, -4, 4 * N, -4 * N, 3 + 3 * N, 3 - 3 * N, -3 + 3 * N, -3 - 3 * N];
    var inside = function (i) { return deep.every(function (step) { return !out[i + step]; }); };
    var rows = [], found = 0;
    for (var row = 4; row < N - 4; row++) {
      var from = -1;
      for (var col = 4; col <= N - 4; col++) {
        var i = row * N + col, on = col < N - 4 && inside(i);
        if (on && from < 0) from = col;
        if (!on && from >= 0) {
          rows.push([from / K - HALF, row / K - HALF, (col - from) / K]);
          found += col - from;
          from = -1;
        }
      }
    }
    return (INSIDE[name] = !LINES[name] && found > 40 * K * K ? rows : null);
  }

  function lengthOf(cmds) { // by the chords between the points: enough to share the drawing time among the strokes
    var p = [], x = null, sum = 0, last = null;
    cmds.forEach(function (c) {
      if (typeof c === 'string') return;
      if (x === null) { x = c; return; }
      p.push([x, c]); x = null;
    });
    p.forEach(function (q) { if (last) sum += Math.hypot(q[0] - last[0], q[1] - last[1]); last = q; });
    return Math.max(sum, 1);
  }

  // stroke adds a path that draws itself: set(p) shows the first p of it, from 0 to 1.
  function stroke(parent, d, colour, extra) {
    var path = el('path', { d: d, fill: 'none', stroke: colour, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }, parent);
    for (var k in extra) path.setAttribute(k, extra[k]);
    path.setAttribute('pathLength', 1);
    path.setAttribute('stroke-dasharray', '1 2');
    return {
      node: path,
      set: function (p) {
        path.setAttribute('stroke-dashoffset', (1 - clamp(p, 0, 1)).toFixed(4));
        path.style.visibility = p > 0.001 ? 'visible' : 'hidden';
      }
    };
  }

  // a curve from a to b, bent sideways by bend (a fraction of its length)
  function curve(a, b, bend) {
    var dx = b[0] - a[0], dy = b[1] - a[1];
    var m = [(a[0] + b[0]) / 2 - dy * bend, (a[1] + b[1]) / 2 + dx * bend];
    var point = function (p) {
      var q = 1 - p;
      return [q * q * a[0] + 2 * q * p * m[0] + p * p * b[0], q * q * a[1] + 2 * q * p * m[1] + p * p * b[1]];
    };
    return { d: 'M ' + a[0] + ' ' + a[1] + ' Q ' + m[0] + ' ' + m[1] + ' ' + b[0] + ' ' + b[1], point: point, control: m };
  }
  function px(p) { return [p[0] * W, Math.min(p[1], 0.79) * H]; } // under 0.79 is the line of the song

  var EDGE = 16; // the margin a large word keeps from the frame
  var measure = document.createElement('canvas').getContext('2d');
  var built = [];

  // boxesOf is what a group of the drawing takes of the frame, in pixels: the lines by points along them, what is filled by its box.
  function boxesOf(node, out, noText) {
    var style = node.style || {};
    if (style.display === 'none' || style.visibility === 'hidden' || style.opacity === '0') return out;
    if (node.getAttribute && node.getAttribute('data-air') !== null) return out; // light and shade are not drawing
    var alpha = node.getAttribute && node.getAttribute('opacity');
    if (alpha !== null && alpha !== undefined && Number(alpha) < 0.05) return out;
    var tag = node.tagName;
    if (tag === 'defs' || tag === 'mask' || tag === 'clipPath') return out;
    if (tag === 'g' || tag === 'svg') {
      Array.prototype.forEach.call(node.children, function (c) { boxesOf(c, out, noText); });
      return out;
    }
    if (tag === 'text' && noText) return out;
    var m = node.getCTM();
    if (!m) return out;
    var at = function (x, y) { return [m.a * x + m.c * y + m.e, m.b * x + m.d * y + m.f]; };
    var box = function (bb) {
      var pts = [at(bb.x, bb.y), at(bb.x + bb.width, bb.y), at(bb.x, bb.y + bb.height), at(bb.x + bb.width, bb.y + bb.height)];
      var xs = pts.map(function (q) { return q[0]; }), ys = pts.map(function (q) { return q[1]; });
      var r = [Math.min.apply(null, xs), Math.min.apply(null, ys), Math.max.apply(null, xs), Math.max.apply(null, ys)];
      if (!((r[2] - r[0]) * (r[3] - r[1]) > 0.85 * W * H)) out.push(r); // a background is not a drawing
    };
    var fill = node.getAttribute('fill');
    if (tag !== 'path') { box(node.getBBox()); return out; }
    if (fill && fill !== 'none') box(node.getBBox());
    var length = node.getTotalLength();
    if (!length) return out;
    var dash = node.getAttribute('stroke-dashoffset');
    var drawn = dash !== null && node.getAttribute('pathLength') === '1' ? length * (1 - Number(dash)) : length;
    for (var d = 0; d <= drawn; d += 9) {
      var q = node.getPointAtLength(d), s = at(q.x, q.y);
      if (s[0] > -20 && s[0] < W + 20 && s[1] > -20 && s[1] < H + 20) out.push([s[0] - 4, s[1] - 4, s[0] + 4, s[1] + 4]);
    }
    return out;
  }

  // the pieces that only keep a lone one company: far, small and in light grey
  // the things of the sets are shapes of the kit too
  var SETS = Looks.diagramSets;
  var heads = 0; // the clips of the heads, each with a name of its own
  var acts = Looks.diagramActs({ el: el, pathData: pathData, circle: circle, colours: COLOURS });
  for (var made in SETS.shapes) if (!SHAPES[made]) SHAPES[made] = SETS.shapes[made];
  var BASE = { ink: COLOURS.ink, soft: COLOURS.soft, faint: COLOURS.faint, accent: COLOURS.accent, paper: COLOURS.paper };
  // use makes the pen and the paper those of a light; what is drawn after it takes them
  function use(light) {
    var p = SETS.palettes[light] || BASE;
    COLOURS.ink = p.ink;
    COLOURS.soft = COLOURS.faint = p.soft;
    COLOURS.accent = p.accent;
    COLOURS.paper = p.paper;
    return p;
  }

  var SHADE = '#232b4d'; // what darkens a drawing while a light goes on, off or flickers

  var BEHIND = [{ x: -1.7, z: -1.4, h: 0.45 }, { x: 1.7, z: -1.6, h: 0.5 }, { x: 0.8, z: -1.9, h: 0.36 }], BEHIND_INK = '#bdb8ad';

  // the joints of a figure that say where it is on the sheet, and how far over each to look
  var lineCount = 0; // the lines written, each with its number
  var FIGURE_DEPTH = 0.12; // how much higher on the sheet what of a figure is a metre farther is drawn, in metres
  var FIGURE_POINTS = [[6, 0.17], [0, 0], [13, 0], [19, 0], [24, 0], [28, 0]];
  // onSheet is where on its own sheet a joint of a figure is drawn.
  function onSheet(it, pose, p) {
    var q = pose.P[p[0]];
    return [it.foot[0] + q[0] * it.ppm, it.foot[1] - (q[1] + p[1]) * it.ppm + q[2] * it.ppm * FIGURE_DEPTH];
  }

  function makeScene(scene, random) {
    // holder places the scene (the whole frame, or inside the window of the scene before); cam is its world; screen is what does not move
    var palette = use(scene.light);
    var holder = el('g', {}, world);
    var paper = el('rect', { x: 0, y: 0, width: W, height: H, fill: COLOURS.paper, opacity: 0 }, holder);
    var mirror = el('use', { opacity: 0.2 }, holder); // the wet floor reflects the drawing
    var cam = el('g', { 'stroke-width': LINE, id: 'cam' + scene.index }, holder);
    var weather = el('g', { fill: 'none', 'stroke-linecap': 'round' }, holder), falling = [];
    var veil = el('rect', { x: 0, width: W, height: 0 }, holder);
    // what is painted the colour of the paper over the drawing: the paper under the line and the edge of its letters. It takes the shade of the
    // scene with the rest, or a light strip would be left where the line is written.
    var sheet = COLOURS.paper, papered = [];
    var layout = null, lastView = null;
    var under = el('g', {}, cam), over = el('g', {}, cam), top = el('g', {}, cam);
    var lead = el('g', {}, ahead), bigs = el('g', {}, lead);
    var masked = null; // what cuts the figure, or the main piece, out of the large words that stand behind it
    var screen = el('g', {}, reading);
    var lineWords = [], handsAsked = false;
    // the letter of this scene: the kit's own, or what the plan says
    var type = scene.type || {};
    var FACE = type.pack ? "'L-" + type.pack + "'" : FONT, WEIGHT = type.pack ? type.weight : SKIN.weight || 400;
    var above = Looks.letter && type.place === 'above', veiled = type.place === 'over', behindBig = TALL || type.big === 'behind'; // a vertical picture has no room beside the figure for it
    var enter = type.enter || 'word';
    paperUnderLine();
    var items = [], byId = {}, words = [], holds = [], portal = null, stretch = null, clockHand = null, pending = [], lines = [], join = null;
    var asked = null, chosen = null, staged = null, mainTall = TALL ? W * 0.6 : H * 0.5, mainLit = null, hero = null, apartBy = 0;
    var GROUND = H * 0.8, MIDDLE = W / 2;

    function colour(name, fallback) { return COLOURS[Looks.pick('colour', name, COLOURS, fallback)]; }
    function when(o) { return num(o['in'], 0); }
    function beat(t) { return Looks.pulse(scene, t); }

    // a thing that can be moved, turned and made to answer the beat: a group with its own centre
    function thing(o, centre, layer) {
      var g = el('g', {}, layer);
      var it = { g: g, centre: centre, moves: [], breathe: 0, out: null, lead: 0, begins: num(o['in'], 0) };
      if (o.id !== undefined) byId[o.id] = it;
      items.push(it);
      return it;
    }
    function place(it, t) {
      var home = it.path ? it.path(t) : it.centre;
      var x = home[0], y = home[1], size = 1;
      it.moves.forEach(function (m) {
        if (t < m['in']) return;
        var p = m.ease(clamp((t - m['in']) / m.over, 0, 1));
        x += (m.to[0] - x) * p;
        y += (m.to[1] - y) * p;
        size += (m.scale - size) * p;
      });
      size *= 1 + it.breathe * 0.035 * beat(t);
      var jump = Looks.hop(t, it.said);
      y -= 18 * jump;
      size *= 1 + 0.12 * jump;
      // what is farther moves less than the camera, what is nearer more
      var turn = 0, wide = size, far = it.depth || 0;
      if (far || it.role) {
        var c = cameraAt(t);
        x += (c.x * W - MIDDLE) * -far * 0.28 + (c.yaw / 40) * far * mainTall * 0.8;
        y += far * mainTall * clamp((c.tilt - 24) / 90, 0, 0.6);
      }
      var g = it.gesture && t >= it.begins ? it.gesture(t) : null;
      // in a vertical picture with no figure the thing the scene is about goes by less far, so that it stays whole
      if (g) { x += g.dx * (TALL && layout && layout.main && !layout.figure && !it.acting ? 0.2 : 1); y += g.dy; turn = g.rot; wide = size * g.sx; size *= g.sy; }
      var fallen = '';
      if (it.acting) {
        var on = acts.carry(it.acting(t), it.reach);
        it.g.style.display = on.shown ? '' : 'none';
        x += on.x;
        y += on.y;
        wide *= on.wide;
        size *= on.high;
        if (on.lean) fallen = 'rotate(' + on.lean.toFixed(2) + ' ' + (x + on.pivot[0]).toFixed(2) + ' ' + (y + on.pivot[1]).toFixed(2) + ') ';
      }
      it.g.setAttribute('transform', fallen + 'translate(' + x.toFixed(2) + ' ' + y.toFixed(2) + ') rotate(' + turn.toFixed(2) + ') scale(' + wide.toFixed(4) + ' ' + size.toFixed(4) + ') translate(' + (-it.centre[0]) + ' ' + (-it.centre[1]) + ')');
    }

    var planned = [], later = [], setThings = [];
    // acting is whether some piece of the scene does something: then no light comes and goes on its own, they are on in the dark and off by day
    function acting() { return planned.some(function (p) { return p.o.act && p.name !== 'figure'; }); }
    var dark = scene.light === 'night' || scene.light === 'rain' || scene.light === 'dawn';

    // extent is the box of a shape in its own units.
    function extent(defs) {
      var box = [1e9, 1e9, -1e9, -1e9];
      defs.forEach(function (part) {
        var x = true;
        part.d.forEach(function (c) {
          if (typeof c === 'string') { x = true; return; }
          var k = x ? 0 : 1;
          box[k] = Math.min(box[k], c);
          box[k + 2] = Math.max(box[k + 2], c);
          x = !x;
        });
      });
      return box;
    }

    // strokes builds the paths of a piece in its place.
    function strokes(it, o, name, spot) {
      it.g.setAttribute('data-piece', name); // which drawing of the diagram it is, for a look that colours it
      var defs = SHAPES[name] || drawingParts(name), box = extent(defs);
      var s = Math.min(spot.h * H / Math.max(1, box[3] - box[1]), spot.w * W / Math.max(1, box[2] - box[0]));
      var a = [spot.x * W - (box[0] + box[2]) / 2 * s, spot.foot * H - box[3] * s];
      it.centre = [spot.x * W, spot.foot * H - (box[3] - box[1]) * s / 2];
      var ink = it.back ? BEHIND_INK : colour(o.color, 'ink'), lit = o.lit === undefined ? null : num(o.lit, 0);
      var life = Looks.lines(name);
      // a thing the scene brings is solid: under its lines goes the paper of what has an inside (a drawing of the kit says which with `fill`)
      // data-n is which of the insides of the piece it is, the first being the piece itself, for a look that colours it
      var insides = 0;
      var inside = function (d) { return el('path', { d: d, fill: COLOURS.paper, stroke: 'none', 'data-n': insides++ }, it.g); };
      // a drawing of the set says nothing of its inside: it is what its lines close
      var rows = it.named && !SHAPES[name] && insidesOf(name, defs);
      if (rows) inside(rows.map(function (r) {
        return 'M ' + (a[0] + r[0] * s).toFixed(1) + ' ' + (a[1] + r[1] * s).toFixed(1) + ' h ' + (r[2] * s).toFixed(1) + ' v ' + (s / 3 + 0.3).toFixed(2) + ' h ' + (-r[2] * s).toFixed(1) + ' Z';
      }).join(' '));
      var parts = defs.map(function (part) {
        var d = pathData(part.d, a[0], a[1], s), back = null, glow = null;
        if (part.fill) back = inside(d);
        if (part.lit && (lit !== null || life && life.lights)) glow = el('path', { d: d, fill: COLOURS.accent, stroke: 'none' }, it.g);
        if (part.pane) it.pane = { x: a[0] + part.pane[0] * s, y: a[1] + part.pane[1] * s, w: part.pane[2] * s, h: part.pane[3] * s };
        return { back: back, glow: glow, line: stroke(it.g, d, ink), len: lengthOf(part.d), cmds: part.d, lit: !!part.lit };
      });
      it.made = { parts: parts, x: a[0], y: a[1], s: s, ink: ink, wide: (box[2] - box[0]) * s, tall: (box[3] - box[1]) * s };
      var total = parts.reduce(function (n, p) { return n + p.len; }, 0);
      var draw = Math.abs(it.drawing), start = it.drawing < 0 ? it.begins - draw : it.begins;
      it.drawing = draw;
      it.draw = function (t) {
        var done = clamp((t - start) / draw, 0, 1) * total, before = 0, still = acting();
        parts.forEach(function (p) {
          p.line.set((done - before) / p.len);
          if (p.back) p.back.setAttribute('opacity', clamp((done - before) / p.len * 2, 0, 1));
          // what is lit flickers with the beat
          if (p.glow) {
            var shine = life && life.lights
              ? (done >= total && (still ? dark : life.lights(t, bar(t)))) * (still ? 0.72 : 0.55 + 0.35 * beat(t))
              : ease.inOut((t - lit) / 0.5) * (still ? 0.8 : 0.62 + 0.38 * beat(t));
            p.glow.setAttribute('opacity', shine.toFixed(3));
          }
          before += p.len;
        });
        if (extra) {
          var shown = t >= start + draw * 0.7, g = shown ? it.gesture(t) : null;
          extra.setAttribute('d', g && g.lines ? g.lines.map(function (cmds) { return pathData(cmds, a[0], a[1], s); }).join(' ') : '');
          extra.style.visibility = g && g.lines && g.lines.length ? 'visible' : 'hidden';
        }
      };
      var extra = null;
      if (life) {
        // its own gesture: it moves, and some add lines of their own, in the box of the shape
        extra = el('path', { fill: 'none', stroke: ink, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }, it.g);
        it.gesture = function (t) {
          var g = life.at(t, { beat: beat(t), bar: bar(t), duration: scene.duration });
          return { dx: (g.dx || 0) * s, dy: (g.dy || 0) * s, rot: g.rot || 0, sx: g.sx || 1, sy: g.sy || 1, lines: g.lines };
        };
      }
    }

    // figure draws a mannequin: a body with one continuous outline, a head with no face and a scarf, and what it holds. Each part of the body is drawn
    // first thick in ink and then thinner in paper, so that only its outline is left; the parts go one over another by how near they are.
    function figure(it, o, foot, second) {
      var fig = Looks.figure.make(o), rot = Looks.figure.rot, ink = it.back ? BEHIND_INK : COLOURS.ink;
      // the scarf is what tells the figure apart: in the accent colour whatever the scene says of its colour; the second one, in grey
      var scarf = it.back ? BEHIND_INK : second ? COLOURS.soft : COLOURS.accent;
      var names = ['far', 'trunk', 'armL', 'scarf', 'armR'].concat(fig.at(0).held.map(function (h) { return h.name; }));
      var groups = {};
      names.forEach(function (n) { groups[n] = { g: el('g', {}, it.g), under: null }; groups[n].under = el('g', {}, groups[n].g); groups[n].over = el('g', {}, groups[n].g); });
      var made = {}, drawn = '';
      // the head again, over everything, when something behind it would wipe it; over it, only within its circle, what is truly in front. A mask and
      // not a clip: a clip leaves a faint ring where it cuts a line under its paper.
      var mask = el('mask', { id: 'head' + (heads += 1), maskUnits: 'userSpaceOnUse' }, it.g), hole = el('circle', { fill: '#fff' }, mask);
      var top = el('g', {}, it.g), skull = el('g', {}, top), again = el('g', { mask: 'url(#head' + heads + ')' }, top);
      var put = function (parent, key, tag, attrs) {
        var e = made[key] || (made[key] = el(tag, { 'data-part': key }, parent));
        for (var k in attrs) e.setAttribute(k, attrs[k]);
      };
      var copy = function (attrs) { var c = {}; for (var k in attrs) c[k] = attrs[k]; return c; };
      var ppm = it.ppm, P = function (v) { return [foot[0] + v[0] * ppm, foot[1] - v[1] * ppm + v[2] * ppm * 0.12]; };
      var path = function (pts) { return pts.map(function (q, i) { var a = P(q); return (i ? 'L ' : 'M ') + a[0].toFixed(2) + ' ' + a[1].toFixed(2); }).join(' ') + ' Z'; };
      it.draw = function (t) {
        var pose = fig.at(t), J = pose.P, lw = Number(cam.getAttribute('stroke-width')) || LINE;
        it.g.pose = pose; // what was drawn, for who checks the drawing
        it.g.lineWidth = lw;
        // what each part paints, as lengths with half their width and the strokes that draw them
        var shapes = {}, shape = function (name, a, b, half, parts, round, torso) { (shapes[name] = shapes[name] || []).push({ a: a, b: b, half: half, parts: parts, round: round, torso: torso }); };
        var capsule = function (name, i, a, b, wide) {
          var p = P(a), q = P(b), group = groups[name], ends = { d: 'M ' + p[0].toFixed(1) + ' ' + p[1].toFixed(1) + ' L ' + q[0].toFixed(1) + ' ' + q[1].toFixed(1), 'stroke-linecap': 'round', fill: 'none' };
          ends.stroke = ink;
          ends['stroke-width'] = (wide * ppm + 2 * lw).toFixed(2);
          put(group.under, name + 'u' + i, 'path', ends);
          var under = copy(ends);
          ends.stroke = COLOURS.paper;
          ends['stroke-width'] = (wide * ppm).toFixed(2);
          put(group.over, name + 'o' + i, 'path', ends);
          if (i !== 6 && i !== 7) shape(name, a, b, wide / 2, [[name + 'u' + i, under], [name + 'o' + i, copy(ends)]], true, name === 'trunk' && i < 3); // 6 and 7 are the neck and the head
        };
        var near = J[23][2] + J[24][2] > J[27][2] + J[28][2] ? 22 : 26; // the nearer leg is of one outline with the body
        var leg = function (name, at, from) {
          capsule(name, from, J[at], J[at + 1], 0.12);
          capsule(name, from + 1, J[at + 1], J[at + 2], 0.085);
          capsule(name, from + 2, J[at + 2], J[at + 3], 0.065);
        };
        leg('far', near === 22 ? 26 : 22, 0);
        leg('trunk', near, 3);
        [['armL', 11], ['armR', 17]].forEach(function (a) {
          var s0 = J[a[1]], e = J[a[1] + 1], w = J[a[1] + 2], tip = J[a[1] + 4];
          var palm = [w[0] * 0.35 + tip[0] * 0.65, w[1] * 0.35 + tip[1] * 0.65, w[2] * 0.35 + tip[2] * 0.65];
          capsule(a[0], 0, s0, e, 0.082);
          capsule(a[0], 1, e, w, 0.062);
          capsule(a[0], 2, w, palm, 0.07);
        });
        var body = path([J[11], J[17], J[26], J[22]]), t0 = groups.trunk;
        put(t0.under, 'trunku', 'path', { d: body, fill: ink, stroke: ink, 'stroke-linejoin': 'round', 'stroke-width': (0.09 * ppm + 2 * lw).toFixed(2) });
        capsule('trunk', 1, J[0], J[3], 0.19);
        capsule('trunk', 2, J[3], J[4], 0.17);
        put(t0.over, 'trunko', 'path', { d: body, fill: COLOURS.paper, stroke: COLOURS.paper, 'stroke-linejoin': 'round', 'stroke-width': (0.09 * ppm).toFixed(2) });
        var up = rot(pose.Q[6], [0, 0.105, 0.012]), head = [J[6][0] + up[0], J[6][1] + up[1], J[6][2] + up[2]];
        capsule('trunk', 6, J[4], head, 0.055);
        capsule('trunk', 7, head, [head[0], head[1] + 0.001, head[2]], 0.24);
        // the scarf: round the neck, and its end hanging over the chest
        var on = function (joint, v) { var r = rot(pose.Q[joint], v); return [J[joint][0] + r[0], J[joint][1] + r[1], J[joint][2] + r[2]]; };
        var at3 = [on(4, [0.075, 0.02, 0.03]), on(4, [0, -0.005, 0.085]), on(4, [-0.075, 0.02, 0.03]), on(3, [0.07, 0.03 + 0.012 * Math.sin(3 * t), 0.17])];
        var left = P(at3[0]), mid = P(at3[1]), right = P(at3[2]), end = P(at3[3]);
        var tie = { d: 'M ' + left.join(' ') + ' Q ' + mid[0] + ' ' + (mid[1] + 0.05 * ppm) + ' ' + right.join(' ') + ' M ' + mid[0] + ' ' + (mid[1] + 0.02 * ppm) + ' L ' + end.join(' '),
          fill: 'none', stroke: scarf, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'stroke-width': (0.055 * ppm).toFixed(2) };
        put(groups.scarf.over, 'scarf', 'path', tie);
        [[0, 1], [1, 2], [1, 3]].forEach(function (s) { shape('scarf', at3[s[0]], at3[s[1]], 0.0275, [null, ['scarf', tie]], false, true); });
        var mean = function (list) { return list.reduce(function (n, j) { return n + J[j][2]; }, 0) / list.length; };
        var depth = { trunk: mean([0, 3]), armL: mean([12, 13]) + 0.02, armR: mean([18, 19]) + 0.02 };
        depth.far = depth.trunk - 0.001;
        depth.scarf = depth.trunk + 0.001;
        pose.held.forEach(function (h) {
          var solids = Looks.figure.solids(h), far = 0, n = 0;
          solids.forEach(function (x, i) {
            x.n = i; // which solid of the thing it is, once they are in the order of their depth
            x.z = x.pts.reduce(function (a, q) { return a + q[2]; }, 0) / x.pts.length;
            far += x.z;
            n++;
          });
          solids.slice().sort(function (a, b) { return a.z - b.z; }).forEach(function (x, i) {
            var side = { d: path(x.pts), fill: x.accent ? COLOURS.accent : SKIN.fill && SKIN.fill(h.name, x.n) || COLOURS.paper, stroke: ink,
              'stroke-width': lw.toFixed(2), 'stroke-linejoin': 'round' };
            put(groups[h.name].over, h.name + i, 'path', side);
            x.pts.forEach(function (q, k) { shape(h.name, q, x.pts[(k + 1) % x.pts.length], 0, [null, [h.name + i, side]]); });
          });
          if (SKIN.details) SKIN.details(h).forEach(function (d, k) { // over the solids, in the order they are given
            var open = d.open ? path(d.pts).slice(0, -2) : path(d.pts);
            put(groups[h.name].over, h.name + 'd' + k, 'path', { d: d.shown === false ? '' : open, fill: d.fill || 'none', stroke: d.stroke || 'none',
              'stroke-width': ((d.width || 1) * lw).toFixed(2), 'stroke-linejoin': 'round', 'stroke-linecap': 'round' });
          });
          depth[h.name] = n ? far / n : 0;
          if (h.name === 'chair') depth.chair -= 0.25; // one sits in front of its back
        });
        var order = names.slice().sort(function (a, b) { return depth[a] - depth[b]; });
        if (order.join() !== drawn) { // moving a node that stays where it is would paint it again
          drawn = order.join();
          order.forEach(function (n) { it.g.appendChild(groups[n].g); });
          it.g.appendChild(top);
        }
        // the chest's paper wipes the line of the head, and so does whatever else is painted after it: the lower body, the shoulders, the body
        var middle = function (a, b) { return [(a[0] + b[0]) / 2, (a[1] + b[1]) / 2, (a[2] + b[2]) / 2]; };
        [[J[11], J[17], 0.09], [J[17], J[26], 0.09], [J[26], J[22], 0.09], [J[22], J[11], 0.09], [middle(J[11], J[17]), middle(J[26], J[22]), 0.19]].forEach(function (s, k) {
          shape('trunk', s[0], s[1], s[2] / 2, [['body' + k + 'u', { 'stroke-linecap': 'round', fill: 'none', stroke: ink, 'stroke-width': (s[2] * ppm + 2 * lw).toFixed(2) }],
            ['body' + k + 'o', { 'stroke-linecap': 'round', fill: 'none', stroke: COLOURS.paper, 'stroke-width': (s[2] * ppm).toFixed(2) }]], true, true);
        });
        headOver(order, shapes, head, J[4], rot(pose.Q[6], [0, 0, 1]), lw);
      };
      // headOver draws the head again when something that is behind it is painted over it (the chest, when it is bowed towards who looks): the head on
      // top of everything, and over it, only within its circle, what is truly in front, such as a hand at the face. What is no farther than half a head
      // behind the middle of the head is beside it or in front (the hands at the ears); a limb that crosses that depth is cut there. A head held up over
      // its neck is one line with the chest, which covers only its lower arc: that join, and the scarf in it, are left as they are. And an arm against
      // the face of a head that looks our way (hands over the eyes, a bowed head) is in front of it, wherever its middle is.
      var headShown = {};
      function headOver(order, shapes, head, neck, face, lw) {
        var c = P(head), lost = false, front = [], near = head[2] - 0.06;
        var touches = function (a, b, round) { // whether a stretch with round ends reaches a circle round the head
          var p = P(a), q = P(b), x = q[0] - p[0], y = q[1] - p[1], len = x * x + y * y;
          var u = len ? Math.max(0, Math.min(1, ((c[0] - p[0]) * x + (c[1] - p[1]) * y) / len)) : 0;
          return Math.hypot(c[0] - p[0] - u * x, c[1] - p[1] - u * y) < round * ppm + lw;
        };
        var along = function (s, u) { return [0, 1, 2].map(function (k) { return s.a[k] + u * (s.b[k] - s.a[k]); }); };
        var root = P(neck), held = Math.hypot(root[0] - c[0], root[1] - c[1]) >= 0.13 * ppm, down = Math.atan2(root[1] - c[1], root[0] - c[0]);
        var beyondTheJoin = function (s, a, b) { // whether the torso reaches the line of the head elsewhere than where the neck joins it
          if (!held) return true;
          var p = P(a), q = P(b), x = q[0] - p[0], y = q[1] - p[1], len = x * x + y * y, ring = 0.12 * ppm + lw / 2;
          for (var k = 0; k < 36; k++) {
            var at = down + Math.PI / 3 + k * (4 * Math.PI / 3) / 35, o = [c[0] + ring * Math.cos(at), c[1] + ring * Math.sin(at)];
            var u = len ? Math.max(0, Math.min(1, ((o[0] - p[0]) * x + (o[1] - p[1]) * y) / len)) : 0;
            if (Math.hypot(o[0] - p[0] - u * x, o[1] - p[1] - u * y) < s.half * ppm + lw / 2) return true;
          }
          return false;
        };
        var atFace = function (s) { // whether a stretch is against the face
          var x = [0, 1, 2].map(function (k) { return s.b[k] - s.a[k]; }), len = x[0] * x[0] + x[1] * x[1] + x[2] * x[2];
          var u = len ? Math.max(0, Math.min(1, [0, 1, 2].reduce(function (n, k) { return n + (head[k] - s.a[k]) * x[k]; }, 0) / len)) : 0;
          var from = along(s, u).map(function (v, k) { return v - head[k]; });
          return face[2] > -0.2 && Math.hypot(from[0], from[1], from[2]) < 0.2 && from[0] * face[0] + from[1] * face[1] + from[2] * face[2] > 0.04;
        };
        order.forEach(function (name, i) {
          (shapes[name] || []).forEach(function (s) {
            if (name.indexOf('arm') === 0 && atFace(s)) {
              if (touches(s.a, s.b, 0.145 + s.half)) front.push({ s: s, from: s.a, to: s.b });
              return;
            }
            var cross = s.a[2] === s.b[2] ? null : (near - s.a[2]) / (s.b[2] - s.a[2]);
            var cut = cross !== null && cross > 0 && cross < 1 ? along(s, cross) : null;
            var over = s.a[2] > near ? [s.a, cut || s.b] : s.b[2] > near ? [cut || s.a, s.b] : null;
            var under = s.a[2] <= near ? [s.a, cut || s.b] : s.b[2] <= near ? [cut || s.a, s.b] : null;
            if (over && cut && s.round) { // the round end stops at the cut: it does not reach over what is behind
              var p = P(over[0]), q = P(over[1]), long = Math.hypot(q[0] - p[0], q[1] - p[1]) / ppm;
              var back = long ? (s.half + lw / ppm) / long : 1;
              var end = s.a[2] > near ? 1 : 0;
              if (back >= 1) over = null; // shorter than it is thick: its round end alone would be a dot
              else over[end] = over[end].map(function (v, k) { return v + (over[1 - end][k] - v) * back; });
            }
            if (over && touches(over[0], over[1], 0.145 + s.half)) front.push({ s: s, from: over[0], to: over[1] });
            if (under && i >= order.indexOf('trunk') && touches(under[0], under[1], 0.12 + s.half + lw / ppm) && (!s.torso || beyondTheJoin(s, under[0], under[1]))) lost = true;
          });
        });
        top.style.display = lost ? '' : 'none'; // style, so that what counts the drawing does not count it
        for (var key in headShown) headShown[key].style.display = 'none';
        if (!lost) return;
        var far = Math.hypot(neck[0] - head[0], neck[1] - head[1], neck[2] - head[2]) || 1, k = Math.min(1, 0.11 / far);
        var join = P([head[0] + (neck[0] - head[0]) * k, head[1] + (neck[1] - head[1]) * k, head[2] + (neck[2] - head[2]) * k]);
        var at = 'M ' + c[0].toFixed(1) + ' ' + c[1].toFixed(1);
        var round = function (parent, key, colour, wide) { put(parent, key, 'path', { d: at + ' L ' + c[0].toFixed(1) + ' ' + (c[1] - 0.001 * ppm).toFixed(2), 'stroke-linecap': 'round', fill: 'none', stroke: colour, 'stroke-width': wide.toFixed(2) }); };
        round(skull, 'headink', ink, 0.24 * ppm + 2 * lw);
        round(skull, 'headpaper', COLOURS.paper, 0.24 * ppm);
        // the neck's paper again, so the line of the head stays open where the neck joins it
        put(skull, 'headneck', 'path', { d: at + ' L ' + join[0].toFixed(1) + ' ' + join[1].toFixed(1), 'stroke-linecap': 'round', fill: 'none', stroke: COLOURS.paper, 'stroke-width': (0.055 * ppm).toFixed(2) });
        hole.setAttribute('cx', c[0].toFixed(1));
        hole.setAttribute('cy', c[1].toFixed(1));
        var r = 0.145 * ppm + lw;
        hole.setAttribute('r', r.toFixed(2));
        [['x', c[0] - r - 2], ['y', c[1] - r - 2], ['width', 2 * r + 4], ['height', 2 * r + 4]].forEach(function (a) { mask.setAttribute(a[0], a[1].toFixed(1)); });
        var seen = {};
        [0, 1].forEach(function (layer) { // all the lines first, then all the paper, as in each part
          front.forEach(function (f) {
            var part = f.s.parts[layer];
            if (!part || seen[layer + part[0]]) return;
            seen[layer + part[0]] = true;
            var key = 'again' + part[0] + layer, drawnAs = part[1];
            if (f.s.round) { // a limb: only the stretch that is in front
              var p = P(f.from), q = P(f.to);
              drawnAs = copy(drawnAs);
              drawnAs.d = 'M ' + p[0].toFixed(1) + ' ' + p[1].toFixed(1) + ' L ' + q[0].toFixed(1) + ' ' + q[1].toFixed(1);
            }
            put(again, key, 'path', drawnAs);
            headShown[key] = made[key];
            made[key].style.display = '';
            again.appendChild(made[key]); // in this order, this frame
          });
        });
      }
      it.fig = fig;
      it.foot = foot;
      it.draw(0);
    }

    // ---- nothing stands between who looks and the figure: what would be painted over it goes behind it, whose paper hides it
    var BODY = [[6, 0.17], [6, 0], [4, 0], [3, 0], [2, 0], [0, 0], [11, 0], [17, 0], [12, 0], [18, 0], [13, 0], [19, 0], [22, 0], [26, 0], [23, 0], [27, 0], [24, 0], [28, 0]];
    function onFloor(node, x, y) { // a point of an item as it stands on the drawing
      var m = node.transform.baseVal.consolidate();
      return m ? [m.matrix.a * x + m.matrix.c * y + m.matrix.e, m.matrix.b * x + m.matrix.d * y + m.matrix.f] : [x, y];
    }
    // covers says whether it is painted over a figure and reaches it at t.
    function covers(it, figure, t) {
      if (it.fig || it.g.parentNode !== over || it.g.style.display === 'none' || !(figure.g.compareDocumentPosition(it.g) & 4)) return false;
      var box = it.g.getBBox(), a = onFloor(it.g, box.x, box.y), b = onFloor(it.g, box.x + box.width, box.y + box.height), pose = figure.fig.at(t + figure.lead);
      return BODY.some(function (p) {
        var q = pose.P[p[0]], at = onFloor(figure.g, figure.foot[0] + q[0] * figure.ppm, figure.foot[1] - (q[1] + p[1]) * figure.ppm + q[2] * figure.ppm * FIGURE_DEPTH);
        return at[0] >= Math.min(a[0], b[0]) && at[0] <= Math.max(a[0], b[0]) && at[1] >= Math.min(a[1], b[1]) && at[1] <= Math.max(a[1], b[1]);
      });
    }
    function covering(t) {
      var figures = items.filter(function (it) { return it.fig; });
      return items.filter(function (it) { return figures.some(function (f) { return covers(it, f, t); }); });
    }
    function uncover() {
      var first = [].filter.call(over.childNodes, function (g) { return items.some(function (it) { return it.fig && it.g === g; }); })[0];
      if (!first) return;
      var times = [];
      for (var t = 0; t < scene.duration; t += 0.25) times.push(t);
      times.push(Math.max(0, scene.duration - 0.02));
      times.forEach(function (t) {
        items.forEach(function (it) { if (it.draw) it.draw(t + it.lead); place(it, t + it.lead); });
        covering(t).forEach(function (it) { over.insertBefore(it.g, first); });
      });
      items.forEach(function (it) { if (it.draw) it.draw(0); place(it, 0); });
    }

    // arrangeSet lays the scene out in its set: the set's own things pale, the scene's where sets.js says, each at its size, and the figure using
    // what there is to use.
    function arrangeSet(previous) {
      use(scene.light);
      var PPM = SETS.PPM;
      chosen = Looks.shots.direct(scene.index, asked, planned.map(function (p) { return { name: p.name, id: p.o.id, role: p.o.role }; }), previous);
      var lead = chosen.index >= 0 ? planned[chosen.index] : null;
      var accent = pending.length ? pending[0].o.accent : undefined;
      var word = Looks.shots.wordOf(scene, asked, accent, lead ? lead.it.begins : 0);
      layout = Looks.sets.stage({ set: scene.set, light: scene.light, shot: chosen.shot, main: chosen.main, run: scene.run, duration: scene.duration, word: word,
        from: scene.before === scene.set && previous ? previous.view : null, above: above, free: !Looks.letter,
        big: behindBig && pending.some(function (p) { return p.big && p.big.size > 0; }),
        pieces: planned.map(function (p) { return { name: p.name, role: p.o.role, o: p.o }; }) });
      var lit = scene.light === 'night' || scene.light === 'rain' || scene.light === 'dawn';
      var set = el('g', {}, under), standing = [];
      SETS.back(layout, {
        ground: GROUND, middle: MIDDLE,
        path: function (d, colour, opacity) { el('path', { d: d, fill: 'none', stroke: COLOURS[colour] || palette.glow, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', opacity: opacity || 1 }, set); },
        dot: function (x, y, r, colour, opacity) { el('circle', { cx: x, cy: y, r: r, fill: COLOURS[colour] || palette.glow, stroke: 'none', opacity: opacity }, set); },
        pane: function (x, y, w, h, on) { el('rect', { x: x, y: y, width: w, height: h, fill: on ? palette.glow : 'none', stroke: COLOURS.soft, opacity: on ? 0.85 : 0.35 }, set); }
      });
      // a thing of the set, at its place and size
      function stand(name, o, x, z, m, y) {
        var it = thing(o, [MIDDLE, GROUND], over), on = SETS.point(x, z, GROUND, MIDDLE);
        it.name = name;
        it.begins = 0;
        it.drawing = -0.1;
        var h = m * PPM * on.scale;
        strokes(it, o, name, { x: on.x / W, foot: (on.foot - y * PPM * on.scale) / H, w: 2.2 * h / W, h: h / H });
        it.depth = 0;
        it.z = z;
        return it;
      }
      var own = setThings; // the set's things by what they are
      var LAMPS = { streetlamp: 1, lantern: 1, sun: 1, candle: 1, window: 1, house: 1, building: 1 };
      layout.fixed.forEach(function (f) {
        if (f.hidden || !(SHAPES[f.p] || Looks.drawings[f.p])) return;
        // what is wide is not drawn wider than it is
        var it = stand(f.p === 'guitar' ? 'stood-guitar' : f.p, { color: f.lit ? 'ink' : 'soft', lit: lit && LAMPS[f.p] ? 0 : undefined }, f.x, f.z, f.m, f.y);
        if (!f.lit && it.gesture) it.gesture = function () { return { dx: 0, dy: 0, rot: 0, sx: 1, sy: 1 }; }; // only what the scene is about moves
        standing.push(it);
        own.push({ f: f, it: it, metres: it.made.tall / (SETS.PPM * SETS.point(f.x, f.z, GROUND, MIDDLE).scale) });
        if (f.p === 'window' && !pane) pane = it;
      });
      // lain redraws the bed under the figure as it lies at the end of the scene: a mattress as long as the body, its pillow at the head
      function lain(bed, figure) {
        figure.draw(scene.duration);
        var body = figure.g.getBBox(), pose = figure.fig.at(scene.duration), right = pose.P[6][0] > pose.P[0][0];
        figure.draw(0);
        var on = SETS.point(bed.f.x, bed.f.z, GROUND, MIDDLE), m = PPM * on.scale;
        var half = body.width / 2 + 0.14 * m, deep = 0.2 * m;
        var top = Math.min(body.y + body.height - 0.09 * m, on.foot - 0.32 * m), under = top + deep, foot = Math.max(on.foot, under + 0.14 * m);
        var post = function (x, high) { return { d: box(x - 0.055 * m, top - high, 0.11 * m, foot - top + high), fill: true }; };
        var head = right ? half : -half;
        SHAPES['bed-lain'] = [post(head, 0.42 * m), post(-head, 0.14 * m), { d: box(-half, top, 2 * half, deep), fill: true },
          { d: box(head + (right ? -0.5 : 0.06) * m, top - 0.11 * m, 0.44 * m, 0.11 * m), fill: true }, { d: seg(-half, top + deep * 0.45, half, top + deep * 0.45) }];
        var e = extent(SHAPES['bed-lain']), cx = body.x + body.width / 2;
        while (bed.it.g.firstChild) bed.it.g.removeChild(bed.it.g.firstChild);
        strokes(bed.it, { color: 'soft' }, 'bed-lain', { x: (cx + (e[0] + e[2]) / 2) / W, foot: foot / H, w: (e[2] - e[0]) / W, h: (e[3] - e[1]) / H });
        delete SHAPES['bed-lain'];
        bed.it.gesture = null;
        bed.it.acting = null;
        bed.it.z = figure.z - 0.01;
      }
      var fig = null, figures = 0, pane = null;
      planned.forEach(function (p, i) {
        var it = p.it, o = p.o, spot = layout.places[i] || { hidden: true };
        it.role = p === lead ? 'main' : spot.table || spot.air ? 'small' : 'side';
        it.said = p.said = it.begins;
        it.begins = 0;
        it.drawing = -0.1;
        it.depth = 0;
        it.z = spot.z || 0;
        if (p.name === 'figure' && !spot.hidden) {
          var told = spot.o || layout.figure.o;
          it.ppm = PPM;
          it.centre = [MIDDLE, GROUND - 0.86 * PPM];
          it.said = -1;
          figure(it, told, [MIDDLE, GROUND], figures++ > 0);
          if (!told.anchor && !told.lie) it.fig.move(spot.x, spot.z);
          it.draw(0);
          if (!fig) fig = it.fig;
          standing.push(it);
          return;
        }
        if (spot.hidden) {
          it.role = null;
          it.draw = function () { it.g.style.display = 'none'; };
          return;
        }
        var on = SETS.point(spot.x, spot.z, GROUND, MIDDLE);
        if (spot.table) { // a low table of the room, with its two legs
          var top = on.foot - spot.y * PPM * on.scale, half = 0.31 * PPM * on.scale;
          el('path', { d: 'M ' + (on.x - half) + ' ' + top + ' L ' + (on.x + half) + ' ' + top + ' M ' + (on.x - half + 8) + ' ' + top + ' L ' + (on.x - half + 8) + ' ' + on.foot + ' M ' + (on.x + half - 8) + ' ' + top + ' L ' + (on.x + half - 8) + ' ' + on.foot, fill: 'none', stroke: COLOURS.soft }, set);
        }
        var h = spot.m * PPM * on.scale;
        it.named = true;
        strokes(it, o, p.name, { x: on.x / W, foot: (on.foot - spot.y * PPM * on.scale) / H, w: 1.8 * h / W, h: h / H });
        p.metres = it.made.tall / (SETS.PPM * on.scale);
        standing.push(it);
        var box = it.g.getBBox();
        p.box = [box.x, box.y, box.x + box.width, box.y + box.height];
      });
      // the bed of who lies on it is made to their measure: the bed of the set is shorter than a figure, and the one on it would hide it whole
      var sleeper = layout.figure && layout.figure.o.lie && standing.filter(function (it) { return it.fig; })[0];
      var theirs = sleeper && own.filter(function (x) { return x.f.p === 'bed'; })[0];
      if (theirs) lain(theirs, sleeper);
      // what is nearer is drawn over what is farther; but a thing of the scene is never under a thing of the set it shares the picture with
      var order = standing.map(function (it) { return { it: it, z: it.z }; });
      var named = planned.filter(function (p, i) { return p.name !== 'figure' && !(layout.places[i] || { hidden: true }).hidden; }).map(function (p) { return p.it; });
      order.forEach(function (one) {
        if (named.indexOf(one.it) < 0) return;
        var a = one.it.g.getBBox();
        own.forEach(function (set) {
          var b = set.it.g.getBBox();
          if (a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height) one.z = Math.max(one.z, set.it.z + 0.001);
        });
      });
      order.sort(function (a, b) { return a.z - b.z; }).forEach(function (one) { over.appendChild(one.it.g); });
      var indoor = layout.spec.back === 'wall' || layout.spec.back === 'curtain' || layout.spec.ground === 'table';
      if (indoor && scene.light === 'rain' && pane) { // under a roof the rain is only seen through the window
        var b = pane.g.getBBox(), drops = Looks.rng(53);
        for (var r = 0; r < 14; r++) {
          var x = b.x + b.width * (0.15 + 0.7 * drops()), y = b.y + b.height * (0.1 + 0.6 * drops());
          el('path', { d: 'M ' + x.toFixed(1) + ' ' + y.toFixed(1) + ' l -4 ' + (b.height * 0.16).toFixed(1), stroke: COLOURS.soft, fill: 'none' }, pane.g);
        }
      }
      if (!indoor && scene.light === 'rain' || layout.spec.snowing) {
        var chance = Looks.rng(53), rain = scene.light === 'rain';
        for (var n = 0; n < (rain ? 150 : 110); n++) {
          var node = el(rain ? 'path' : 'circle', rain ? { stroke: COLOURS.soft, 'stroke-width': 2 } : { r: 2 + chance() * 2.5, fill: scene.light === 'night' ? '#ffffff' : COLOURS.soft }, weather);
          falling.push({ node: node, rain: rain, x: chance() * (W + 200), y: chance() * H, v: rain ? 700 + chance() * 350 : 60 + chance() * 60, sway: chance() * 6 });
        }
      }
      portal = stretch = null;
      var follow = fig ? function (t) { return fig.follow(t); } : null;
      lastView = function (t) { return Looks.sets.camera(layout, t, follow); };
      actOn(own); // before what covers the figure is put behind it: an act takes a piece elsewhere
      if (fig) {
        var cast = items.filter(function (it) { return it.fig; });
        Looks.sets.fit(layout, scene.duration, fig, function (t) {
          cast.forEach(function (it) { if (it.draw) it.draw(t + it.lead); place(it, t + it.lead); });
          aim(cameraAt(t));
          var worst = 0, from = stage.getBoundingClientRect();
          cast.forEach(function (it) {
            var pose = it.fig.at(t + it.lead), m = it.g.getScreenCTM();
            if (!m) return;
            FIGURE_POINTS.forEach(function (p) {
              var q = onSheet(it, pose, p);
              worst = Math.max(worst, Looks.sets.beyondOf(m.a * q[0] + m.c * q[1] + m.e - from.left, m.b * q[0] + m.d * q[1] + m.f - from.top, W, H));
            });
          });
          return worst;
        });
        cast.forEach(function (it) { if (it.draw) it.draw(0); place(it, 0); });
      }
      uncover();
      chosen.view = lastView(scene.duration);
      chosen.kept = planned.map(function (p) { return p.name; });
      join = scene.after && scene.after !== scene.set ? { kind: 'window', 'in': scene.duration - 0.7 } : null;
      return chosen;
    }

    // actOn makes each piece the plan gives an act do it: the one the scene brings or, when the set has it already, the set's own.
    function actOn(own) {
      var figureAt = MIDDLE;
      planned.forEach(function (p, i) {
        var spot = layout.places[i];
        if (p.name === 'figure' && spot && !spot.hidden) figureAt = SETS.point(spot.x || 0, spot.z || 0, GROUND, MIDDLE).x;
      });
      // lamps are the pieces whose light does something: over the drawing, the shade of the scene and the light each gives round it
      var lamps = [], air = null, veil = null;
      function lamp(it, made, said) {
        if (!air) {
          air = el('g', { 'data-air': '1' }, cam);
          veil = el('rect', { x: -3 * W, y: -3 * H, width: 7 * W, height: 7 * H, fill: SHADE, stroke: 'none', opacity: 0 }, air);
          if (!svg.querySelector('#lamplight')) {
            var fade = el('radialGradient', { id: 'lamplight' }, svg.querySelector('defs'));
            [[0, 0.85], [0.35, 0.55], [0.7, 0.18], [1, 0]].forEach(function (s) { el('stop', { offset: s[0], 'stop-color': '#ffc453', 'stop-opacity': s[1] }, fade); });
          }
        }
        var box = [1e9, 1e9, -1e9, -1e9];
        made.parts.forEach(function (part) {
          if (!part.lit) return;
          var x = true;
          part.cmds.forEach(function (c) {
            if (typeof c === 'string') { x = true; return; }
            var k = x ? 0 : 1;
            box[k] = Math.min(box[k], c);
            box[k + 2] = Math.max(box[k + 2], c);
            x = !x;
          });
        });
        if (box[0] > box[2]) box = [0, 0, 0, 0];
        var halo = el('circle', { cx: made.x + (box[0] + box[2]) / 2 * made.s, cy: made.y + (box[1] + box[3]) / 2 * made.s,
          r: Math.max(1.25 * SETS.PPM, 1.1 * Math.max(made.wide, made.tall)), fill: 'url(#lamplight)', stroke: 'none', opacity: 0 }, air);
        lamps.push({ it: it, said: said });
        return function (a, beat, t) {
          halo.setAttribute('opacity', (a.shown ? a.light * (0.85 + 0.15 * beat) : 0).toFixed(3));
          var dusk = Math.max.apply(null, lamps.map(function (l) { return l.it.acting(t).dusk; }));
          var shade = 0.2 * dusk * Looks.dims(scene.light);
          veil.setAttribute('opacity', shade.toFixed(3));
          shadePaper(shade);
        };
      }
      planned.forEach(function (p, i) {
        if (!p.o.act || p.name === 'figure') return;
        var spot = layout.places[i], it = p.it, act = String(p.o.act), used = false, found = null;
        // the set's own: the one the scene is about, when there are two. A piece the figure holds is drawn with it, and does what using it does.
        if (!spot || spot.hidden) {
          var same = own.filter(function (x) { return x.f.p === p.name; });
          found = same.filter(function (x) { return x.f.lit; })[0] || same[0];
          if (!found) return;
          it = found.it;
          used = !!found.f.used;
        }
        if (!it.made) return;
        var said = p.said === undefined ? it.begins : p.said, before = it.draw, plain = it.gesture, made = it.made;
        var side = it.centre[0] < figureAt ? -1 : 1, central = Math.abs(it.centre[0] - figureAt) < 1.6 * SETS.PPM;
        var up = found ? found.f.y * SETS.PPM : 0; // what hangs on a wall falls to the floor
        it.reach = { wide: made.wide, tall: made.tall, dir: side, far: 10 * SETS.PPM, up: up,
          from: central ? side * 1.6 * SETS.PPM : 0, by: central ? -3.2 * side * SETS.PPM : -2 * (it.centre[0] - MIDDLE) };
        var paint = acts.paint(it, made, p.name, act);
        var extra = el('path', { fill: 'none', stroke: made.ink, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }, it.g);
        it.acting = function (t) { return Looks.acted(p.name, act, t, said, { beat: beat(t), beats: scene.allBeats, duration: scene.duration, used: used }); };
        var shines = it.acting(0).light !== null ? lamp(it, made, said) : null;
        var told = function (t) { return acts.gesture(it.acting(t), plain ? plain(t) : null); };
        var quiet = function () { return { lines: [] }; };
        it.draw = function (t) {
          it.gesture = quiet; // the lines of its own are drawn here, as the act leaves them
          before(t);
          it.gesture = told;
          extra.setAttribute('d', told(t).lines.map(function (cmds) { return pathData(cmds, made.x, made.y, made.s); }).join(' '));
          var a = it.acting(t);
          paint(a, beat(t));
          if (shines) shines(a, beat(t), t);
        };
        it.gesture = told;
      });
    }

    // arrange gives the scene its shot: the pieces take their places and sizes around the main one, which is there from the start.
    function arrange(previous, next) {
      if (scene.set) return arrangeSet(previous);
      chosen = Looks.shots.direct(scene.index, asked, planned.map(function (p) { return { name: p.name, id: p.o.id, role: p.o.role }; }), previous);
      var lead = chosen.index >= 0 ? planned[chosen.index] : null;
      var accent = pending.length ? pending[0].o.accent : undefined;
      var word = Looks.shots.wordOf(scene, asked, accent, lead ? lead.it.begins : 0);
      var others = planned.filter(function (p) { return p !== lead; });
      staged = Looks.shots.stage(chosen.shot, others.length, word, scene.duration, chosen.apart);
      var MAIN = mainTall;
      var behind = Looks.company(planned, previous, next).map(function (name) { verbs.shape({ name: name }); var p = planned.pop(); p.behind = true; return p; });
      chosen.kept = planned.concat(behind).map(function (p) { return p.name; });
      hero = lead && lead.name === 'figure' ? lead : null;
      var side = 0, figures = 0;
      (lead ? [lead].concat(others) : others).concat(behind).forEach(function (p) {
        var it = p.it, o = p.o, main = p === lead, spot = main ? { x: 0, z: 0, h: 1 } : p.behind ? BEHIND[behind.indexOf(p)] : staged.places[others.indexOf(p)];
        var b = extent(SHAPES[p.name] || drawingParts(p.name)), wide = b[2] - b[0], tall = Math.max(1, b[3] - b[1]);
        // the main one is never much wider than the height the shot counts with: what is wide is drawn lower
        var h = spot.h * MAIN * (1 + 0.12 * spot.z), most = spot.h * MAIN * (main ? 1.42 : 1.8);
        if (wide / tall * h > most) h = most * tall / Math.max(1, wide);
        it.role = main ? 'main' : p.behind ? 'back' : spot.h > 0.45 ? 'side' : 'small';
        it.depth = spot.z;
        var cx = MIDDLE + spot.x * MAIN, foot = GROUND + spot.z * MAIN * 0.06;
        // every piece is drawn when the scene begins: at its word it does its gesture
        it.said = it.begins;
        it.begins = 0;
        it.drawing = -0.1;
        if (p.behind) { foot -= mainTall * 0.45; it.back = true; }
        if (p.name === 'figure') {
          it.ppm = mainTall / Looks.figure.TALL * (hero ? 1 : spot.h);
          if (hero && !main) {
            apartBy = (Looks.figure.make(o).does === 'hug' ? Looks.figure.HUG.gap : 1) * (side++ ? -1 : 1);
            cx = MIDDLE + apartBy * it.ppm;
            foot = GROUND;
            it.role = 'side';
          }
          it.centre = [cx, foot - 0.86 * it.ppm];
          it.said = -1; // a figure has its movement: it does not hop
          it.depth = 0; // two figures stand on one floor: the camera moves them alike
          figure(it, o, [cx, foot], figures++ > 0);
          if (hero && !main && it.fig.does === 'hug') { // they hug: this one under the one the scene is about
            hero.it.fig.hug(apartBy > 0 ? 'first' : 'second');
            it.fig.hug(apartBy > 0 ? 'second' : 'first');
            it.depth = apartBy > 0 ? -0.01 : 0.01;
          }
          var seen = it.g.getBBox();
          p.box = [seen.x, seen.y, seen.x + seen.width, seen.y + seen.height];
          return;
        }
        if (hero) { // beside a figure everything has its real size, and what is large stands out of its way
          var ppm = mainTall / Looks.figure.TALL;
          h = Math.min(Looks.figure.tallness(p.name) * ppm, 0.6 * H);
          if (wide / tall * h > 2.2 * mainTall) h = 2.2 * mainTall * tall / Math.max(1, wide);
          var half = wide * h / tall / 2, way = spot.x < 0 ? -1 : 1;
          cx = MIDDLE + way * Math.max(Math.abs(spot.x * MAIN), half + 0.55 * mainTall);
          spot = { path: null };
        }
        it.named = true;
        strokes(it, o, p.name, { x: cx / W, foot: foot / H, w: wide * h / tall / W + 0.001, h: h / H });
        if (spot.path) it.path = function (t) { var q = spot.path(t); return [MIDDLE + q[0] * MAIN, it.centre[1]]; };
        var box = it.g.getBBox();
        p.box = [box.x, box.y, box.x + box.width, box.y + box.height];
      });
      // what is nearer is drawn over what is farther, and what crosses over everything
      planned.slice().sort(function (a, b) { return (a.it.path ? 9 : a.it.depth) - (b.it.path ? 9 : b.it.depth); }).forEach(function (p) { over.appendChild(p.it.g); });
      // a piece moves a little around its place, never onto another
      planned.forEach(function (p) {
        p.it.moves.forEach(function (m) {
          m.to = [p.it.centre[0] + clamp(m.to[0] - p.it.centre[0], -0.008 * W, 0.008 * W), p.it.centre[1] + clamp(m.to[1] - p.it.centre[1], -0.008 * H, 0.008 * H)];
          m.scale = clamp(m.scale, 0.85, 1.05);
        });
      });
      return chosen;
    }

    function bar(t) { return scene.downbeats.filter(function (d) { return d <= t; }).length; }

    function putHands(o) {
        var clock = items.filter(function (x) { return x.name === 'clock'; })[0];
        var box = clock && clock.g.getBBox();
        var a = clock ? [box.x + box.width / 2, box.y + box.height / 2] : px(Looks.at('the hands', o.at, [0.5, 0.55], 0.02, 0.02));
        var r = clock ? box.width / 2 * 0.9 : 0.18 * H;
        var it = thing(o, a, top);
        var long = el('path', { d: 'M ' + a[0] + ' ' + (a[1] + r * 0.1) + ' L ' + a[0] + ' ' + (a[1] - r * 0.74), stroke: colour(o.color, 'accent'), 'stroke-linecap': 'round', fill: 'none' }, it.g);
        var short = el('path', { d: 'M ' + a[0] + ' ' + a[1] + ' L ' + a[0] + ' ' + (a[1] - r * 0.46), stroke: COLOURS.ink, 'stroke-linecap': 'round', fill: 'none' }, it.g);
        var pin = el('circle', { cx: a[0], cy: a[1], r: 6, fill: COLOURS.ink, stroke: 'none' }, it.g);
        var start = when(o), stop = Math.max(start + 0.2, num(o.stop, scene.duration)), speed = 420;
        var angle = function (t) {
          var span = stop - start, p = clamp((t - start) / span, 0, 1);
          return speed * span * (p - p * p / 2); // the speed falls evenly to nothing
        };
        clockHand = {
          long: long,
          ends: function (t) {
            var an = angle(t) * Math.PI / 180;
            return [a, [a[0] + Math.sin(an) * r * 0.74, a[1] - Math.cos(an) * r * 0.74]];
          }
        };
        it.draw = function (t) {
          long.setAttribute('transform', 'rotate(' + (angle(t) % 360).toFixed(2) + ' ' + a[0] + ' ' + a[1] + ')');
          short.setAttribute('transform', 'rotate(' + ((40 + angle(t) / 12) % 360).toFixed(2) + ' ' + a[0] + ' ' + a[1] + ')');
          long.style.visibility = short.style.visibility = pin.style.visibility = t >= start ? 'visible' : 'hidden';
        };
      }

    var verbs = {
      // shape draws a piece of the kit or a drawing of the set. role is what it is in the scene: main, side or small; the kit gives it its size and place,
      // and `at` only says which side of the frame it would rather be on.
      shape: function (o) {
        o = o || {};
        var name = Looks.shapeName(o.name, SHAPES);
        if (!name) return;
        var it = thing(o, [W / 2, H / 2], over);
        it.name = name;
        it.ahead = true;
        planned.push({ it: it, o: o, name: name });
      },

      // line draws a straight or bent line from one point to another.
      line: function (o) {
        o = o || {};
        var a = px(Looks.at('a line', o.from, [0.2, 0.5], 0, 0)), b = px(Looks.at('a line', o.to, [0.8, 0.5], 0, 0));
        var it = thing(o, a, under);
        var s = stroke(it.g, curve(a, b, clamp(num(o.bend, 0), -1, 1)).d, colour(o.color, 'ink'));
        var start = when(o), draw = Math.max(0.05, num(o.draw, 0.8));
        it.ahead = true;
        it.draw = function (t) { s.set(ease.inOut((t - start) / draw)); };
      },

      // arrow is a line with a head that arrives when the line does.
      arrow: function (o) {
        o = o || {};
        var a = px(Looks.at('an arrow', o.from, [0.3, 0.5], 0, 0)), b = px(Looks.at('an arrow', o.to, [0.7, 0.5], 0, 0));
        var c = curve(a, b, clamp(num(o.bend, 0.15), -1, 1)), ink = colour(o.color, 'soft');
        var it = thing(o, a, under);
        var s = stroke(it.g, c.d, ink);
        var ang = Math.atan2(b[1] - c.control[1], b[0] - c.control[0]);
        var wing = function (d) { return (b[0] - 16 * Math.cos(ang + d)).toFixed(2) + ' ' + (b[1] - 16 * Math.sin(ang + d)).toFixed(2); };
        var head = stroke(it.g, 'M ' + wing(0.45) + ' L ' + b[0] + ' ' + b[1] + ' L ' + wing(-0.45), ink);
        var start = when(o), draw = Math.max(0.05, num(o.draw, 0.6));
        it.draw = function (t) { s.set(ease.inOut((t - start) / draw)); head.set((t - start - draw * 0.9) / 0.15); };
      },

      // dot is a point that appears, small or large, and beats.
      dot: function (o) {
        o = o || {};
        var a = px(Looks.at('a dot', o.at, [0.5, 0.5], 0, 0));
        var it = thing(o, a, top);
        var c = el('circle', { cx: a[0], cy: a[1], fill: colour(o.color, 'accent'), stroke: 'none' }, it.g);
        var start = when(o), r = o.size === 'large' ? 13 : 7;
        it.draw = function (t) { c.setAttribute('r', (r * ease.out((t - start) / 0.25) * (1 + 0.6 * beat(t))).toFixed(2)); };
        later.push(function () {
          var reach = r * 2, x = a[0], y = Math.min(a[1], 0.8 * H - reach);
          planned.forEach(function (p) {
            if (p.o.role !== 'main' || !p.box) return;
            var b = p.box;
            if (x + reach > b[0] && x - reach < b[2] && y + reach > b[1] && y - reach < b[3]) y = b[1] - reach;
          });
          c.setAttribute('cy', y);
        });
      },

      // wave is a string from one point to another. It lies still until it is plucked at `pluck`, and then it trembles, more on each beat.
      // start is the part of it (0 to 1) that stays still; there says it is already drawn when the scene begins.
      wave: function (o) {
        o = o || {};
        var a = px(Looks.at('a wave', o.from, [0.2, 0.5], 0, 0)), b = px(Looks.at('a wave', o.to, [0.8, 0.5], 0, 0));
        var height = clamp(num(o.height, 0.04), 0, 0.04) * H, cycles = clamp(num(o.cycles, 4), 0.5, 20), still = clamp(num(o.start, 0), 0, 0.9);
        var it = thing(o, a, top);
        var path = el('path', { fill: 'none', stroke: colour(o.color, 'accent'), 'stroke-linecap': 'round' }, it.g);
        var start = when(o), draw = Math.max(0.05, num(o.draw, 1.2)), pluck = num(o.pluck, start);
        var dx = b[0] - a[0], dy = b[1] - a[1], len = Math.hypot(dx, dy) || 1;
        // offset is how far the string is from where it rests, at p (0 to 1) along it
        it.offset = function (p, t) {
          if (p <= still || t <= pluck) return 0;
          var q = (p - still) / (1 - still);
          var swing = height * (0.55 + 0.6 * beat(t)) * ease.out((t - pluck) / 0.35);
          return Math.sin(q * cycles * 2 * Math.PI - (t - pluck) * 9) * swing * Math.pow(Math.sin(Math.PI * q), 0.7);
        };
        it.a = a; it.b = b;
        it.draw = function (t) {
          var head = o.there ? (t >= start - 1e-6 ? 1 : 0) : ease.inOut((t - start) / draw), d = '';
          for (var i = 0; i <= 300; i++) {
            var p = head * i / 300, y = it.offset(p, t);
            d += (i ? 'L ' : 'M ') + (a[0] + dx * p - dy / len * y).toFixed(2) + ' ' + (a[1] + dy * p + dx / len * y).toFixed(2) + ' ';
          }
          path.setAttribute('d', d);
          path.style.visibility = head > 0.001 ? 'visible' : 'hidden';
        };
      },

      // rays are short lines that burst outwards from a point.
      rays: function (o) {
        o = o || {};
        var a = px(Looks.at('rays', o.at, [0.5, 0.5], 0, 0));
        var count = Math.round(clamp(num(o.count, 10), 3, 48)), inner = clamp(num(o.from, 0.08), 0, 0.8) * H, outer = clamp(num(o.to, 0.14), 0, 0.9) * H;
        var room = Math.max(0, 0.84 * H - a[1]); // rays stop before the line of the song
        outer = Math.min(outer, room);
        inner = Math.min(inner, outer * 0.8);
        var it = thing(o, a, under);
        var lines = [];
        for (var i = 0; i < count; i++) {
          var an = (i + 0.5) / count * 2 * Math.PI - Math.PI / 2;
          lines.push(stroke(it.g, 'M ' + (a[0] + inner * Math.cos(an)) + ' ' + (a[1] + inner * Math.sin(an)) + ' L ' + (a[0] + outer * Math.cos(an)) + ' ' + (a[1] + outer * Math.sin(an)), colour(o.color, 'accent')));
        }
        var start = when(o);
        it.draw = function (t) { lines.forEach(function (l, i) { l.set(ease.out((t - start - i * 0.015) / 0.3)); }); };
      },

      // move takes the thing with an id to another place (and size: 1 is as drawn), and slows it into it.
      move: function (o) {
        o = o || {};
        var it = byId[o.id];
        if (!it) { Looks.warn('move: there is no thing "' + o.id + '"'); return; }
        var to = o.to ? px(Looks.at('a move of "' + o.id + '"', o.to, [0.5, 0.5], 0.02, 0.02)) : it.centre;
        it.moves.push({ to: to, scale: clamp(num(o.scale, 1), 0.05, 8), 'in': when(o), over: Math.max(0.05, num(o.over, 1)), ease: o.how === 'steady' ? ease.linear : ease.inOut });
      },

      // hands puts two clock hands at a point: they turn fast, slow down and are still from `stop` on.
      hands: function (o) { handsAsked = true; later.push(function () { putHands(o || {}); }); },

      // beat makes the thing with an id breathe with the beat of the song.
      beat: function (o) {
        o = o || {};
        var it = byId[o.id];
        if (!it) { Looks.warn('beat: there is no thing "' + o.id + '"'); return; }
        it.breathe = 1;
      },

      // shot says how the scene is seen: the kit puts the places of the pieces, their sizes and the camera.
      shot: function (o) { asked = typeof o === 'string' ? { name: o } : o || {}; },

      camera: function () { Looks.warn('camera: the camera is the one of the shot; the call was left out'); },

      // portal: from `in` to the end of the scene the camera goes through the lit window of a shape, and the next scene is what is behind it.
      portal: function (o) {
        o = o || {};
        if (scene.set) return; // in a set the join is the place's: a window when it changes
        if (Looks.given) { Looks.warn('portal: the joins are given; the call was left out'); return; }
        var it = byId[o.id];
        var at = clamp(num(o['in'], scene.duration - 1.5), 0, scene.duration - 0.4);
        at = Math.max(at, scene.duration - 0.8); // later than that it would cover the word of the line as it is sung
        if (!it || it.name !== 'house') {
          Looks.warn('portal: "' + o.id + '" is not a thing with a window (a house); a window opened on the next scene instead');
          join = { kind: 'window', 'in': at };
          return;
        }
        join = { kind: 'portal', 'in': at };
        later.push(function () {
          var p = it.pane;
          if (!p) { join.kind = 'window'; return; }
          portal = join;
          portal.pane = p;
        });
      },

      // stretch: from `in` to the end of the scene the long hand of the clock leaves it and becomes the line given by two points of the screen,
      // and the rest of the scene goes away. The next scene begins with a wave on that same line.
      stretch: function (o) {
        o = o || {};
        if (scene.set) return; // in a set the join is the place's: a window when it changes
        if (Looks.given) { Looks.warn('stretch: the joins are given; the call was left out'); return; }
        if (!handsAsked) {
          Looks.warn('stretch: the scene has no hands to stretch; a window opened on the next scene instead');
          join = { kind: 'window', 'in': clamp(num(o['in'], scene.duration - 0.8), Math.max(0, scene.duration - 0.8), scene.duration - 0.4) };
          return;
        }
        var to = Array.isArray(o.to) && o.to.length === 2 ? o.to : [[0.04, 0.66], [0.96, 0.66]];
        stretch = {
          'in': clamp(num(o['in'], scene.duration - 1.2), 0, scene.duration - 0.3),
          to: [px(Looks.at('the end of a stretch', to[0], [0.04, 0.66], 0, 0)), px(Looks.at('the end of a stretch', to[1], [0.96, 0.66], 0, 0))],
          line: el('path', { stroke: COLOURS.accent, 'stroke-width': LINE, 'stroke-linecap': 'round', fill: 'none', mask: 'url(#words)' }, world)
        };
        stretch.kind = 'stretch';
        join = stretch;
      },

      // raw lets a scene draw by itself (the trial with no kit): make(svg) builds into an empty group of the frame and gives back draw(t).
      raw: function (make) {
        var g = el('g', {}, over), draw = null;
        try { draw = make(g); } catch (e) { Looks.warn('scene ' + (scene.index + 1) + ': ' + e.message); }
        if (typeof draw !== 'function') { Looks.warn('scene ' + (scene.index + 1) + ': the answer gave back no function to draw with'); return; }
        var it = thing({}, [W / 2, H / 2], over);
        it.draw = function (t) {
          try { draw(t); } catch (e) { Looks.warn('scene ' + (scene.index + 1) + ': ' + e.message); }
        };
      },

      // words writes a line of the song as it is sung. place: top, bottom, left, right, middle. accent: its key word. With big the key word is
      // written large in the drawing instead, where the thing happens: {at, size (0.12 of the height at least), how: 'stop' or 'ride', on: a wave, out: when it goes}.
      words: function (line, o) {
        o = o || {};
        var set = Looks.typeset(line, o, wordWidth, W, H, holds);
        if (!line || !line.words) return;
        var bigMade = new Map();
        if (!Looks.letter || (Looks.bare && !Looks.bareWord)) { pending.push({ line: line, o: { accent: o.accent }, big: bigMade }); return; }
        set.big.forEach(function (b) {
          var made = bigWord(b.w, o.big, Looks.arrival(b.w));
          pending.forEach(function (p) { p.big.forEach(function (other) { other.cutAt(made.start - 0.3); }); });
          bigMade.set(b.w, made);
        });
        pending.push({ line: line, o: o, big: bigMade });
      }
    };

    // paperUnderLine lays what keeps the line of the song readable whatever the camera brings under it: the paper of the scene rising to it,
    // thinner over a drawing that takes the whole frame. It is part of the scene, so it keeps its light and goes where the scene goes.
    function paperUnderLine() {
      if (!Looks.letter) return;
      var id = 'veil' + scene.index, tall = TALL ? (above ? 0.34 : 0.4) : veiled ? 0.3 : 0.2;
      var fade = el('linearGradient', { id: id, x1: 0, y1: above ? 1 : 0, x2: 0, y2: above ? 0 : 1 }, svg.querySelector('defs'));
      (TALL ? [[0, 0], [0.18, 0.72], [0.5, 0.72], [1, 0.12]] : veiled ? [[0, 0], [0.5, 0.5], [1, 0.66]] : [[0, 0], [0.45, 0.88], [1, 0.94]]).forEach(function (stop) {
        papered.push([el('stop', { offset: stop[0], 'stop-color': COLOURS.paper, 'stop-opacity': stop[1] }, fade), 'stop-color']);
      });
      veil.setAttribute('y', above ? 0 : H * (1 - tall));
      veil.setAttribute('height', H * tall);
      veil.setAttribute('fill', 'url(#' + id + ')');
    }

    // shadePaper gives the paper painted over the drawing the colour it has under a shade of this much.
    function shadePaper(v) {
      var part = function (c, i) { return parseInt(c.slice(1 + 2 * i, 3 + 2 * i), 16); };
      var mixed = 'rgb(' + [0, 1, 2].map(function (i) { return Math.round(part(sheet, i) * (1 - v) + part(SHADE, i) * v); }).join(',') + ')';
      papered.forEach(function (p) { p[0].setAttribute(p[1], mixed); });
    }

    function wordWidth(text, size) { measure.font = WEIGHT + ' ' + size + 'px ' + FACE; return measure.measureText(text).width; }

    // wordOn draws a word of a line at (x, y) of its layer, at a size, in its colour, and gives how to show it at a moment: come in as the scene
    // says, the underline of the key word under it, leaving when the line does.
    function wordOn(layer, w, x, y, size, wide, hot, dim, first, leaves) {
      var ink = hot ? type.accent || SKIN.accent || COLOURS.accent : type.color || SKIN.ink || COLOURS.ink;
      var g = el('g', {}, layer);
      var attrs = { x: x.toFixed(2), y: y.toFixed(2), 'font-family': FACE, 'font-weight': WEIGHT, 'font-size': size };
      var halo = null, glyphs = null, parts = [], cursor = null;
      var make = function (extra) { var a = {}; for (var k in attrs) a[k] = attrs[k]; for (var k2 in extra) a[k2] = extra[k2]; return el('text', a, g); };
      var penned = [];
      if (enter === 'drawn') { // the paper first, then the pen goes over the edge of one letter after another and the ink fills it
        halo = make({ fill: COLOURS.paper, stroke: COLOURS.paper, 'stroke-width': size / 4, 'stroke-linejoin': 'round' });
        halo.textContent = w.text;
        papered.push([halo, 'fill'], [halo, 'stroke']);
        glyphs = make({ fill: ink, stroke: ink, 'stroke-width': Math.max(0.8, size / 48), 'stroke-linejoin': 'round' });
        Array.from(w.text).forEach(function (c) { var span = el('tspan', {}, glyphs); span.textContent = c; penned.push(span); });
      } else {
        glyphs = make(SKIN.boxed ? { fill: ink } : { fill: ink, stroke: COLOURS.paper, 'stroke-width': size / 4, 'stroke-linejoin': 'round', 'paint-order': 'stroke' });
        if (!SKIN.boxed) papered.push([glyphs, 'stroke']);
        if (enter === 'letter' || enter === 'typed') Array.from(w.text).forEach(function (c) { var span = el('tspan', {}, glyphs); span.textContent = c; parts.push(span); });
        else glyphs.textContent = w.text;
      }
      if (enter === 'typed') cursor = el('rect', { y: y - size * 0.75, width: Math.max(2, size / 14), height: size * 0.92, fill: ink, opacity: 0 }, g);
      var mark = hot ? stroke(g, 'M ' + x + ' ' + (y + size * 0.3) + ' L ' + (x + wide) + ' ' + (y + size * 0.3), ink) : null;
      return function (now) {
        var how = Looks.entrance(w, now, enter, first);
        g.setAttribute('opacity', (how.alpha * (dim ? 0.42 : 1) * (1 - clamp((now - leaves) / 0.25, 0, 1))).toFixed(3));
        g.setAttribute('transform', 'translate(0 ' + how.rise.toFixed(2) + ')');
        parts.forEach(function (span, i) { var k = how.letter(i).toFixed(3); span.setAttribute('fill-opacity', k); span.setAttribute('stroke-opacity', k); });
        if (cursor) {
          cursor.setAttribute('opacity', how.typing ? 1 : 0);
          if (how.typing) cursor.setAttribute('x', (x + wordWidth(Array.from(w.text).slice(0, how.typing).join(''), size) + 2).toFixed(2));
        }
        if (enter === 'drawn') {
          var run = size * 4, hand = how.pen * (penned.length + 0.6); // run is longer than the edge of a letter
          penned.forEach(function (span, i) {
            var done = clamp(hand - i, 0, 1);
            span.setAttribute('stroke-dasharray', run + ' ' + run);
            span.setAttribute('stroke-dashoffset', (run * (1 - done)).toFixed(1));
            span.setAttribute('fill-opacity', clamp((done - 0.4) / 0.6, 0, 1).toFixed(3));
            span.setAttribute('visibility', done > 0 ? 'visible' : 'hidden');
          });
          glyphs.setAttribute('stroke-opacity', (1 - clamp((now - w.start - 0.9) / 0.3, 0, 1)).toFixed(3)); // written, it is a letter like any other
          halo.setAttribute('opacity', clamp(how.pen * 2, 0, 1).toFixed(3));
        }
        if (mark) mark.set(ease.inOut((now - w.start - 0.05) / 0.45));
      };
    }

    // writeLine puts the small line where it was found room for it.
    function writeLine(p, spot) {
      var opts = { keep: true, spot: spot };
      for (var key in p.o) opts[key] = p.o[key];
      var set = Looks.typeset(p.line, opts, wordWidth, W, H, []), placed = new Map();
      lineCount++;
      set.small.forEach(function (s) {
        var w = s.w, hot = s.hot && !s.dim;
        var entry = { text: w.text, start: w.start, alpha: Looks.arrival(w), key: hot, size: set.size / H, dim: s.dim,
          draw: wordOn(screen, w, s.x, s.y, set.size, s.wide, hot, s.dim, p.line.words[0].start, spot.leaves) };
        entry.node = screen.lastChild;
        if (TALL) entry.node.setAttribute('data-line', lineCount); // a kit that boxes the line takes all its words
        lineWords.push(entry);
        placed.set(w, entry);
      });
      p.line.words.forEach(function (w) {
        if (p.big.has(w)) words.push(p.big.get(w));
        else if (placed.has(w)) words.push(placed.get(w));
      });
    }

    // bigWord is the key word as part of the drawing: it lives in the world of the scene, so the camera moves over it.
    function bigWord(w, o, alpha) {
      var part = Math.min(num(o.size, 0.15), 0.18);
      if (part < 0.12) { Looks.warn('the big word "' + w.text + '" was smaller than 0.12: made 0.12'); part = 0.12; }
      var size = part * H, text = w.text.replace(/[.,;:]+$/, '');
      var lettered = SKIN.big || null, face = FACE, weight = WEIGHT;
      if (lettered) {
        if (lettered.upper) text = text.toUpperCase();
        if (!type.pack) { face = lettered.font; weight = lettered.weight; }
      }
      var at = [W / 2, BIG * H + size * 0.33];
      var how = Looks.pick('way of a word', o.how, { pop: 1, stop: 1, ride: 1 }, 'pop');
      var holding = el('g', {}, bigs), g = el('g', {}, holding);
      var attrs = { 'font-family': face, 'font-weight': weight, 'font-size': size, fill: type.accent || COLOURS.accent, stroke: COLOURS.paper, 'stroke-width': size * 0.12,
        'stroke-linejoin': 'round', 'paint-order': 'stroke' };
      if (lettered) {
        attrs.fill = type.accent || lettered.fill;
        attrs.stroke = lettered.edge(type.accent);
        attrs.style = 'filter:drop-shadow(' + (size * 0.08).toFixed(1) + 'px ' + (size * 0.08).toFixed(1) + 'px 0 ' + lettered.shadow + ')';
      }
      measure.font = weight + ' ' + size + 'px ' + face;
      var wide = measure.measureText(text).width, letters = [];
      if (how === 'ride') {
        var x = at[0] - wide / 2;
        Array.from(text).forEach(function (c, i) {
          var lw = measure.measureText(c).width, t = el('text', attrs, g);
          t.textContent = c;
          letters.push({ node: t, x: x + lw / 2 });
          t.setAttribute('text-anchor', 'middle');
          x = at[0] - wide / 2 + measure.measureText(text.slice(0, i + 1)).width;
        });
      } else {
        var t = el('text', attrs, g);
        t.setAttribute('x', at[0]);
        t.setAttribute('y', at[1]);
        t.setAttribute('text-anchor', 'middle');
        t.textContent = text;
      }
      // in a vertical picture the word is placed by its ink, with the edge and the shade of its letters: that is what is seen of it
      var tight = null;
      if (TALL) {
        measure.font = weight + ' ' + size + 'px ' + face;
        var ink = Looks.inked(measure, text), rim = 0.08 * size;
        tight = { x: at[0] - wide / 2 + ink.x - rim, y: at[1] + ink.y - rim, w: ink.w + 2 * rim, h: ink.h + 2 * rim,
          letters: ink.letters.map(function (l) { return [(rim + l[0] * ink.w) / (ink.w + 2 * rim), (rim + l[1] * ink.h) / (ink.h + 2 * rim), (rim + l[2] * ink.w) / (ink.w + 2 * rim), (rim + l[3] * ink.h) / (ink.h + 2 * rim)]; }) };
      }
      var until = Math.max(w.start + 0.2, num(o.until, w.start + 0.4));
      var leaves = Math.max(w.start + 0.5, num(o.out, 1e9)); // when it goes, if the camera is going somewhere else
      var cut = 1e9; // when the next large word comes
      return {
        text: w.text, start: w.start, alpha: alpha, key: true, size: part, node: g, ink: tight,
        // letters is where each letter begins and ends, as parts of the width of the word
        letters: function () {
          measure.font = weight + ' ' + size + 'px ' + face;
          return Looks.lettersOf(text, function (t) { return measure.measureText(t).width; });
        },
        seen: function () { return Number(g.getAttribute('opacity')) * Number(lead.style.opacity === '' ? 1 : lead.style.opacity); },
        // onScreen is the box the word takes of the frame, or nothing while it is not seen. It stays in its band whatever the camera does.
        onScreen: function () {
          if (Number(g.getAttribute('opacity')) < 0.05) return null;
          var bb = tight ? { x: tight.x, y: tight.y, width: tight.w, height: tight.h } : holding.getBBox(), m = holding.transform.baseVal.consolidate();
          m = m ? m.matrix : { a: 1, d: 1, e: 0, f: 0 };
          var x0 = bb.x * m.a + m.e, y0 = bb.y * m.d + m.f;
          return [x0, y0, x0 + bb.width * m.a, y0 + bb.height * m.d];
        },
        // fit puts the word in its band, never taller than a quarter of the frame.
        fit: function () {
          holding.removeAttribute('transform');
          if (tight) { // where over found room for its ink; with none looked for, in the middle as wide as the frame lets
            var to = this.spot || { x: W / 2, y: BIG * H, s: Math.min(1, WIDEST * W / tight.w) };
            holding.setAttribute('transform', 'translate(' + to.x + ' ' + to.y + ') scale(' + to.s + ') translate(' + (-(tight.x + tight.w / 2)) + ' ' + (-(tight.y + tight.h / 2)) + ')');
            return;
          }
          var box = this.onScreen();
          if (!box) return;
          var wd = box[2] - box[0], ht = box[3] - box[1];
          var want = this.spot || { x: W / 2, y: BIG * H, s: 1 };
          // behind the cast it is as large as it may be: they stand in front of part of it
          var s = (behindBig ? Math.min(1.9, 0.9 * W / wd, 0.34 * H / ht) : Math.min(1, WIDEST * W / wd, 0.22 * H / ht)) * want.s;
          var tx = want.x - (box[0] + box[2]) / 2, ty = want.y - (box[1] + box[3]) / 2;
          var bb = holding.getBBox(), lx = bb.x + bb.width / 2, ly = bb.y + bb.height / 2;
          holding.setAttribute('transform', 'translate(' + (lx + tx) + ' ' + (ly + ty) + ') scale(' + s + ') translate(' + (-lx) + ' ' + (-ly) + ')');
        },
        // measure is the size it has in its band
        behind: behindBig, holding: holding,
        measure: function () {
          holding.removeAttribute('transform');
          var bb = holding.getBBox(), s = Math.min(1, WIDEST * W / Math.max(1, bb.width), 0.22 * H / Math.max(1, bb.height));
          return [bb.width * s, bb.height * s];
        },
        until: num(o.out, 1e9), word: w,
        drop: function () { this.draw = this.fit = function () {}; this.onScreen = function () { return null; }; holding.remove(); },
        cutAt: function (at) { cut = Math.min(cut, at); },
        draw: function (now) {
          var k = alpha(now);
          g.setAttribute('opacity', (k * (1 - clamp((now - Math.min(leaves, cut)) / 0.35, 0, 1))).toFixed(3));
          if (how === 'ride') {
            var wave = byId[o.on];
            letters.forEach(function (l) {
              var p = clamp((l.x - (wave ? wave.a[0] : 0)) / (wave ? wave.b[0] - wave.a[0] : W), 0, 1);
              var dy = wave ? wave.offset(p, now) : 0;
              l.node.setAttribute('x', l.x.toFixed(2));
              l.node.setAttribute('y', (at[1] + dy).toFixed(2));
            });
          } else if (TALL) {
            // as wide as the frame lets, it cannot come from a side nor grow past its size: it grows into its place, turning a little when it stops
            var there = ease.out((now - w.start) / (how === 'stop' ? until - w.start : 0.3)), small = 0.75 + 0.25 * there;
            g.setAttribute('transform', 'translate(' + at[0] + ' ' + (at[1] - size * 0.3) + ') rotate(' + (how === 'stop' ? -4 * (1 - there) : 0).toFixed(2) + ') scale(' + small.toFixed(4) + ') translate(' + (-at[0]) + ' ' + (-(at[1] - size * 0.3)) + ')');
          } else if (how === 'stop') {
            // it comes turning and slides to a halt, at the same moment as what it names
            var left = 1 - clamp((now - w.start) / (until - w.start), 0, 1), q = left * left;
            g.setAttribute('transform', 'translate(' + (-q * size * 1.6).toFixed(2) + ' 0) rotate(' + (-q * 14).toFixed(2) + ' ' + at[0] + ' ' + (at[1] - size * 0.3) + ')');
          } else {
            var s = 1 + 0.25 * (1 - ease.out((now - w.start) / 0.3));
            g.setAttribute('transform', 'translate(' + at[0] + ' ' + (at[1] - size * 0.3) + ') scale(' + s.toFixed(4) + ') translate(' + (-at[0]) + ' ' + (-(at[1] - size * 0.3)) + ')');
          }
        }
      };
    }

    // cameraAt is the view of the shot as a point of the drawing, a zoom, how much it is pressed from above and its side.
    var SEAT = 0.56; // where on the frame the middle of the main piece falls
    function cameraAt(t) {
      if (lastView) { // the view of the set: what it looks at in the middle, so many metres tall
        // drawn a little farther than the miniature sees it, and the floor well over the line of the song
        var w = lastView(t), on = SETS.point(w.x, w.z, GROUND, MIDDLE);
        if (TALL) { // the middle of the picture is w.y metres over the floor there: of the figure, which stands by its own measure of depth
          var floor = layout.figure ? GROUND + w.z * FIGURE_DEPTH * SETS.PPM : on.foot;
          return { x: on.x / W, y: (floor - w.y * SETS.PPM) / H, zoom: H / (w.H * SETS.PPM), squash: 1, yaw: 0, tilt: w.tilt };
        }
        var zoom = H / (w.H * 1.34 * SETS.PPM);
        return { x: on.x / W, y: (on.foot - (above ? 0.29 : 0.21) * H / zoom - (w.y - 1.1) * SETS.PPM * 0.6) / H, zoom: zoom, squash: 1, yaw: 0, tilt: w.tilt };
      }
      if (!staged) return { x: 0.5, y: 0.5, zoom: 1, squash: 1, yaw: 0, tilt: 24 };
      var v = staged.camera(t), much = hero ? clamp(v.tall, 0.42, 0.68) : v.tall, seat = TALL ? 0.44 : SEAT, // a figure is neither lost nor cut, and stands over the line
         zoom = much * 0.92 * H / mainTall, // room for the large word over the main one
         squash = clamp(1 - (v.tilt - 30) / 100, 0.45, 1);
      var fx = MIDDLE + v.to[0] * mainTall, fy = GROUND - v.to[1] * mainTall;
      if (hero) { // the camera goes after the figure as it walks
        var at = hero.it.fig.follow(t), ppm = hero.it.ppm;
        fx += (at[0] + apartBy / 2) * ppm;
        fy += at[1] * ppm * 0.12;
        seat -= 0.08;
      }
      if (above) seat += 0.08; // the line over it needs the drawing a little lower
      var c = { x: (fx - (v.sx - 0.5) * W / zoom) / W, y: (fy - (seat + v.dy - 0.5) * H / (zoom * squash)) / H, zoom: zoom, squash: squash, yaw: v.yaw, tilt: v.tilt };
      if (portal && t > portal['in']) { // towards the window it goes through
        var e = ease.inOut((t - portal['in']) / (scene.duration - portal['in'])), p = portal.pane;
        c.x += ((p.x + p.w / 2) / W - c.x) * e;
        c.y += ((p.y + p.h / 2) / H - c.y) * e;
        c.zoom *= 1 + 0.6 * e;
      }
      return c;
    }
    // cutCast cuts what stands in front out of the large words: the figure, or the main piece when there is none.
    function cutCast() {
      var cast = items.filter(function (it) { return it.fig; });
      if (!cast.length) cast = items.filter(function (it) { return it.role === 'main'; });
      if (!cast.length) return;
      if (!masked) {
        var id = 'behind' + scene.index, mask = el('mask', { id: id, maskUnits: 'userSpaceOnUse', x: 0, y: 0, width: W, height: H }, svg.querySelector('defs'));
        el('rect', { x: 0, y: 0, width: W, height: H, fill: '#fff' }, mask);
        masked = cast.map(function (it, k) {
          it.g.id = it.g.id || id + '-' + k;
          var turned = el('g', {}, mask), copy = el('use', { href: '#' + it.g.id }, turned);
          copy.style.filter = 'brightness(0)';
          return { it: it, turned: turned };
        });
        bigs.setAttribute('mask', 'url(#' + id + ')');
      }
      var back = svg.getScreenCTM().inverse();
      masked.forEach(function (m) {
        var to = back.multiply(m.it.g.parentNode.getScreenCTM());
        m.turned.setAttribute('transform', 'matrix(' + [to.a, to.b, to.c, to.d, to.e, to.f].map(function (v) { return v.toFixed(5); }).join(' ') + ')');
      });
    }

    // seen is where a point of the drawing falls on the frame with the camera c.
    function seen(q, c) { return [W / 2 + (q[0] - c.x * W) * c.zoom, H / 2 + (q[1] - c.y * H) * c.zoom * c.squash]; }

    if (Looks.given) {
      if (scene.index === 0) join = { kind: 'window', 'in': scene.duration - 1.3 };
      if (scene.index === 1) join = { kind: 'thread', 'in': scene.duration - 1.2 };
      if (scene.index === 2) verbs.wave({ id: 'string', from: [0.04, 0.66], to: [0.96, 0.66], 'in': 0, there: true, height: 0.06, pluck: scene.lines[0].words[0].start });
    }

    // draw draws the scene at t; scale is how large it is on the screen (less than 1 while it is seen through a window).
    // aim puts the drawing as the camera sees it.
    function aim(c) {
      cam.setAttribute('transform', 'translate(' + (W / 2) + ' ' + (H / 2) + ') scale(' + c.zoom.toFixed(5) + ' ' + (c.zoom * c.squash).toFixed(5) + ') translate(' + (-c.x * W).toFixed(3) + ' ' + (-c.y * H).toFixed(3) + ')');
    }

    function draw(t, scale) {
      use(scene.light);
      var c = cameraAt(t), z = c.zoom, k = z * scale;
      falling.forEach(function (d) {
        var y = (d.y + d.v * t) % (H + 40) - 20;
        if (d.rain) d.node.setAttribute('d', 'M ' + (d.x - y * 0.18).toFixed(1) + ' ' + y.toFixed(1) + ' l -5 26');
        else {
          d.node.setAttribute('cx', (d.x - 100 + Math.sin(t + d.sway) * 18).toFixed(1));
          d.node.setAttribute('cy', y.toFixed(1));
        }
      });
      if (layout && scene.light === 'rain' && layout.spec.back !== 'wall' && layout.spec.back !== 'curtain' && layout.spec.ground !== 'table') { // mirrored about the floor under what is looked at
        var floor = H / 2 + (GROUND - c.y * H) * z * c.squash;
        mirror.setAttribute('href', '#cam' + scene.index);
        mirror.setAttribute('transform', 'translate(0 ' + (2 * floor).toFixed(1) + ') scale(1 -1)');
      }
      aim(c);
      // one weight of line, whatever the camera does
      cam.setAttribute('stroke-width', (LINE * clamp(k, 0.5, 1) / k).toFixed(4));
      items.forEach(function (it) { if (it.draw) it.draw(t + it.lead); place(it, t + it.lead); });
      lineWords.forEach(function (w) { w.draw(t); });
      lead.style.opacity = 1;
      pending.forEach(function (p) { p.big.forEach(function (b) { b.draw(t); b.fit(); }); });
      if (behindBig) cutCast();
      var away = 0;

      if (stretch) {
        var p = ease.inOut((t - stretch['in']) / (scene.duration - stretch['in']));
        // what leaves does not go before what comes is there
        away = ease.inOut((t - stretch['in']) / (scene.duration - stretch['in']) * 1.35 - 0.35);
        var from = clockHand.ends(t).map(function (q) { return seen(q, c); });
        var end = function (i) { return (from[i][0] + (stretch.to[i][0] - from[i][0]) * p).toFixed(2) + ' ' + (from[i][1] + (stretch.to[i][1] - from[i][1]) * p).toFixed(2); };
        var on = t >= stretch['in'];
        stretch.line.setAttribute('d', 'M ' + end(0) + ' L ' + end(1));
        stretch.line.style.visibility = on ? 'visible' : 'hidden';
        clockHand.long.style.opacity = on ? 0 : 1;
        cam.style.opacity = lead.style.opacity = on ? 1 - away : 1;
      }
      // the small words leave when the scene goes into the next one
      return c;
    }

    // headOf adds to sum where the head of who stands before a large word is at t: the figure, or the top of the main piece when there is none.
    function headOf(self, t, from, sum) {
      var found = null;
      items.forEach(function (it) {
        if (!it.fig) return;
        var s = onSheet(it, it.fig.at(t), FIGURE_POINTS[0]), m = it.g.getScreenCTM();
        var p = { x: m.a * s[0] + m.c * s[1] + m.e - from.left, y: m.b * s[0] + m.d * s[1] + m.f - from.top };
        if (!found || p.y < found.y) found = p; // of two, the taller
      });
      if (!found) {
        var main = self.pieces(t).filter(function (x) { return x.role === 'main'; })[0];
        if (main) found = { x: (main.box[0] + main.box[2]) / 2, y: main.box[1] + 0.025 * H };
      }
      if (!found) return;
      sum.x += found.x;
      sum.y += found.y;
      sum.n++;
    }

    // readable moves a large word that stands behind the figure aside where the figure would hide one of its letters.
    function readable(self, big) {
      // in a vertical picture the word is as large as the head lets it: all the time it is there is looked at
      var from = Math.min(big.start + 0.3, scene.duration - 0.1), to = Math.max(from, Math.min(scene.duration - 0.1, TALL ? scene.duration : big.until)), moments = TALL ? 13 : 7;
      var seen = Looks.mask(W, H, moments), box = null, head = { x: 0, y: 0, n: 0 };
      for (var k = 0; k < moments; k++) {
        self.draw(from + (to - from) * k / (moments - 1), 1);
        if (!TALL && !box) { big.fit(); box = big.onScreen(); }
        var cast = items.filter(function (it) { return it.fig; });
        if (!cast.length) cast = items.filter(function (it) { return it.role === 'main'; });
        var at = stage.getBoundingClientRect(), hit = {};
        if (TALL) headOf(self, from + (to - from) * k / (moments - 1), at, head);
        cast.forEach(function (it) {
          Array.prototype.forEach.call(it.g.querySelectorAll('path,circle,rect,ellipse,line,polyline,polygon'), function (shape) {
            var r = shape.getBoundingClientRect(), to = shape.getScreenCTM();
            if (!to || r.width + r.height === 0) return;
            var back = to.inverse(), filled = getComputedStyle(shape).fill !== 'none';
            for (var y = Math.floor((r.top - at.top) / Looks.CELL); y <= (r.bottom - at.top) / Looks.CELL; y++) {
              for (var x = Math.floor((r.left - at.left) / Looks.CELL); x <= (r.right - at.left) / Looks.CELL; x++) {
                var q = new DOMPoint(at.left + (x + 0.5) * Looks.CELL, at.top + (y + 0.5) * Looks.CELL).matrixTransform(back);
                // in a vertical picture a figure of lines alone is solid too: its head over a letter hides it as much
                if ((TALL || filled) && shape.isPointInFill(q) || shape.isPointInStroke(q)) hit[x + ' ' + y] = true;
              }
            }
          });
        });
        seen.add(function (x, y) { return hit[x + ' ' + y]; });
      }
      if (TALL) {
        var top = Looks.SAFE.top * H + 4;
        // under the line, when it is above (the line itself is written after)
        if (above) pending.forEach(function (p) { top = Math.max(top, Looks.upright(p.line, type, wordWidth, W, H, true, SKIN.boxed ? 24 : 8).box[3] + 16); });
        big.spot = Looks.over(big.ink, head.n ? { x: head.x / head.n, y: head.y / head.n } : { x: W / 2, y: 0.3 * H }, top, seen);
      } else if (box) big.spot = Looks.aside(big.spot, box[2] - box[0], box[3] - box[1], big.letters(), [0.25, 0.8], seen, W);
    }

    var visible = false;

    function show(on) {
      visible = on;
      holder.style.display = screen.style.display = lead.style.display = on ? '' : 'none';
      if (stretch) stretch.line.style.display = on ? '' : 'none';
    }

    return {
      verbs: verbs, names: function () { return planned.map(function (p) { return p.name; }); }, done: function (previous, next) { var made = arrange(previous, next); later.forEach(function (f) { f(); }); return made; }, words: function () { return words; }, camera: cameraAt, lines: function () { return lines; },
      // letters is where the words of its line are now, on the frame
      letters: function () {
        var from = stage.getBoundingClientRect();
        return lineWords.filter(function (w) { return Number(w.node.getAttribute('opacity')) > 0.2; }).map(function (w) {
          var r = w.node.getElementsByTagName('text')[0].getBoundingClientRect();
          return [r.left - from.left, r.top - from.top, r.right - from.left, r.bottom - from.top];
        });
      },
      // covering is what is painted over the figure at t
      covering: function (t) { return covering(t).map(function (it) { return it.name; }); },
      // boxes is what the drawing of the scene takes as it is now; big words are part of it unless bare.
      boxes: function (bare) {
        var out = boxesOf(cam, [], false);
        if (bare) out = boxesOf(cam, [], true);
        else boxesOf(lead, out, false);
        if (stretch && stretch.line.style.visibility === 'visible') boxesOf(stretch.line, out, true);
        return out;
      },
      // pieces is the shapes that are there at t, with the box each takes.
      pieces: function (t) {
        var from = stage.getBoundingClientRect();
        return items.filter(function (it) { return it.role && t >= it.begins + it.lead * -1 - 1e-6; }).map(function (it) {
          var r = it.g.getBoundingClientRect();
          return { name: it.name, role: it.role, front: it.depth > 0.1, box: [r.left - from.left, r.top - from.top, r.right - from.left, r.bottom - from.top] };
        });
      },
      // heights is how tall each piece of the scene stands, in metres of its set: its own or, when the set has it already, the set's
      heights: function () {
        var out = {};
        planned.forEach(function (p) {
          if (p.name === 'figure') {
            out.figure = p.it.g.getBBox().height / SETS.PPM;
            return;
          }
          var own = setThings.filter(function (x) { return x.f.lit && x.f.p === p.name; })[0];
          out[p.name] = p.metres || own && own.metres || 0;
        });
        return out;
      },
      // bigs is the boxes of the large words that are seen now.
      // holes is where a large word is seen now, and how much it is seen.
      holes: function () {
        var out = [], from = stage.getBoundingClientRect();
        if (!visible) return out;
        pending.forEach(function (p) {
          p.big.forEach(function (b) {
            if (b.behind) return;
            var k = b.seen();
            if (k < 0.05) return;
            var r = b.node.getBoundingClientRect();
            out.push({ x: r.left - from.left - 12, y: r.top - from.top, width: r.width + 24, height: r.height, k: k });
          });
        });
        return out;
      },
      bigs: function (t) {
        var out = [];
        pending.forEach(function (p) { p.big.forEach(function (b) { var box = b.onScreen(); if (box) out.push(box); }); });
        return out;
      },
      // ready draws ahead what the scene would begin without, then finds room for its lines.
      ready: function (first) {
        use(scene.light);
        pending.forEach(function (p) {
          if (!Looks.letter || Looks.bare) return;
          var turn = portal || join || stretch;
          var leaves = Looks.stays(p.line, turn ? turn['in'] : null, scene.duration);
          var start = Math.max(0, p.line.words[0].start - 0.03), end = leaves + 0.25;
          if (TALL) {
            var up = Looks.upright(p.line, type, wordWidth, W, H, above, SKIN.boxed ? 24 : 8);
            up.leaves = leaves;
            writeLine(p, up);
            lines.push({ text: p.line.words.map(function (w) { return w.text; }).join(' '), box: up.box, cleared: false, from: start, to: end });
            return;
          }
          var size = { small: 32, large: 52 }[type.size] || 40, least = { small: 26, large: 40 }[type.size] || 32;
          var wide = function (s) { return wordWidth(p.line.words.map(function (w) { return w.text; }).join(' '), s); };
          while (size > least && wide(size) > 0.9 * W) size -= 2;
          while (size > 22 && Looks.rowsOf(p.line.words, size, 0.9 * W, wordWidth) > 2) size -= 2;
          var tall = Looks.rowsOf(p.line.words, size, 0.9 * W, wordWidth) * size * 1.25, cy = (above ? 0.11 : 0.89) * H;
          var spot = { cx: W / 2, cy: cy, size: size, max: 0.9 * W, cleared: false, box: [0.05 * W, cy - tall / 2, 0.95 * W, cy + tall / 2] };
          spot.leaves = leaves;
          writeLine(p, spot);
          var l = { text: p.line.words.map(function (w) { return w.text; }).join(' '), box: spot.box, cleared: spot.cleared, from: start, to: end };
          lines.push(l);
        });
      },
      // paperAt is how much of the paper under its line is seen
      paperAt: function (v) { veil.setAttribute('opacity', v.toFixed(3)); },
      draw: draw, show: show, paint: function () { return use(scene.light); }, all: function () { return items; }, shown: function () { return visible; }, duration: scene.duration,
      portal: function () { return portal; }, join: function () { return join; },
      // string is where the given string is on the screen when its scene begins
      string: function () {
        var it = byId.string, c = cameraAt(0);
        if (!it || !it.a) return [[0.04 * W, 0.66 * H], [0.96 * W, 0.66 * H]];
        return [it.a, it.b].map(function (q) { return seen(q, c); });
      },
      fade: function (v) { holder.style.opacity = lead.style.opacity = v; },
      // room finds where each large word of a scene in a set goes, looking at what it shows all the while the word is there; one that fits nowhere
      // is left to the small line
      room: function () {
        if (!scene.set) return;
        var self = this;
        pending.forEach(function (p) {
          Array.from(p.big.values()).forEach(function (big) {
            if (behindBig) {
              self.draw(clamp(big.start + 0.4, 0, scene.duration - 0.05), 1);
              var cast = self.pieces(scene.duration).filter(function (x) { return x.name === 'figure'; })[0] || self.pieces(scene.duration).filter(function (x) { return x.role === 'main'; })[0];
              if (!TALL) big.spot = cast ? { x: clamp((cast.box[0] + cast.box[2]) / 2, 0.3 * W, 0.7 * W), y: clamp(cast.box[1] + 0.02 * (cast.box[3] - cast.box[1]), 0.24 * H, 0.55 * H), s: 1 } : { x: W / 2, y: 0.3 * H, s: 1 };
              readable(self, big);
              return;
            }
            var taken = [], size = big.measure();
            var from = Math.min(big.start + 0.3, scene.duration - 0.1), to = Math.max(from, Math.min(scene.duration - 0.1, big.until));
            for (var k = 0; k <= 6; k++) {
              var t = from + (to - from) * k / 6;
              self.draw(t, 1);
              self.pieces(t).forEach(function (piece) { taken.push(piece.box); });
            }
            big.spot = Looks.bigSpot(size[0], size[1], taken, W, H, above ? 0.3 : BIG);
            if (big.spot) return;
            big.drop();
            p.big['delete'](big.word);
            if (!p.big.size) {
              var o = {};
              for (var key in p.o) if (key !== 'big') o[key] = p.o[key];
              p.o = o;
            }
          });
        });
      },
      // words over what comes, going with their scene
      leave: function (v) { lead.style.opacity = v; },
      stretch: function () { return stretch; },
      // inside places the scene in a window of the screen ({x, y, scale}), or in the whole frame with none.
      inside: function (r, opacity, through) {
        [holder, lead].forEach(function (g) {
          if (!r) {
            g.removeAttribute('transform');
            g.removeAttribute('clip-path');
            g.style.opacity = 1;
            return;
          }
          g.setAttribute('transform', 'translate(' + r.x.toFixed(3) + ' ' + r.y.toFixed(3) + ') scale(' + r.scale.toFixed(6) + ')');
          g.setAttribute('clip-path', through ? 'url(#window)' : 'url(#pane)');
          g.style.opacity = opacity;
        });
        paper.setAttribute('opacity', r ? 1 : 0);
        if (r) world.appendChild(holder); // over the scene it is seen from
      }
    };
  }

  var frameClip = el('clipPath', { id: 'window' }, svg.querySelector('defs'));
  var opening = el('rect', { x: 0, y: 0, width: 0, height: 0 }, frameClip);
  var edge = el('rect', { fill: 'none', stroke: COLOURS.ink, 'stroke-width': LINE }, svg);
  var thread = el('path', { fill: 'none', stroke: COLOURS.accent, 'stroke-width': LINE, 'stroke-linecap': 'round' }, svg);

  svg.appendChild(ahead); // over the window and the thread too

  // nothing of the drawing crosses a large word: a hole is cut in the lines behind it
  var cuts = el('mask', { id: 'words', maskUnits: 'userSpaceOnUse', x: 0, y: 0, width: W, height: H }, svg.querySelector('defs'));
  function cut() {
    while (cuts.firstChild) cuts.removeChild(cuts.firstChild);
    var holes = [];
    // a word with an edge and a shadow of its own reads over the lines: a hole would show the paper through what is painted behind the drawing
    if (!SKIN.big) built.forEach(function (one) { holes = holes.concat(one.holes()); });
    // the mask only while there is a hole: through it, the edge of a line differed with the frame drawn before
    [world, edge, thread].forEach(function (g) { if (holes.length) g.setAttribute('mask', 'url(#words)'); else g.removeAttribute('mask'); });
    el('rect', { x: 0, y: 0, width: W, height: H, fill: '#fff' }, cuts);
    holes.forEach(function (h) { el('rect', { x: h.x, y: h.y, width: h.width, height: h.height, rx: 8, fill: '#000', 'fill-opacity': Math.min(1, h.k * 1.5) }, cuts); });
  }

  // given joins one scene to the next in the same way whatever is in them: a window opens on the next one, or a thread goes to its string.
  function given(i, t) {
    edge.style.display = thread.style.display = 'none';
    var one = built[i], join = one.join(), next = built[i + 1];
    if (!join || !next || t <= join['in'] || (join.kind !== 'window' && join.kind !== 'thread')) return;
    var p = ease.inOut((t - join['in']) / (one.duration - join['in']));
    next.show(true);
    next.draw(Math.max(0, t - one.duration), 1);
    if (join.kind === 'window') {
      one.leave(1 - p);
      var w = W * p, h = H * p;
      var at = { x: (W - w) / 2, y: (H - h) / 2, width: w, height: h };
      for (var key in at) edge.setAttribute(key, at[key]);
      var whole = { x: 0, y: 0, width: W, height: H }; // the clip is in the units of the scene it holds
      for (var side in whole) opening.setAttribute(side, whole[side]);
      next.inside({ x: at.x, y: at.y, scale: p }, 1, 'window');
      edge.style.display = p < 0.98 ? '' : 'none';
      return;
    }
    one.fade(1 - p);
    next.inside(null);
    next.fade(p);
    var from = [[W / 2, H / 2], [W / 2, H * 0.22]], to = next.string();
    var end = function (k) { return (from[k][0] + (to[k][0] - from[k][0]) * p).toFixed(2) + ' ' + (from[k][1] + (to[k][1] - from[k][1]) * p).toFixed(2); };
    thread.setAttribute('d', 'M ' + end(0) + ' L ' + end(1));
    thread.style.display = '';
  }

  function paint(i, t) {
    built[i].draw(t, 1);
  }

  return {
    figure: function (i, t) {
      this.draw(i, t);
      var one = built[i], out = [], from = stage.getBoundingClientRect();
      one.all().forEach(function (it) {
        if (out.length || !it.fig) return;
        var pose = it.fig.at(t), m = it.g.getScreenCTM();
        FIGURE_POINTS.forEach(function (p) {
          var s = onSheet(it, pose, p);
          out.push([m.a * s[0] + m.c * s[1] + m.e - from.left, m.b * s[0] + m.d * s[1] + m.f - from.top]);
        });
      });
      return out;
    },
    covering: function (i, t) {
      this.draw(i, t);
      return built[i].covering(t);
    },
    letters: function (i, t) {
      this.draw(i, t);
      return built[i].letters();
    },
    pieces: function (i, t) {
      this.draw(i, t);
      var one = built[i];
      return { width: W, height: H, pieces: one.pieces(t), captions: one.lines().filter(function (l) { return t >= l.from && t <= l.to; }).map(function (l) { return l.box; }) };
    },
    prepare: function () {
      built.forEach(function (one, k) {
        built.forEach(function (other, n) { other.show(n === k); other.inside(null); });
        one.room();
        one.ready(k === 0);
      });
    },
    heights: function (i) { return built[i].heights(); },
    ink: function (i, t) {
      this.draw(i, t);
      var boxes = built[i].boxes(true);
      var next = built[i + 1];
      if (next && next.shown()) next.boxes(true).forEach(function (b) { boxes.push(b); });
      return Looks.coverage(boxes, W, H);
    },
    overlap: function (i, t) {
      this.draw(i, t);
      var n = 0, boxes = built[i].boxes(false);
      built[i].lines().forEach(function (l) {
        if (l.cleared || t < l.from || t > l.to - 0.15) return;
        boxes.forEach(function (b) { if (b[0] < l.box[2] && b[2] > l.box[0] && b[1] < l.box[3] && b[3] > l.box[1]) n++; });
      });
      return n;
    },
    bigs: function (i, t) { this.draw(i, t); return { width: W, height: H, boxes: built[i].bigs(t) }; },
    scene: function (scene, random) {
      var one = makeScene(scene, random);
      built.push(one);
      return one;
    },
    draw: function (i, t) {
      var pen = built[i].paint();
      page.setAttribute('fill', pen.paper);
      built.forEach(function (one, k) { one.show(k === i); one.inside(null); one.paperAt(1); });
      var c = built[i].draw(t, 1);
      var z = Math.pow(c.zoom, 0.3);
      sheet.setAttribute('transform', 'translate(' + (W / 2) + ' ' + (H / 2) + ') scale(' + z.toFixed(4) + ') translate(' + (-W / 2 - (c.x - 0.5) * 80) + ' ' + (-H / 2 - (c.y - 0.5) * 80) + ')');
      var portal = built[i].portal(), stretch = built[i].stretch(), next = built[i + 1];
      var join = built[i].join();
      // while the hand stretches, what comes next is already there underneath
      if (stretch && next && t > stretch['in']) {
        var into = Looks.ease.inOut((t - stretch['in']) / (built[i].duration - stretch['in']));
        built[i].paperAt(1 - into);
        next.paperAt(into);
        next.show(true);
        next.draw(Math.max(0, t - built[i].duration), 1); // as it will be when it begins
      }
      given(i, t);
      if (portal && next && t > portal['in']) {
        // the next scene grows out of the window until it is the frame
        var p = portal.pane, e = Looks.ease.inOut((t - portal['in']) / (built[i].duration - portal['in']));
        var from = { w: p.w * c.zoom, x: W / 2 + (p.x + p.w / 2 - c.x * W) * c.zoom, y: H / 2 + (p.y + p.h / 2 - c.y * H) * c.zoom };
        var w = from.w + (W - from.w) * e, at = { x: from.x + (W / 2 - from.x) * e - w / 2, y: from.y + (H / 2 - from.y) * e - w * H / W / 2, width: w, height: w * H / W };
        next.show(true);
        next.inside({ x: at.x, y: at.y, scale: w / W }, Looks.ease.inOut((t - portal['in']) / ((built[i].duration - portal['in']) * 0.45)));
        next.draw(Math.max(0, t - built[i].duration), w / W);
        for (var key in at) edge.setAttribute(key, at[key]);
        edge.style.display = e < 0.98 ? '' : 'none';
        built[i].leave(1 - e);
      }
      cut();
    }
  };
});
