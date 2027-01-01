// The solid pieces of the miniature: the things the words of songs ask for most. Each stands on the table at 0,0,0 and faces +z, in any size: the kit
// gives it its size by what it is in the scene. None is wider than twice its height, so that the main one is tall however it is shaped.
Looks.pieces = function (t) {
  var matte = t.matte, mesh = t.mesh, block = t.block, disc = t.disc, slab = t.slab, C = t.colours;
  var glow = function (colour) { return matte(colour, { emissive: 0x6a4a18 }); };
  var glass = function (colour) { return matte(colour || 0xbfe0ea, { transparent: true, opacity: 0.55 }); };
  var ball = function (r, m, g, x, y, z, sx, sy, sz) {
    var o = mesh(new THREE.SphereGeometry(r, 28, 18), m, g, x, y, z);
    if (sx) o.scale.set(sx, sy, sz);
    return o;
  };
  var cone = function (r, h, m, g, x, y, z, sides) { return mesh(new THREE.ConeGeometry(r, h, sides || 32), m, g, x, y, z); };
  var can = function (top, bottom, h, m, g, x, y, z) { return mesh(new THREE.CylinderGeometry(top, bottom, h, 40), m, g, x, y, z); };
  var ring = function (r, tube, m, g, x, y, z, arc) { return mesh(new THREE.TorusGeometry(r, tube, 12, 48, arc || Math.PI * 2), m, g, x, y, z); };
  var rod = function (m, g, a, b, r) {
    var from = new THREE.Vector3(a[0], a[1], a[2] || 0), to = new THREE.Vector3(b[0], b[1], b[2] || 0), d = to.clone().sub(from);
    var o = mesh(new THREE.CylinderGeometry(r, r, d.length(), 14), m, g);
    o.position.copy(from.addScaledVector(d, 0.5));
    o.quaternion.setFromUnitVectors(new THREE.Vector3(0, 1, 0), d.normalize());
    return o;
  };
  var shape = function (points) {
    var s = new THREE.Shape();
    points.forEach(function (p, i) { s[i ? 'lineTo' : 'moveTo'](p[0], p[1]); });
    return s;
  };
  var flat = function (s, deep, m, g, z) {
    var o = slab(s, deep, m, g);
    o.position.z = (z || 0) - deep / 2;
    return o;
  };
  var part = function (o, name) { o.userData.part = name; return o; };
  var stand = function (g, w) { part(disc(w || 0.45, 0.1, matte(C.wood), g, 0, 0.05, 0), 'post'); };
  var post = function (g, h) { stand(g); part(block(0.08, h, 0.08, matte(C.wood), g, 0, h / 2, 0), 'post'); };
  var bloom = function (g, x, y, z, r, colour, heart) {
    for (var i = 0; i < 6; i++) {
      var a = i * Math.PI / 3;
      ball(r * 0.55, matte(colour), g, x + Math.cos(a) * r * 0.7, y + Math.sin(a) * r * 0.7, z, 1, 1, 0.45);
    }
    ball(r * 0.42, matte(heart), g, x, y, z + r * 0.22);
  };
  var leaves = function (g, y) {
    ball(0.24, matte(C.sage), g, -0.24, y, 0, 1.35, 0.5, 0.35).rotation.z = -0.5;
    ball(0.24, matte(C.sage), g, 0.24, y + 0.22, 0, 1.35, 0.5, 0.35).rotation.z = 0.5;
  };
  var puffs = function (g, colour, y) {
    var m = matte(colour);
    ball(0.55, m, g, -0.62, y, 0);
    ball(0.8, m, g, 0.05, y + 0.22, 0);
    ball(0.6, m, g, 0.72, y + 0.02, 0);
    ball(0.45, m, g, 0.05, y - 0.22, 0.2, 2.2, 0.8, 0.9);
  };
  var water = function (g, w) {
    var sea = matte(0x4f86a8);
    disc(w, 0.16, sea, g, 0, 0.08, 0).scale.z = 0.55;
  };
  var drop = function (g, x, y, z, r) {
    [ball(r, matte(0x6fa8c8), g, x, y, z), cone(r * 0.94, r * 1.8, matte(0x6fa8c8), g, x, y + r * 1.15, z)].forEach(function (o) { part(o, 'drop').userData.centre = y; });
  };
  var flame = function (g, x, y, r, colour, z) {
    var s = new THREE.Shape();
    s.moveTo(x, y);
    s.bezierCurveTo(x - r * 1.3, y, x - r * 0.9, y + r * 1.4, x - r * 0.1, y + r * 2.6);
    s.bezierCurveTo(x, y + r * 1.7, x + r * 0.5, y + r * 1.8, x + r * 0.55, y + r * 2.1);
    s.bezierCurveTo(x + r * 1.3, y + r * 1.0, x + r * 1.1, y, x, y);
    // turning about its foot
    var o = flat(s, 0.16, matte(colour, { emissive: colour }), g, z);
    o.geometry.translate(-x, -y, 0);
    o.position.x = x;
    o.position.y = y;
    part(o, 'flame');
  };

  return {
    flower: function (g, main) {
      stand(g);
      rod(matte(C.sage), g, [0, 0], [0, 1.4], 0.07);
      leaves(g, 0.6);
      bloom(g, 0, 1.75, 0.05, 0.62, main, C.mustard);
      return { height: 2.4 };
    },
    rose: function (g, main) {
      stand(g);
      rod(matte(C.sage), g, [0, 0], [0, 1.35], 0.07);
      leaves(g, 0.55);
      cone(0.3, 0.4, matte(C.sage), g, 0, 1.4, 0).rotation.x = Math.PI;
      var red = matte(main);
      ball(0.46, red, g, 0, 1.82, 0, 1, 0.95, 1);
      [[0.3, 2.02, 0.05], [0.19, 2.16, 0.6], [0.09, 2.26, 1.9]].forEach(function (p) {
        var o = ring(p[0], 0.075, red, g, 0, p[1], 0);
        o.rotation.x = -Math.PI / 2 + 0.28;
        o.rotation.z = p[2];
      });
      return { height: 2.35 };
    },
    cloud: function (g) {
      post(g, 0.9);
      puffs(g, 0xf6f1e8, 1.45);
      return { height: 2.5 };
    },
    rain: function (g) {
      puffs(g, 0xaab3c4, 2.0);
      [[-0.75, 0.75], [-0.25, 0.25], [0.25, 0.8], [0.75, 0.3]].forEach(function (p) {
        part(rod(matte(C.wood), g, [p[0], 0], [p[0], 1.45], 0.02), 'string');
        drop(g, p[0], p[1], 0.05, 0.14);
      });
      return { height: 3.0 };
    },
    mountain: function (g) {
      var peak = function (x, z, r, h, colour) {
        cone(r, h, matte(colour), g, x, h / 2, z, 7);
        cone(r * 0.36, h * 0.36, matte(0xf6f1e8), g, x, h * 0.82 + 0.005, z, 7);
      };
      peak(-0.75, -0.2, 1.0, 1.7, 0x6d7590);
      peak(0.35, 0.1, 1.25, 2.4, 0x55607f);
      var drift = part(new THREE.Group(), 'cloud');
      drift.position.set(0, 1.55, 0.95);
      [[-0.22, 0, 0.17], [0.02, 0.07, 0.24], [0.26, 0, 0.16]].forEach(function (p) { ball(p[2], matte(0xf6f1e8), drift, p[0], p[1], 0); });
      g.add(drift);
      return { height: 2.4 };
    },
    wave: function (g) {
      water(g, 1.35);
      [[C.indigo, 1.0, -0.15], [0x4f86a8, 0.72, 0.2]].forEach(function (w) {
        var s = new THREE.Shape(), k = w[1];
        s.moveTo(-1.3, 0.1);
        s.bezierCurveTo(-0.7, 0.25 * k, -0.5, 1.9 * k, 0.35, 1.9 * k);
        s.bezierCurveTo(1.05, 1.9 * k, 1.25, 1.2 * k, 0.9, 0.95 * k);
        s.bezierCurveTo(0.85, 1.4 * k, 0.25, 1.45 * k, 0.2, 0.95 * k);
        s.bezierCurveTo(0.2, 0.5 * k, 0.7, 0.3 * k, 1.3, 0.1);
        part(flat(s, 0.3, matte(w[0]), g, w[2]), 'crest');
      });
      [[0.95, 0.98], [1.08, 1.2], [0.8, 1.72], [0.3, 1.98], [-0.05, 1.86]].forEach(function (p) { ball(0.11, matte(0xf6f1e8), g, p[0], p[1], -0.1); });
      return { height: 2.05 };
    },
    island: function (g) {
      water(g, 1.6);
      ball(0.95, matte(0xe6c786), g, 0, 0.12, 0, 1.1, 0.42, 0.7);
      var trunk = matte(C.wood);
      rod(trunk, g, [-0.05, 0.4], [0.1, 1.2], 0.11);
      rod(trunk, g, [0.1, 1.2], [0.38, 1.9], 0.09);
      [-2.7, -1.9, -0.7, 0.05, 1.3].forEach(function (a) {
        var f = ball(0.42, matte(0x6f8f58), g, 0.38 + Math.cos(a) * 0.45, 1.92 + Math.sin(a) * 0.3, 0, 1.35, 0.28, 0.45);
        f.rotation.z = Math.cos(a) * Math.sin(a) > 0 ? 0.4 : -0.4;
        part(f, 'palm');
      });
      ball(0.13, trunk, g, 0.32, 1.76, 0.18);
      ball(0.13, trunk, g, 0.5, 1.78, 0.14);
      return { height: 2.25 };
    },
    lighthouse: function (g) {
      disc(0.85, 0.3, matte(0x8a8a92), g, 0, 0.15, 0);
      [C.cream, C.red, C.cream, C.red].forEach(function (c, i) { can(0.5 - i * 0.055, 0.56 - i * 0.055, 0.55, matte(c), g, 0, 0.57 + i * 0.55, 0); });
      disc(0.5, 0.1, matte(C.wood), g, 0, 2.55, 0);
      can(0.26, 0.26, 0.42, glow(0xffdf8a), g, 0, 2.8, 0);
      var beam = part(new THREE.Group(), 'beam');
      beam.position.y = 2.8;
      [-1, 1].forEach(function (s) { cone(0.22, 1.1, matte(0xffe9a8, { emissive: 0xffdf8a, transparent: true, opacity: 0.45 }), beam, s * 0.8, 0, 0).rotation.z = s * Math.PI / 2; });
      g.add(beam);
      cone(0.4, 0.42, matte(C.indigo), g, 0, 3.22, 0);
      block(0.2, 0.38, 0.06, matte(C.wood), g, 0, 0.5, 0.55);
      return { height: 3.45 };
    },
    fire: function (g) {
      var log = matte(C.wood);
      rod(log, g, [-0.95, 0.14, 0.25], [0.95, 0.36, -0.2], 0.15);
      rod(log, g, [-0.95, 0.36, -0.2], [0.95, 0.14, 0.25], 0.15);
      [-1, -0.55, 0, 0.55, 1].forEach(function (x, i) { ball(0.17, matte(0x8a8a92), g, x, 0.1, 0.45 - Math.abs(x) * 0.15, 1, 0.75, 1); });
      flame(g, 0, 0.3, 0.68, 0xd9481f, 0);
      flame(g, -0.05, 0.34, 0.46, 0xf0901e, 0.14);
      flame(g, 0.03, 0.38, 0.26, 0xffd75a, 0.26);
      return { height: 2.1, glow: null };
    },
    candle: function (g, main) {
      disc(0.6, 0.12, matte(C.mustard), g, 0, 0.06, 0);
      ring(0.2, 0.05, matte(C.mustard), g, 0.7, 0.14, 0);
      can(0.27, 0.27, 1.5, matte(main), g, 0, 0.87, 0);
      ball(0.09, matte(main), g, 0.24, 1.5, 0.1, 1, 2.2, 1);
      rod(matte(0x2a2230), g, [0, 1.6], [0, 1.78], 0.025);
      flame(g, 0, 1.76, 0.2, 0xf0901e, 0);
      flame(g, 0, 1.8, 0.11, 0xffd75a, 0.1);
      return { height: 2.3 };
    },
    streetlamp: function (g, main) {
      var iron = matte(main);
      disc(0.36, 0.22, iron, g, 0, 0.11, 0);
      can(0.08, 0.13, 2.5, iron, g, 0, 1.45, 0);
      rod(iron, g, [-0.42, 2.25], [0.42, 2.25], 0.045);
      part(can(0.34, 0.24, 0.55, glow(0xffdf8a), g, 0, 2.98, 0), 'lamp');
      [-0.27, 0.27].forEach(function (x) { rod(iron, g, [x * 0.9, 2.7, 0.18], [x * 1.2, 3.26, 0.2], 0.03); });
      cone(0.5, 0.32, iron, g, 0, 3.42, 0);
      ball(0.08, iron, g, 0, 3.64, 0);
      return { height: 3.72 };
    },
    window: function (g, main) {
      var wall = matte(main), wood = matte(C.wood);
      var on = glow(0xf2c57a), off = matte(0x55607f);
      [-0.45, 0.45].forEach(function (x) {
        [0.75, 1.85].forEach(function (y) {
          var pane = part(block(0.9, 1.1, 0.12, on, g, x, y, -0.06), 'window');
          pane.userData.lit = on;
          pane.userData.dark = off;
        });
      });
      block(0.16, 2.3, 0.25, wall, g, -0.98, 1.25, 0);
      block(0.16, 2.3, 0.25, wall, g, 0.98, 1.25, 0);
      block(2.12, 0.16, 0.25, wall, g, 0, 2.32, 0);
      block(2.3, 0.18, 0.45, wood, g, 0, 0.12, 0.08);
      block(0.08, 2.0, 0.1, wall, g, 0, 1.25, 0.04);
      block(1.8, 0.08, 0.1, wall, g, 0, 1.4, 0.04);
      [-0.72, 0.72].forEach(function (x) { part(ball(0.3, matte(C.red), g, x, 1.45, 0.08, 0.75, 3.1, 0.3), 'curtain'); });
      can(0.18, 0.13, 0.26, matte(C.terracotta), g, 0.45, 0.34, 0.2);
      ball(0.2, matte(C.sage), g, 0.45, 0.6, 0.2);
      return { height: 2.4 };
    },
    bed: function (g, main) {
      var wood = matte(C.wood);
      block(0.2, 1.4, 1.3, wood, g, -1.2, 0.7, 0);
      ball(0.22, wood, g, -1.2, 1.45, 0.55);
      block(0.18, 0.9, 1.3, wood, g, 1.2, 0.45, 0);
      block(2.3, 0.22, 1.24, wood, g, 0, 0.36, 0);
      block(2.24, 0.26, 1.16, matte(C.cream), g, 0, 0.6, 0);
      ball(0.3, matte(0xfbf6ec), g, -0.78, 0.86, 0, 1.2, 0.62, 1.55);
      part(block(1.55, 0.2, 1.24, matte(main), g, 0.36, 0.74, 0), 'blanket');
      block(0.22, 0.24, 1.26, matte(C.cream), g, -0.4, 0.76, 0);
      return { height: 1.65 };
    },
    table: function (g, main) {
      var wood = matte(main);
      block(2.4, 0.16, 1.2, wood, g, 0, 1.3, 0);
      [-1.0, 1.0].forEach(function (x) { [-0.45, 0.45].forEach(function (z) { can(0.08, 0.06, 1.24, wood, g, x, 0.62, z); }); });
      block(1.0, 0.03, 1.22, matte(C.cream), g, 0, 1.4, 0);
      var vase = new THREE.Group();
      vase.userData.part = 'vase';
      g.add(vase);
      can(0.14, 0.2, 0.38, matte(C.indigo), vase, 0.1, 1.6, 0);
      bloom(vase, 0.1, 2.05, 0, 0.22, C.red, C.mustard);
      return { height: 2.3 };
    },
    glass: function (g, main) {
      var clear = glass();
      disc(0.5, 0.07, clear, g, 0, 0.04, 0);
      can(0.06, 0.06, 0.95, clear, g, 0, 0.55, 0);
      can(0.52, 0.34, 0.7, matte(main), g, 0, 1.38, 0);
      can(0.6, 0.53, 0.5, clear, g, 0, 1.98, 0);
      part(ball(0.34, matte(main), g, 0, 1.06, 0, 1, 0.45, 1), 'wine');
      ring(0.6, 0.025, matte(C.cream), g, 0, 2.23, 0).rotation.x = Math.PI / 2;
      return { height: 2.25 };
    },
    bottle: function (g, main) {
      var body = matte(main, { transparent: true, opacity: 0.92 });
      can(0.52, 0.52, 1.5, body, g, 0, 0.75, 0);
      can(0.17, 0.52, 0.45, body, g, 0, 1.72, 0);
      can(0.17, 0.17, 0.6, body, g, 0, 2.2, 0);
      can(0.2, 0.2, 0.16, matte(C.wood), g, 0, 2.55, 0);
      can(0.535, 0.535, 0.6, matte(C.cream), g, 0, 0.75, 0);
      can(0.545, 0.545, 0.12, matte(C.red), g, 0, 0.75, 0);
      return { height: 2.65 };
    },
    cup: function (g, main) {
      var china = matte(main);
      disc(0.95, 0.1, matte(C.cream), g, 0, 0.05, 0);
      can(0.62, 0.45, 0.9, china, g, 0, 0.56, 0);
      disc(0.55, 0.03, matte(0x4a2a1a), g, 0, 1.02, 0);
      ring(0.3, 0.09, china, g, 0.66, 0.6, 0);
      [-0.18, 0.2].forEach(function (x, i) {
        [0, 1, 2].forEach(function (n) { part(ball(0.09 - n * 0.015, matte(0xf6f1e8), g, x + (n % 2 ? 0.1 : 0) * (i ? 1 : -1), 1.3 + n * 0.25, 0), 'steam'); });
      });
      return { height: 1.9 };
    },
    letter: function (g, main) {
      stand(g, 0.55);
      block(2.0, 1.35, 0.1, matte(main), g, 0, 0.78, 0);
      var fold = matte(0xe0d2b2);
      flat(shape([[-1.0, 1.45], [1.0, 1.45], [0, 0.7]]), 0.03, fold, g, 0.09);
      rod(fold, g, [-1.0, 0.12, 0.07], [-0.3, 0.8, 0.07], 0.025);
      rod(fold, g, [1.0, 0.12, 0.07], [0.3, 0.8, 0.07], 0.025);
      disc(0.17, 0.06, matte(C.red), g, 0, 0.74, 0.14).rotation.x = Math.PI / 2;
      return { height: 1.46 };
    },
    book: function (g, main) {
      var cover = matte(main), paper = matte(0xfbf4e2), ink = matte(0x8a8290);
      [-1, 1].forEach(function (s) {
        var side = new THREE.Group();
        side.rotation.y = -s * 0.28;
        part(side, 'side');
        block(1.1, 1.55, 0.1, cover, side, s * 0.56, 0.82, -0.1);
        block(1.0, 1.43, 0.16, paper, side, s * 0.52, 0.82, 0);
        [1.3, 1.1, 0.9, 0.7, 0.5].forEach(function (y) { block(0.68, 0.045, 0.02, ink, side, s * 0.54, y, 0.09); });
        g.add(side);
      });
      block(0.14, 1.55, 0.18, cover, g, 0, 0.82, -0.08);
      block(0.07, 0.55, 0.04, matte(C.red), g, 0.06, 0.3, 0.12);
      return { height: 1.6 };
    },
    key: function (g, main) {
      var metal = matte(main, { emissive: 0x3a2a04 });
      stand(g);
      ring(0.55, 0.17, metal, g, 0, 2.15, 0);
      ring(0.17, 0.07, metal, g, 0, 2.15, 0);
      rod(metal, g, [0, 0.1], [0, 1.6], 0.14);
      block(0.42, 0.18, 0.2, metal, g, 0.32, 0.3, 0);
      block(0.3, 0.18, 0.2, metal, g, 0.26, 0.62, 0);
      ball(0.2, metal, g, 0, 1.55, 0);
      return { height: 2.87 };
    },
    lock: function (g, main) {
      var body = matte(main), steel = matte(0xb9bcc4);
      block(1.7, 1.35, 0.55, body, g, 0, 0.68, 0);
      part(ring(0.55, 0.15, steel, g, 0, 1.65, 0, Math.PI), 'shackle');
      [-0.55, 0.55].forEach(function (x) { part(rod(steel, g, [x, 1.3], [x, 1.66], 0.15), 'shackle'); });
      disc(0.19, 0.06, matte(0x2a2230), g, 0, 0.8, 0.3).rotation.x = Math.PI / 2;
      block(0.12, 0.35, 0.05, matte(0x2a2230), g, 0, 0.56, 0.3);
      return { height: 2.35 };
    },
    phone: function (g, main) {
      var body = matte(main), dark = matte(0x2a2230);
      block(1.7, 0.5, 1.0, body, g, 0, 0.25, 0);
      can(0.62, 0.82, 0.5, body, g, 0, 0.72, 0);
      var dial = disc(0.42, 0.08, matte(C.cream), g, 0, 0.66, 0.66);
      dial.rotation.x = Math.PI / 2 - 0.35;
      for (var i = 0; i < 9; i++) {
        var a = i * Math.PI / 5 + 0.4;
        ball(0.055, dark, g, Math.cos(a) * 0.27, 0.66 + Math.sin(a) * 0.26, 0.72 - Math.sin(a) * 0.09);
      }
      [-0.5, 0.5].forEach(function (x) { rod(body, g, [x * 0.6, 0.95], [x * 0.75, 1.3], 0.08); });
      var grip = ring(0.95, 0.14, body, g, 0, 0.72, 0, Math.PI * 0.62);
      grip.rotation.z = Math.PI * 0.19;
      part(grip, 'grip');
      [-1, 1].forEach(function (s) { var cup = can(0.3, 0.24, 0.3, body, g, s * 0.8, 1.22, 0); cup.rotation.z = s * 0.45; part(cup, 'grip'); });
      return { height: 1.82 };
    },
    radio: function (g, main) {
      var body = matte(main), dark = matte(0x2a2230);
      block(2.4, 1.45, 0.75, body, g, 0, 0.85, 0);
      [-0.8, 0.8].forEach(function (x) { block(0.18, 0.14, 0.4, dark, g, x, 0.07, 0); });
      disc(0.52, 0.06, matte(C.cream), g, -0.55, 0.82, 0.4).rotation.x = Math.PI / 2;
      [0.36, 0.22, 0.08].forEach(function (r) { ring(r, 0.028, dark, g, -0.55, 0.82, 0.45); });
      block(0.95, 0.34, 0.06, glow(0xffdf8a), g, 0.57, 1.18, 0.39);
      block(0.045, 0.3, 0.03, matte(C.red), g, 0.7, 1.18, 0.43);
      [0.3, 0.86].forEach(function (x) { disc(0.18, 0.16, matte(C.mustard), g, x, 0.6, 0.42).rotation.x = Math.PI / 2; });
      rod(matte(0xb9bcc4), g, [0.7, 1.55], [1.15, 2.35], 0.03);
      ball(0.07, matte(0xb9bcc4), g, 1.15, 2.35, 0);
      return { height: 2.4 };
    },
    microphone: function (g, main) {
      var iron = matte(0x3a3444), head = matte(main);
      disc(0.7, 0.14, iron, g, 0, 0.07, 0);
      rod(iron, g, [0, 0.1], [0, 1.55], 0.07);
      ring(0.55, 0.06, iron, g, 0, 2.02, 0, Math.PI).rotation.z = Math.PI;
      ball(0.45, head, g, 0, 2.2, 0, 1, 1.35, 1);
      [1.95, 2.2, 2.45].forEach(function (y) { ring(0.45, 0.028, iron, g, 0, y, 0).rotation.x = Math.PI / 2; });
      return { height: 2.82 };
    },
    piano: function (g, main) {
      var wood = matte(main), white = matte(0xfbf6ec), black = matte(0x1d1822);
      block(2.6, 2.0, 0.6, wood, g, 0, 1.0, -0.2);
      block(2.75, 0.14, 0.75, wood, g, 0, 2.05, -0.18);
      block(2.6, 0.16, 0.55, wood, g, 0, 0.95, 0.3);
      for (var i = 0; i < 14; i++) part(block(0.16, 0.08, 0.42, white, g, -1.11 + i * 0.171, 1.07, 0.36), 'key');
      [0, 1, 3, 4, 5, 7, 8, 10, 11, 12].forEach(function (i) { block(0.09, 0.09, 0.24, black, g, -1.025 + i * 0.171, 1.13, 0.26); });
      [-1.18, 1.18].forEach(function (x) { block(0.14, 0.9, 0.14, wood, g, x, 0.45, 0.48); });
      block(1.0, 0.55, 0.05, matte(C.cream), g, 0, 1.55, 0.13);
      return { height: 2.12 };
    },
    drum: function (g, main) {
      var shell = matte(main), rim = matte(C.cream), stick = matte(C.wood);
      can(0.95, 0.95, 1.1, shell, g, 0, 0.6, 0);
      [0.08, 1.16].forEach(function (y) { can(1.0, 1.0, 0.12, matte(C.mustard), g, 0, y, 0); });
      disc(0.93, 0.05, rim, g, 0, 1.23, 0);
      for (var i = 0; i < 12; i++) {
        var a = i * Math.PI / 6, b = a + Math.PI / 12;
        rod(rim, g, [Math.sin(a) * 0.97, 0.16, Math.cos(a) * 0.97], [Math.sin(b) * 0.97, 1.08, Math.cos(b) * 0.97], 0.025);
      }
      part(rod(stick, g, [-0.95, 1.9, 0.1], [0.25, 1.32, 0.2], 0.055), 'stick');
      part(rod(stick, g, [0.95, 1.9, -0.1], [-0.25, 1.32, -0.1], 0.055), 'stick');
      part(ball(0.11, rim, g, 0.25, 1.32, 0.2), 'stick');
      part(ball(0.11, rim, g, -0.25, 1.32, -0.1), 'stick');
      return { height: 1.96 };
    },
    suitcase: function (g, main) {
      var leather = matte(main), strap = matte(C.wood), brass = matte(C.mustard);
      block(2.2, 1.45, 0.65, leather, g, 0, 0.82, 0);
      [-0.65, 0.65].forEach(function (x) {
        block(0.22, 1.49, 0.69, strap, g, x, 0.82, 0);
        block(0.26, 0.2, 0.05, brass, g, x, 1.15, 0.37);
      });
      ring(0.36, 0.09, strap, g, 0, 1.55, 0, Math.PI);
      [-0.9, 0.9].forEach(function (x) { disc(0.12, 0.14, matte(0x2a2230), g, x, 0.08, 0); });
      disc(0.22, 0.04, matte(C.cream), g, 0.12, 0.66, 0.35).rotation.x = Math.PI / 2;
      return { height: 2.0 };
    },
    plane: function (g, main) {
      var body = matte(0xf6f1e8), trim = matte(main);
      post(g, 1.0);
      var p = new THREE.Group();
      p.position.y = 1.45;
      p.rotation.set(0.12, -0.25, 0.14);
      can(0.34, 0.2, 2.3, body, p, -0.1, 0, 0).rotation.z = -Math.PI / 2;
      ball(0.34, trim, p, 1.05, 0, 0);
      block(0.7, 0.09, 2.5, trim, p, 0.15, -0.02, 0);
      block(0.4, 0.07, 0.95, trim, p, -1.1, 0.04, 0);
      flat(shape([[-1.35, 0], [-0.8, 0], [-1.2, 0.75], [-1.4, 0.75]]), 0.08, trim, p);
      [0.15, 0.48, 0.81].forEach(function (x) { ball(0.08, matte(0x6fa8c8), p, x - 0.2, 0.08, 0.32); });
      g.add(p);
      return { height: 2.4 };
    },
    bicycle: function (g, main) {
      var tyre = matte(0x2a2230), frame = matte(main), steel = matte(0xb9bcc4);
      [-0.92, 0.92].forEach(function (x) {
        var wheel = part(new THREE.Group(), 'wheel');
        wheel.position.set(x, 0.77, 0);
        ring(0.68, 0.09, tyre, wheel, 0, 0, 0);
        for (var i = 0; i < 4; i++) {
          var a = i * Math.PI / 4;
          rod(steel, wheel, [-Math.cos(a) * 0.66, -Math.sin(a) * 0.66], [Math.cos(a) * 0.66, Math.sin(a) * 0.66], 0.015);
        }
        g.add(wheel);
      });
      [[[-0.92, 0.77], [-0.35, 1.55]], [[-0.35, 1.55], [0.6, 1.55]], [[-0.35, 1.55], [0.05, 0.72]], [[0.05, 0.72], [-0.92, 0.77]],
        [[0.05, 0.72], [0.6, 1.55]], [[0.92, 0.77], [0.52, 1.85]]].forEach(function (s) { rod(frame, g, s[0], s[1], 0.075); });
      ball(0.22, tyre, g, -0.4, 1.7, 0, 1.3, 0.45, 0.6);
      rod(tyre, g, [0.3, 1.9], [0.62, 1.85], 0.07);
      disc(0.17, 0.1, steel, g, 0.05, 0.72, 0.08).rotation.x = Math.PI / 2;
      return { height: 1.98 };
    },
    rowboat: function (g, main) {
      water(g, 1.5);
      var hull = new THREE.Shape();
      hull.moveTo(-1.35, 0.95);
      hull.lineTo(1.35, 0.95);
      hull.quadraticCurveTo(1.05, 0.15, 0.45, 0.12);
      hull.lineTo(-0.45, 0.12);
      hull.quadraticCurveTo(-1.05, 0.15, -1.35, 0.95);
      flat(hull, 0.75, matte(main), g);
      block(2.75, 0.12, 0.86, matte(C.cream), g, 0, 0.97, 0);
      var wood = matte(C.wood);
      [-1, 1].forEach(function (s) {
        rod(wood, g, [s * 0.45, 1.15, 0.5], [s * 1.55, 0.3, 0.6], 0.055);
        ball(0.2, wood, g, s * 1.58, 0.27, 0.6, 0.65, 1.3, 0.25).rotation.z = s * 0.9;
      });
      return { height: 1.5 };
    },
    anchor: function (g, main) {
      var iron = matte(main);
      ring(0.3, 0.11, iron, g, 0, 2.55, 0);
      rod(iron, g, [0, 0.25], [0, 2.3], 0.14);
      rod(iron, g, [-0.65, 1.85], [0.65, 1.85], 0.11);
      ring(1.0, 0.15, iron, g, 0, 1.15, 0, Math.PI * 0.8).rotation.z = Math.PI * 1.1;
      [-1, 1].forEach(function (s) { cone(0.28, 0.5, iron, g, s * 0.98, 0.95, 0, 3).rotation.z = -s * 0.5; });
      return { height: 2.96 };
    },
    ladder: function (g, main) {
      var wood = matte(main);
      [-0.55, 0.55].forEach(function (x) { rod(wood, g, [x * 1.15, 0, 0.45], [x * 0.85, 2.9, -0.2], 0.09); });
      for (var i = 1; i <= 7; i++) {
        var k = i / 8, half = 0.55 * (1.15 - 0.3 * k);
        rod(wood, g, [-half, 2.9 * k, 0.45 - 0.65 * k], [half, 2.9 * k, 0.45 - 0.65 * k], 0.06);
      }
      return { height: 2.9 };
    },
    path: function (g) {
      block(2.6, 0.14, 2.4, matte(C.sage), g, 0, 0.07, 0);
      var stone = matte(0xd9cbb0);
      [[0.15, 0.95, 0.42], [-0.3, 0.45, 0.36], [-0.05, -0.05, 0.31], [0.38, -0.45, 0.26], [0.2, -0.9, 0.22]].forEach(function (p) {
        var one = disc(p[2], 0.1, stone, g, p[0], 0.18, p[1]);
        one.scale.z = 0.7;
        part(one, 'stone');
      });
      [[-0.9, -0.3], [1.0, 0.35], [0.95, -0.8]].forEach(function (p) {
        cone(0.26, 0.75, matte(0x6f8f58), g, p[0], 0.55, p[1], 12);
      });
      block(0.09, 1.1, 0.09, matte(C.wood), g, -0.95, 0.65, 0.45);
      block(0.7, 0.3, 0.07, matte(C.cream), g, -0.75, 1.1, 0.52);
      return { height: 1.3 };
    },
    fence: function (g, main) {
      var wood = matte(main);
      block(2.8, 0.12, 0.6, matte(C.sage), g, 0, 0.06, 0);
      [0.55, 1.05].forEach(function (y) { block(2.7, 0.13, 0.08, wood, g, 0, y, -0.09); });
      [-1.2, -0.72, -0.24, 0.24, 0.72, 1.2].forEach(function (x) {
        part(flat(shape([[x - 0.15, 0.1], [x + 0.15, 0.1], [x + 0.15, 1.3], [x, 1.55], [x - 0.15, 1.3]]), 0.1, wood, g), 'picket');
      });
      return { height: 1.56 };
    },
    crown: function (g, main) {
      var gold = matte(main, { emissive: 0x3a2a04 });
      disc(0.95, 0.2, matte(C.indigo), g, 0, 0.1, 0);
      mesh(new THREE.CylinderGeometry(0.82, 0.75, 0.6, 40, 1, true), matte(main, { emissive: 0x3a2a04, side: THREE.DoubleSide }), g, 0, 0.55, 0);
      for (var i = 0; i < 8; i++) {
        var a = i * Math.PI / 4, x = Math.sin(a) * 0.8, z = Math.cos(a) * 0.8;
        cone(0.24, 0.75, gold, g, x, 1.2, z, 4);
        ball(0.11, gold, g, x, 1.62, z);
        if (i % 2 === 0) ball(0.13, matte(i % 4 ? C.indigo : C.red), g, x * 1.03, 0.55, z * 1.03);
      }
      return { height: 1.73 };
    },
    ring: function (g, main) {
      var gold = matte(main, { emissive: 0x3a2a04 });
      block(1.5, 0.4, 0.9, matte(C.red), g, 0, 0.2, 0);
      ring(0.75, 0.15, gold, g, 0, 1.08, 0);
      block(0.36, 0.16, 0.3, gold, g, 0, 1.9, 0);
      var stone = mesh(new THREE.OctahedronGeometry(0.38), matte(0xbfe6f2, { emissive: 0x3a5a66 }), g, 0, 2.28, 0);
      stone.scale.y = 0.9;
      part(stone, 'stone');
      return { height: 2.62 };
    },
    balloon: function (g, main) {
      var skin = matte(main, { emissive: 0x200806 });
      stand(g, 0.3);
      ball(0.72, skin, g, 0, 2.2, 0, 1, 1.2, 1);
      cone(0.13, 0.18, skin, g, 0, 1.27, 0);
      var string = new THREE.CatmullRomCurve3([new THREE.Vector3(0, 1.2, 0), new THREE.Vector3(0.18, 0.85, 0), new THREE.Vector3(-0.12, 0.45, 0), new THREE.Vector3(0, 0.08, 0)]);
      mesh(new THREE.TubeGeometry(string, 40, 0.025, 6, false), matte(C.cream), g);
      ball(0.14, matte(0xffffff, { transparent: true, opacity: 0.45 }), g, -0.3, 2.55, 0.62, 0.7, 1.2, 0.3);
      return { height: 3.07 };
    },
    butterfly: function (g, main) {
      post(g, 0.8);
      var wing = matte(main), dot = matte(C.cream), dark = matte(0x2a2230);
      [-1, 1].forEach(function (s) {
        var half = new THREE.Group();
        half.position.y = 1.55;
        half.rotation.y = -s * 0.3;
        part(half, 'wing');
        var up = new THREE.Shape(), low = new THREE.Shape();
        up.moveTo(0, 0);
        up.bezierCurveTo(s * 0.3, 1.0, s * 1.35, 1.15, s * 1.3, 0.45);
        up.bezierCurveTo(s * 1.25, 0.05, s * 0.5, 0, 0, 0);
        low.moveTo(0, 0);
        low.bezierCurveTo(s * 0.6, 0, s * 1.1, -0.35, s * 0.8, -0.7);
        low.bezierCurveTo(s * 0.5, -0.95, s * 0.1, -0.5, 0, 0);
        flat(up, 0.07, wing, half);
        flat(low, 0.07, matte(C.mustard), half);
        ball(0.17, dot, half, s * 0.85, 0.55, 0.07, 1, 1, 0.3);
        ball(0.11, dot, half, s * 0.55, -0.4, 0.07, 1, 1, 0.3);
        g.add(half);
        rod(dark, g, [s * 0.05, 2.0], [s * 0.35, 2.55], 0.025);
        ball(0.07, dark, g, s * 0.35, 2.55, 0);
      });
      ball(0.13, dark, g, 0, 1.55, 0.05, 1, 4.2, 1);
      return { height: 2.62 };
    },
    // a vinyl record standing in its stand: black, with grooves and a label of colour
    record: function (g, main) {
      var black = matte(0x1d1822), wood = matte(C.wood);
      block(1.5, 0.2, 0.6, wood, g, 0, 0.1, 0);
      var disc2 = new THREE.Group();
      disc2.position.set(0, 1.2, 0);
      part(disc2, 'disc');
      g.add(disc2);
      disc(1.05, 0.09, black, disc2, 0, 0, 0).rotation.x = Math.PI / 2;
      [0.9, 0.74, 0.58].forEach(function (r) { ring(r, 0.012, matte(0x4a4252), disc2, 0, 0, 0.05); });
      disc(0.36, 0.11, matte(main), disc2, 0, 0, 0).rotation.x = Math.PI / 2;
      disc(0.05, 0.13, matte(C.cream), disc2, 0, 0, 0).rotation.x = Math.PI / 2;
      block(0.5, 0.05, 0.02, matte(C.cream), disc2, 0, 0.19, 0.065);
      return { height: 2.25 };
    },
    // a banknote on a small easel: a long paper with a frame and an oval
    banknote: function (g, main) {
      var wood = matte(C.wood), paper = matte(main), ink = matte(0x4f6b52), pale = matte(C.cream);
      var note = new THREE.Group();
      note.position.set(0, 0.95, 0);
      note.rotation.x = -0.18;
      part(note, 'note');
      g.add(note);
      block(2.5, 1.25, 0.05, paper, note, 0, 0, 0);
      block(2.3, 0.05, 0.02, ink, note, 0, 0.5, 0.035);
      block(2.3, 0.05, 0.02, ink, note, 0, -0.5, 0.035);
      block(0.05, 1.05, 0.02, ink, note, -1.13, 0, 0.035);
      block(0.05, 1.05, 0.02, ink, note, 1.13, 0, 0.035);
      ball(0.34, pale, note, 0, 0, 0.02, 0.85, 1.1, 0.12);
      ring(0.34, 0.025, ink, note, 0, 0, 0.05).scale.set(0.85, 1.1, 1);
      [[-0.78, 0.25], [0.78, -0.25]].forEach(function (p) { disc(0.13, 0.03, ink, note, p[0], p[1], 0.035).rotation.x = Math.PI / 2; });
      [-0.8, 0.8].forEach(function (x) { rod(wood, g, [x, 0, -0.35], [x * 0.9, 0.55, -0.02], 0.05); });
      block(2.0, 0.1, 0.4, wood, g, 0, 0.28, 0.06);
      return { height: 1.6 };
    },
    // coins: two piles and one standing against them
    coins: function (g, main) {
      var gold = matte(main, { emissive: 0x3a2a04 }), rim = matte(0xc98a2c);
      [[-0.45, 0, 9], [0.45, -0.15, 6]].forEach(function (p) {
        for (var i = 0; i < p[2]; i++) disc(0.46, 0.13, i % 2 ? gold : rim, g, p[0] + Math.sin(i * 2.3) * 0.03, 0.07 + i * 0.14, p[1]);
      });
      var one = new THREE.Group();
      one.position.set(0.35, 0.55, 0.55);
      part(one, 'coin');
      g.add(one);
      disc(0.52, 0.12, gold, one, 0, 0, 0).rotation.x = Math.PI / 2;
      ring(0.4, 0.035, rim, one, 0, 0, 0.07);
      block(0.09, 0.4, 0.03, rim, one, 0, 0, 0.07);
      return { height: 1.35 };
    },
    // a long coat on its stand
    coat: function (g, main) {
      var wool = matte(main), wood = matte(C.wood), dark = matte(0x2a2230);
      disc(0.55, 0.08, wood, g, 0, 0.04, 0);
      block(0.09, 2.6, 0.09, wood, g, 0, 1.3, -0.12);
      ball(0.11, wood, g, 0, 2.68, -0.12);
      var body = new THREE.Group();
      body.position.set(0, 2.3, 0);
      part(body, 'coat');
      g.add(body);
      flat(shape([[-0.42, 0], [-0.72, -1.75], [0.72, -1.75], [0.42, 0]]), 0.28, wool, body, 0);
      [-1, 1].forEach(function (s) {
        rod(wool, body, [s * 0.4, -0.08], [s * 0.82, -1.05], 0.14);
        flat(shape([[0, 0.02], [s * 0.34, -0.02], [s * 0.04, -0.55]]), 0.06, matte(C.cream), body, 0.19);
      });
      for (var i = 0; i < 3; i++) ball(0.055, dark, body, 0.06, -0.75 - i * 0.3, 0.17);
      return { height: 2.8 };
    },
    // a standing mirror, oval, with a light across it
    mirror: function (g, main) {
      var wood = matte(main);
      var oval = disc(0.72, 0.1, wood, g, 0, 1.55, 0);
      oval.rotation.x = Math.PI / 2;
      oval.scale.z = 1.45;
      var silver = disc(0.6, 0.12, matte(0xcfe4ee, { emissive: 0x46626e }), g, 0, 1.55, 0);
      silver.rotation.x = Math.PI / 2;
      silver.scale.z = 1.48;
      var shine = block(0.09, 0.9, 0.02, matte(0xffffff, { transparent: true, opacity: 0.6 }), g, -0.18, 1.7, 0.08);
      shine.rotation.z = -0.55;
      part(shine, 'shine');
      [-0.82, 0.82].forEach(function (x) {
        block(0.1, 1.6, 0.1, wood, g, x, 0.8, 0);
        block(0.14, 0.1, 0.8, wood, g, x, 0.05, 0);
        ball(0.09, matte(C.mustard), g, x, 1.62, 0);
      });
      return { height: 2.6 };
    },
    // a paper lantern hanging from its post, lit from inside
    lantern: function (g, main) {
      var wood = matte(C.wood), paper = matte(main, { emissive: 0x8a4a14 });
      disc(0.45, 0.08, wood, g, -0.55, 0.04, 0);
      block(0.08, 2.5, 0.08, wood, g, -0.55, 1.25, 0);
      block(0.9, 0.07, 0.07, wood, g, -0.15, 2.48, 0);
      var hung = new THREE.Group();
      hung.position.set(0.22, 2.46, 0);
      part(hung, 'lantern');
      g.add(hung);
      block(0.02, 0.3, 0.02, wood, hung, 0, -0.15, 0);
      ball(0.52, paper, hung, 0, -0.82, 0, 1, 1.05, 1);
      [-0.3, 0, 0.3].forEach(function (y) { ring(Math.sqrt(0.27 - y * y) + 0.008, 0.012, wood, hung, 0, -0.82 + y * 1.05, 0).rotation.x = Math.PI / 2; });
      [0.29, -1.93].forEach(function (y, i) { disc(0.22, 0.09, wood, hung, 0, i ? -1.36 : -0.29, 0); });
      block(0.05, 0.3, 0.05, matte(C.red), hung, 0, -1.55, 0);
      return { height: 2.55 };
    },
    // a pair of shoes, one a step ahead
    shoes: function (g, main) {
      var leather = matte(main), sole = matte(0x2a2230), lace = matte(C.cream);
      [[-0.42, -0.2, -0.2], [0.42, 0.22, 0.12]].forEach(function (p) {
        var one = new THREE.Group();
        one.position.set(p[0], 0, p[1]);
        one.rotation.y = Math.PI / 2 + p[2] - 0.55;
        part(one, 'shoe');
        g.add(one);
        flat(shape([[-0.7, 0.1], [0.6, 0.1], [0.8, 0.3], [0.62, 0.44], [0.12, 0.5], [-0.2, 0.82], [-0.66, 0.8], [-0.76, 0.4]]), 0.48, leather, one, 0);
        block(1.42, 0.11, 0.54, sole, one, 0.03, 0.055, 0);
        [0.02, 0.2].forEach(function (x, i) { block(0.05, 0.04, 0.4, lace, one, x, 0.57 - i * 0.04, 0); });
      });
      return { height: 0.85 };
    },
    // the globe of the earth on its foot
    globe: function (g, main) {
      var brass = matte(C.mustard), land = matte(C.sage);
      disc(0.6, 0.12, matte(C.wood), g, 0, 0.06, 0);
      block(0.12, 0.45, 0.12, matte(C.wood), g, 0, 0.32, 0);
      var arc = ring(0.98, 0.05, brass, g, 0, 1.45, 0, Math.PI * 1.15);
      arc.rotation.z = -Math.PI * 0.72;
      var earth = new THREE.Group();
      earth.position.set(0, 1.45, 0);
      earth.rotation.z = -0.35;
      var spin2 = new THREE.Group();
      part(spin2, 'earth');
      earth.add(spin2);
      g.add(earth);
      ball(0.84, matte(main), spin2, 0, 0, 0);
      [[0.2, 0.35, 0.34, 1.3, 0.9], [1.4, -0.25, 0.3, 0.8, 1.4], [2.7, 0.15, 0.4, 1.2, 1], [4.1, 0.45, 0.26, 1.4, 0.8], [5.2, -0.4, 0.3, 1, 1.1]].forEach(function (c) {
        var y = c[1] * 0.84, r = Math.sqrt(0.7056 - y * y);
        var piece = ball(c[2], land, spin2, Math.sin(c[0]) * r * 0.93, y, Math.cos(c[0]) * r * 0.93, c[3], c[4], 0.35);
        piece.rotation.y = c[0];
      });
      return { height: 2.45 };
    }
  };
};
