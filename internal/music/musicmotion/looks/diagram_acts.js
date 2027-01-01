// How the diagram shows what acted (acts.js) says of a piece: the whole of it moves (carry), its own gesture gives way to the act (gesture) and the
// parts it needs and the drawing does not have (the shutters of a window, the halves of a heart, the leaf of a door) are drawn when asked (paint).
Looks.diagramActs = function (k) {
  var PI = Math.PI, sin = Math.sin, cos = Math.cos, clamp = Looks.clamp;
  var seg = function (a, b, c, d) { return ['M', a, b, 'L', c, d]; };

  // mapped writes the strokes again with every point moved by f
  function mapped(cmds, f) {
    var out = [], x = null;
    cmds.forEach(function (c) {
      if (typeof c === 'string') { out.push(c); return; }
      if (x === null) { x = c; return; }
      var q = f(x, c);
      out.push(q[0], q[1]);
      x = null;
    });
    return out;
  }

  // gesture is what the piece does on its own, with what the act takes away from it or puts in its place
  function gesture(a, own) {
    var g = { dx: 0, dy: 0, rot: 0, sx: 1, sy: 1, lines: [] };
    for (var key in own || {}) g[key] = own[key];
    var lines = g.lines || [];
    if (a.across !== null || a.piece !== 'heart' && a.drive) { g.dx = 0; } // it does not also roll about on its own
    if (a.act === 'stops' && a.hands === null && a.drive < 0.005) { g.dx = 0; g.dy = 0; lines = []; }
    if (a.act === 'falls' && a.u > 0) { g.dx = g.dy = g.rot = 0; g.sx = g.sy = 1; lines = []; }
    if (a.act === 'spins') { g.rot = 0; }
    if (a.act === 'breaks') { g.sx = g.sy = 1; }
    if (a.light !== null && a.light < 0.5) { g.sx = g.sy = 1; if (a.piece === 'candle') lines = []; }
    if (a.hands !== null) {
      var hand = function (turns, r) { return seg(0, 0, sin(turns * 2 * PI) * r, -cos(turns * 2 * PI) * r); };
      lines = [hand(a.hands, 32), hand(a.hands / 12 + 0.11, 21)];
    }
    if (a.open !== null && a.piece === 'door') lines = [];
    if (a.spin !== null) { // a glint that goes round: concentric circles that turn look still
      var at = function (r, turn) { return [sin(turn * 2 * PI) * r, -cos(turn * 2 * PI) * r]; };
      lines = [0, 0.5].map(function (half) {
        var p = at(19, a.spin + half), q = at(32, a.spin + half), m = at(36, a.spin + half + 0.07), n = at(36, a.spin + half + 0.14);
        return seg(p[0], p[1], q[0], q[1]).concat(['M', m[0], m[1], 'L', n[0], n[1]]);
      });
    }
    g.lines = lines;
    return g;
  }

  // paint gives how to change the parts of a made piece at a moment. made: {parts, x, y (where 0,0 of the shape falls), s, ink}; parts have cmds, back,
  // glow, line and lit.
  function paint(it, made, piece, act) {
    var parts = made.parts, own = {};
    var d = function (cmds) { return k.pathData(cmds, made.x, made.y, made.s); };
    var node = function (name, cmds, attrs) {
      var n = own[name];
      if (!n) {
        n = own[name] = k.el('path', { fill: 'none', stroke: made.ink, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }, it.g);
        for (var key in attrs || {}) n.setAttribute(key, attrs[key]);
      }
      n.setAttribute('d', cmds.length ? d(cmds) : '');
      return n;
    };
    var shown = function (p, yes) {
      [p.line.node, p.back, p.glow].forEach(function (n) { if (n) n.style.display = yes ? '' : 'none'; });
    };
    var reshape = function (p, cmds) {
      var path = d(cmds);
      [p.line.node, p.back, p.glow].forEach(function (n) { if (n) n.setAttribute('d', path); });
    };
    return function (a, beat) {
      if (a.light !== null) {
        var on = a.light > 0.5;
        parts.forEach(function (p, i) {
          if (!p.lit) return;
          if (!p.glow) {
            p.glow = k.el('path', { d: d(p.cmds), fill: k.colours.accent, stroke: 'none' });
            it.g.insertBefore(p.glow, p.line.node);
          }
          p.glow.setAttribute('opacity', (a.light * (0.7 + 0.3 * beat)).toFixed(3));
          if (piece === 'candle') shown(p, on); // the flame is not there when it is out
          var xs = [], ys = [];
          mapped(p.cmds, function (x, y) { xs.push(x); ys.push(y); return [x, y]; });
          var cx = (Math.min.apply(null, xs) + Math.max.apply(null, xs)) / 2, cy = (Math.min.apply(null, ys) + Math.max.apply(null, ys)) / 2;
          var r = Math.max(Math.max.apply(null, xs) - cx, Math.max.apply(null, ys) - cy) + 6, rays = [];
          if (on) for (var n = 0; n < 8; n++) {
            var turn = (n + 0.5) * PI / 4, far = r + 9 + 5 * beat;
            rays = rays.concat(seg(cx + cos(turn) * r, cy + sin(turn) * r, cx + cos(turn) * far, cy + sin(turn) * far));
          }
          node('rays' + i, rays, { stroke: k.colours.accent });
        });
      }
      if (a.open !== null) {
        var open = a.open;
        if (piece === 'door') { // the leaf turns on its left edge
          shown(parts[1], false);
          shown(parts[2], false);
          var right = -19 + 38 * (1 - 0.72 * open), drop = 9 * open;
          node('doorway', ['M', -19, -43, 'L', 19, -43, 'L', 19, 48, 'L', -19, 48, 'Z'], { fill: k.colours.ink, opacity: 0.85 });
          node('leaf', ['M', -19, -43, 'L', right, -43 - drop, 'L', right, 48 + drop * 0.4, 'L', -19, 48, 'Z'], { fill: k.colours.paper });
          node('knob', k.circle(-19 + (right + 19) * 0.82, 4, 3), { fill: k.colours.accent });
        }
        if (piece === 'window') { // a shutter on each side: over the panes when closed, folded out when open
          var swing = 2.75 * open, reach = 32 * cos(swing), lift = 7 * sin(swing);
          [-1, 1].forEach(function (side) {
            var hinge = 32 * side, edge = hinge - side * reach, slats = [];
            node('shutter' + side, ['M', hinge, -42, 'L', edge, -42 - lift, 'L', edge, 38 + lift, 'L', hinge, 38, 'Z'], { fill: k.colours.paper });
            [-26, -12, 2, 16, 28].forEach(function (y) { slats = slats.concat(seg(hinge - side * reach * 0.14, y, hinge - side * reach * 0.86, y)); });
            node('slats' + side, slats);
          });
        }
        if (piece === 'book') {
          var wide = 0.16 + 0.84 * open;
          parts.forEach(function (p) { reshape(p, mapped(p.cmds, function (x, y) { return [x * wide, y - (1 - open) * Math.abs(x) * 0.12]; })); });
        }
        if (piece === 'umbrella') { // the cloth gathers along the stick
          var across = 0.14 + 0.86 * open, along = 1 + 0.85 * (1 - open);
          reshape(parts[0], mapped(parts[0].cmds, function (x, y) { return [x * across, -48 + (y + 48) * along]; }));
        }
      }
      if (a.act === 'breaks') { // two halves torn along the same line, falling apart
        var broken = a.broken;
        parts.forEach(function (p) { shown(p, broken <= 0); });
        [-1, 1].forEach(function (side) {
          var cmds = [];
          if (broken > 0) {
            cmds = ['M', 0, 42, 'C', side * 66, 4, side * 52, -42, side * 22, -40, 'C', side * 8, -39, 0, -30, 0, -22,
              'L', -9, -6, 'L', 8, 9, 'L', -7, 24, 'L', 0, 42, 'Z'];
            var turn = side * 0.34 * broken;
            cmds = mapped(cmds, function (x, y) {
              var u = x, v = y - 42;
              return [u * cos(turn) - v * sin(turn) + side * 10 * broken, 42 + u * sin(turn) + v * cos(turn)];
            });
          }
          node('half' + side, cmds, { fill: k.colours.paper });
        });
      }
    };
  }

  // carry is where the act takes the whole piece: how far from its place, how much larger and how far it has fallen. made has its width and height in
  // the drawing (wide, tall), the side away from the figure (dir), how far is out of the frame (far) and where it goes across (from, by).
  function carry(a, at) {
    var face = cos(a.turn * 2 * PI);
    if (Math.abs(face) < 0.04) face = 0.04;
    return {
      shown: a.shown && a.k > 0.001,
      x: a.x * at.wide + at.dir * (a.out * at.far + a.drive * 1.6 * at.wide) + (a.across === null ? 0 : at.from + at.by * a.across),
      y: -a.y * at.tall - (a.k - 1) * at.tall / 2 + (at.up || 0) * Math.min(1, a.lean / 90), // it grows from the floor up
      wide: a.k * face, high: a.k,
      lean: at.dir * a.lean, pivot: [at.dir * at.wide / 2, at.tall / 2]
    };
  }

  return { gesture: gesture, paint: paint, carry: carry };
};
