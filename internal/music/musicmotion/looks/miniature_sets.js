// The sets of the miniature: what sets.js lays out, built in solid pieces with their ground and their back, and the four lights. k is what the kit
// lends: its helpers, its makers and its colours. A metre of a set takes k.U units of the table.
Looks.miniatureSets = function (k) {
  var U = k.U, mesh = k.mesh, matte = k.matte, block = k.block, texture = k.texture;

  var LIGHTS = {
    day: { sky: ['#86bfe2', '#e9f1ee'], hemi: [0xfff1de, 0x8a6a58, 0.66], sun: [0xffdfb0, 0.66], at: [-0.55, 1.1, 0.7] },
    night: { sky: ['#0b1030', '#2a3766'], hemi: [0x8496d8, 0x23233c, 0.5], sun: [0x9db4ff, 0.2], at: [0.6, 1.1, 0.4] },
    dawn: { sky: ['#6e76b6', '#ffb070'], hemi: [0xffc4ae, 0x6a4a60, 0.5], sun: [0xff9050, 0.8], at: [-1.2, 0.45, 0.35] },
    rain: { sky: ['#4c5666', '#919ba6'], hemi: [0xb4c2d4, 0x465058, 0.56], sun: [0xc4d2e4, 0.22], at: [-0.3, 1.2, 0.5] }
  };

  function sky(colours) {
    return texture(8, 256, function (c, w, h) {
      var g = c.createLinearGradient(0, 0, 0, h);
      g.addColorStop(0, colours[0]);
      g.addColorStop(0.62, colours[1]);
      g.addColorStop(1, colours[1]);
      c.fillStyle = g;
      c.fillRect(0, 0, w, h);
    });
  }

  // grounds: what is painted on a square of ground, and how many metres it covers
  var GROUNDS = {
    street: ['#6d6a70', 3, function (c, w, h, chance) { speckle(c, w, h, chance, ['#5c5960', '#7d7a80'], 1400, 3); }],
    boards: ['#b07c50', 3, function (c, w, h, chance) { planks(c, w, h, chance, 'rgba(70,40,22,0.45)'); }],
    stage: ['#6e4a36', 3, function (c, w, h, chance) { planks(c, w, h, chance, 'rgba(30,16,10,0.6)'); }],
    grass: ['#7f9d55', 3, function (c, w, h, chance) { speckle(c, w, h, chance, ['#6c8a45', '#95b267'], 2200, 5); }],
    sand: ['#e3c58e', 3, function (c, w, h, chance) { speckle(c, w, h, chance, ['#d4b276', '#efd8a8'], 2000, 3); }],
    snow: ['#eef3f7', 4, function (c, w, h, chance) { speckle(c, w, h, chance, ['#e0e8f0', '#ffffff'], 900, 5); }]
  };
  function speckle(c, w, h, chance, colours, n, size) {
    for (var i = 0; i < n; i++) {
      c.fillStyle = colours[i % colours.length];
      c.fillRect(chance() * w, chance() * h, 1 + chance() * size, 1 + chance() * size);
    }
  }
  function planks(c, w, h, chance, line) {
    for (var i = 0; i < 10; i++) {
      var y = i * h / 10;
      c.fillStyle = 'rgba(255,240,220,' + (chance() * 0.09).toFixed(3) + ')';
      c.fillRect(0, y, w, h / 10);
      c.fillStyle = line;
      c.fillRect(0, y, w, 3);
      c.fillRect(chance() * w, y, 3, h / 10);
    }
  }

  var seeds = { street: 3, room: 5, studio: 7, field: 11, beach: 13, snow: 17, stage: 19, table: 23 };

  // build puts the set of a layout under root. It gives {standing (what a wet ground reflects), update(t), env() (its lights and sky), fixtures}.
  return function build(layout, root) {
    var spec = layout.spec, light = layout.light, L = LIGHTS[light], chance = Looks.rng(seeds[layout.set] || 1);
    var standing = new THREE.Group(), under = new THREE.Group();
    root.add(under, standing);
    var wet = light === 'rain', night = light === 'night';
    var table = spec.ground === 'table';
    var indoor = spec.back === 'wall' || spec.back === 'curtain';
    var pours = wet && !indoor && !table; // it never rains under a roof: it is seen through the window
    var floorFrom = indoor ? -3.05 : spec.back === 'sea' ? -3.6 : -13;

    function ground(name, x0, x1, z0, z1, y, tint) {
      var g = GROUNDS[name], seeded = Looks.rng(41);
      var map = texture(512, 512, function (c, w, h) {
        c.fillStyle = g[0];
        c.fillRect(0, 0, w, h);
        g[2](c, w, h, seeded);
      });
      map.wrapS = map.wrapT = THREE.RepeatWrapping;
      map.repeat.set((x1 - x0) / g[1], (z1 - z0) / g[1]);
      var m = matte(tint || 0xffffff, { map: map, transparent: pours, opacity: pours ? 0.74 : 1 });
      var p = new THREE.Mesh(new THREE.PlaneGeometry((x1 - x0) * U, (z1 - z0) * U), m);
      p.rotation.x = -Math.PI / 2;
      p.position.set((x0 + x1) / 2 * U, y || 0.004, (z0 + z1) / 2 * U);
      p.receiveShadow = true;
      p.userData.ground = true;
      under.add(p);
      return p;
    }
    var lamps = [];
    function box(w, h, d, colour, x, y, z, parent, extra) {
      return block(w * U, h * U, d * U, matte(colour, extra), parent || standing, x * U, y * U, z * U);
    }

    // ground and back
    if (spec.ground === 'street') {
      ground('street', -14, 14, floorFrom, 9);
      box(28, 0.07, 1.7, 0xb8b1a8, 0, 0.03, -2.2, under); // the pavement in front of the houses
      for (var d = -12; d <= 12; d += 1.6) box(0.8, 0.012, 0.14, 0xe9dfae, d, 0.012, 1.7, under);
    } else if (!table) ground(spec.ground, -14, 14, floorFrom, 9);

    if (spec.back === 'wall') {
      box(16, 4.4, 0.1, spec.wall, 0, 2.2, -3.05);
      box(16, 0.14, 0.14, 0x6a4a36, 0, 0.07, -2.98);
      box(2.6, 0.02, 1.5, layout.set === 'room' ? 0xa8485a : 0x3d4a78, 0, 0.012, 0.1, under); // a rug
    }
    if (spec.back === 'curtain') {
      for (var c = -20; c <= 20; c++) {
        var fold = mesh(new THREE.CylinderGeometry(0.22 * U, 0.26 * U, 4.6 * U, 14), matte(c % 2 ? 0x9b2432 : 0x87202c), standing, c * 0.4 * U, 2.3 * U, -3.2 * U);
        fold.castShadow = false;
      }
      box(16, 0.5, 0.4, 0x6a141e, 0, 4.0, -3.0);
    }
    if (spec.back === 'city') {
      for (var i = 0; i < 16; i++) {
        var x = -15 + i * 2 + chance() * 0.6, tall = 2.2 + chance() * 3.4;
        box(1.5, tall, 0.5, [0x8f8298, 0x9a8078, 0x76829a][i % 3], x, tall / 2, -9 - chance() * 2);
        for (var w = 0; w < 6; w++) if (chance() < 0.55) {
          var pane = box(0.22, 0.3, 0.02, night || wet ? 0xffd98a : 0x56607a, x - 0.45 + (w % 3) * 0.45, tall * 0.35 + Math.floor(w / 3) * 0.7, -8.7, standing,
            night || wet ? { emissive: 0xb07a20 } : {});
          pane.castShadow = false;
        }
      }
    }
    if (spec.back === 'sea') {
      var water = matte(night ? 0x1d3560 : light === 'dawn' ? 0x8a78a8 : wet ? 0x4c6478 : 0x3f8fb4);
      var sea = new THREE.Mesh(new THREE.PlaneGeometry(40 * U, 16 * U), water);
      sea.rotation.x = -Math.PI / 2;
      sea.position.set(0, 0.03, -11.6 * U);
      under.add(sea);
    }
    var waves = [];
    if (spec.back === 'sea') for (var n = 0; n < 34; n++) {
      var foam = box(0.5 + chance() * 0.7, 0.04, 0.09, 0xdbeef2, -9 + chance() * 18, 0.05, -3.8 - chance() * 6, under);
      waves.push({ node: foam, x: foam.position.x, phase: chance() * 6 });
    }

    // fixtures
    var fixtures = [];
    layout.fixed.forEach(function (f) {
      if (f.hidden) return;
      var holder = new THREE.Group(), body = new THREE.Group();
      holder.add(body);
      var made = k.make(f.p, body, f.tint);
      var size = new THREE.Box3().setFromObject(body), tall = Math.max(0.05, size.max.y - size.min.y);
      var s = f.m * U / tall;
      s = Math.min(s, f.m * U * 3 / Math.max(0.05, size.max.x - size.min.x));
      holder.scale.setScalar(s);
      var metres = tall * s / U;
      holder.position.set(f.x * U, f.y * U - size.min.y * s, f.z * U);
      holder.rotation.y = f.yaw * Math.PI / 180;
      standing.add(holder);
      fixtures.push({ f: f, holder: holder, body: body, made: made, metres: metres });
    });

    // lamps and windows come on at night and in the rain
    var lit = night || wet || light === 'dawn';
    function shine(node, fixture) {
      node.traverse(function (m) {
        if (!m.isMesh) return;
        var part = m.userData.part || m.parent.userData.part;
        if ((part === 'window' || part === 'lamp' || part === 'ball') && lit) {
          m.material = m.material.clone();
          m.material.color.setHex(0xffdc8a);
          m.material.emissive = new THREE.Color(night ? 0xffa933 : 0x9a6418);
        }
      });
    }
    var points = 0;
    fixtures.forEach(function (x) {
      shine(x.holder, x.f);
      var p = x.f.p;
      if (!lit || points >= 4) return;
      if (p === 'streetlamp' || p === 'lantern' || p === 'sun' || p === 'candle' || (p === 'window' && night) || (p === 'house' && night)) {
        var glow = new THREE.PointLight(0xffb45a, night ? 1.5 : 0.7, 4.2 * U, 1.6);
        glow.position.set(x.f.x * U, (x.f.y + x.f.m * 0.82) * U, (x.f.z + 0.45) * U);
        root.add(glow);
        glow.userData.full = glow.intensity;
        x.glow = glow;
        points++;
        if (night && (p === 'streetlamp' || p === 'lantern' || p === 'sun')) {
          var halo = mesh(new THREE.SphereGeometry(0.19 * U, 20, 14), new THREE.MeshBasicMaterial({ color: 0xffe6a8 }), standing, glow.position.x, (x.f.y + x.f.m * 0.86) * U, x.f.z * U + 0.3);
          halo.castShadow = false;
          x.halo = halo;
        }
      }
    });

    // the sky of night: stars and a moon
    if (night && !indoor && !table) {
      var star = new THREE.MeshBasicMaterial({ color: 0xfff6d8 });
      for (var s2 = 0; s2 < 70; s2++) mesh(new THREE.SphereGeometry(0.03 * U * (0.5 + chance()), 6, 4), star, under, (-16 + chance() * 32) * U, (1.2 + chance() * 5) * U, -13 * U).castShadow = false;
      mesh(new THREE.SphereGeometry(0.45 * U, 24, 16), new THREE.MeshBasicMaterial({ color: 0xf4ecc8 }), under, 3.4 * U, 3.1 * U, -13 * U).castShadow = false;
    }

    // what falls: rain or snow, each drop on its own way down, the same at the same moment
    var falling = [];
    var snows = spec.snowing;
    var panes = wet && indoor ? layout.fixed.filter(function (f) { return f.p === 'window' && !f.hidden; }) : [];
    if (pours || snows || panes.length) {
      var drop = wet ? new THREE.BoxGeometry(0.009 * U, 0.3 * U, 0.009 * U) : new THREE.SphereGeometry(0.028 * U, 8, 6);
      var dropMat = new THREE.MeshBasicMaterial({ color: wet ? 0xd6e6fa : 0xffffff, transparent: true, opacity: wet ? 0.62 : 0.95 });
      var count = pours ? 420 : snows ? 240 : 60 * panes.length;
      var cloud = new THREE.InstancedMesh(drop, dropMat, count);
      cloud.frustumCulled = false;
      root.add(cloud);
      for (var q = 0; q < count; q++) {
        var pane = panes[q % (panes.length || 1)];
        falling.push(pane
          ? { x: pane.x + (chance() - 0.5) * pane.m * 0.6, z: pane.z + 0.16, base: pane.y + pane.m * 0.12, span: pane.m * 0.72, y: chance() * 4.4, v: 1.6 + chance(), sway: 0, short: 0.4 }
          : { x: -6 + chance() * 12, z: -2.8 + chance() * 5.2, base: 0, span: 4.4, y: chance() * 4.4, v: wet ? 5 + chance() * 2 : 0.45 + chance() * 0.35, sway: chance() * 6 });
      }
    }

    // the wet ground reflects what stands on it
    var mirror = null;
    function reflect() {
      if (!pours) return;
      if (mirror) root.remove(mirror);
      mirror = standing.clone(true);
      mirror.scale.y = -1;
      mirror.traverse(function (m) { if (m.isMesh) m.castShadow = false; });
      root.add(mirror);
    }

    // at night a soft light goes with what is looked at, so that who is there is seen
    var follow = null;
    if (night) {
      follow = new THREE.PointLight(0xfff0dc, 0.7, 3.6 * U, 1.4);
      root.add(follow);
    }

    var m4 = new THREE.Matrix4();
    return {
      standing: standing, fixtures: fixtures, lit: lit, shine: shine, reflect: reflect,
      update: function (t, view) {
        if (follow && view) follow.position.set((view.x - 0.7) * U, 2.1 * U, (view.z + 1.3) * U);
        waves.forEach(function (w) { w.node.position.x = w.x + Math.sin(t * 1.3 + w.phase) * 0.35 * U; });
        if (falling.length) {
          var drops = root.children.filter(function (c) { return c.isInstancedMesh; })[0];
          falling.forEach(function (d, i) {
            var y = d.base + ((d.y - d.v * t) % d.span + d.span) % d.span;
            var x = d.x + (d.short ? 0 : wet ? -y * 0.05 : Math.sin(t * 0.9 + d.sway) * 0.16);
            m4.makeScale(1, d.short || 1, 1).setPosition(x * U, y * U, d.z * U);
            drops.setMatrixAt(i, m4);
          });
          drops.instanceMatrix.needsUpdate = true;
        }
        if (mirror) (function same(a, b) { // the reflection moves as what it reflects
          for (var i = 0; i < a.children.length && i < b.children.length; i++) {
            var x = a.children[i], y = b.children[i];
            y.position.copy(x.position);
            y.quaternion.copy(x.quaternion);
            y.scale.copy(x.scale);
            y.visible = x.visible;
            same(x, y);
          }
        })(standing, mirror);
      },
      // env sets the light the whole picture is drawn with while this set is looked at, and gives the sky behind it
      env: function (hemi, sun) {
        hemi.color.setHex(L.hemi[0]);
        hemi.groundColor.setHex(L.hemi[1]);
        hemi.intensity = L.hemi[2];
        sun.color.setHex(L.sun[0]);
        sun.intensity = L.sun[1];
        if (!this.back) this.back = table ? new THREE.Color(night ? 0x2a1f2a : 0x8a6240) : sky(L.sky);
        return { sky: this.back, table: table, sun: L.at };
      }
    };
  };
};
