// How the miniature shows what acted (acts.js) says of a piece: the whole of it moves, or the parts its maker named change. The parts an act needs and
// the piece does not have (the shutters of a window, the halves of a heart) are made the first time it is asked for.
Looks.miniatureActs = function (k) {
  var PI = Math.PI;

  function parts(body, name) {
    var out = [];
    body.traverse(function (n) { if (n.userData.part === name) out.push(n); });
    return out;
  }

  // lamp lights or puts out everything of a body that gives light: a lit thing is brighter than it was made, one that is out is dull.
  function lamp(body, on, beat) {
    body.traverse(function (n) {
      if (n.isPointLight) {
        if (n.userData.full === undefined) n.userData.full = n.intensity || 0.9;
        n.intensity = n.userData.full * on * 1.4;
        return;
      }
      if (n.userData.part === 'flame') n.visible = on > 0.5;
      var m = n.material;
      if (!m || !m.emissive) return;
      if (!m.userData.full) {
        if (!(m.emissive.r + m.emissive.g + m.emissive.b)) return;
        m.userData.full = { colour: m.color.clone() };
      }
      m.emissiveIntensity = on * (1.7 + 0.5 * beat);
      m.color.copy(m.userData.full.colour).multiplyScalar(0.3 + 0.7 * on);
    });
  }

  function shutters(body) {
    if (body.userData.shutters) return body.userData.shutters;
    var wood = k.matte(k.colours.wood), slat = k.matte(k.colours.mustard);
    return body.userData.shutters = [-1, 1].map(function (side) {
      var hinge = new THREE.Group();
      hinge.position.set(side * 1.02, 1.25, 0.2);
      k.block(0.98, 2.1, 0.08, wood, hinge, -side * 0.5, 0, 0);
      [-0.7, -0.35, 0, 0.35, 0.7].forEach(function (y) { k.block(0.74, 0.1, 0.04, slat, hinge, -side * 0.5, y, 0.06); });
      body.add(hinge);
      return hinge;
    });
  }

  // halves are the two pieces of a heart, torn along the same line.
  function halves(body, whole) {
    if (body.userData.halves) return body.userData.halves;
    var tear = [[0, 1.72], [-0.17, 1.36], [0.14, 1.02], [-0.12, 0.62], [0, 0.15]];
    return body.userData.halves = [-1, 1].map(function (side) {
      var s = new THREE.Shape();
      s.moveTo(0, 0.15);
      s.bezierCurveTo(side * 1.5, 1.05, side * 1.15, 2.15, side * 0.5, 2.15);
      s.bezierCurveTo(side * 0.15, 2.15, 0, 1.9, 0, 1.72);
      tear.slice(1).forEach(function (p) { s.lineTo(p[0], p[1]); });
      var turn = new THREE.Group();
      turn.position.set(0, 0.15, 0);
      var piece = k.slab(s, 0.42, whole.material, turn);
      piece.position.set(0, -0.15, -0.21);
      body.add(turn);
      return turn;
    });
  }

  // parts that the piece changes: what its light does, its hands, what opens, what spins and what breaks
  function change(a, body, beat) {
    if (a.light !== null) lamp(body, a.light, beat);
    if (a.hands !== null) {
      parts(body, 'hand').forEach(function (hand, i) { hand.rotation.z = i ? -a.hands * 2 * PI : -(a.hands * 2 * PI / 12 + 0.7); });
    }
    if (a.spin !== null) parts(body, 'disc').forEach(function (d) { d.rotation.z = -a.spin * 2 * PI; });
    if (a.open !== null) {
      if (a.piece === 'door') parts(body, 'leaf').forEach(function (leaf) { leaf.rotation.y = -1.8 * a.open; });
      if (a.piece === 'window') shutters(body).forEach(function (h, i) { h.rotation.y = (i ? 1 : -1) * 2.5 * a.open; });
      if (a.piece === 'book') parts(body, 'side').forEach(function (side, i) { side.rotation.y = (i ? -1 : 1) * (1.5 - 1.36 * a.open); });
      if (a.piece === 'umbrella') {
        parts(body, 'canopy').forEach(function (top) {
          top.scale.set(0.16 + 0.84 * a.open, 1.25 * (1 + 1.3 * (1 - a.open)), 0.16 + 0.84 * a.open);
          top.position.y = 2.44 - 1.15 * top.scale.y;
        });
      }
    }
    if (a.piece === 'heart' && a.act === 'breaks') {
      var whole = parts(body, 'whole')[0];
      if (!whole) return;
      var two = halves(body, whole);
      whole.visible = a.broken <= 0;
      two.forEach(function (h, i) {
        var side = i ? 1 : -1;
        h.visible = a.broken > 0;
        h.rotation.z = -side * 0.36 * a.broken;
        h.position.x = side * 0.24 * a.broken;
      });
    }
  }

  // carry moves the whole of a piece from where it has been put for this moment. at says, in the units of the node: how wide and tall the piece is,
  // the side away from the figure (dir), how far is out of the frame (far) and how far across it goes (by).
  function carry(a, node, at) {
    if (!a.shown || a.k <= 0) node.visible = false;
    node.scale.multiplyScalar(Math.max(0.0001, a.k));
    node.position.x += a.x * at.w + at.dir * (a.out * at.far + a.drive * 1.6 * at.w);
    node.position.y += a.y * at.h - (at.up || 0) * Math.min(1, a.lean / 90); // what hangs on a wall falls to the floor
    if (a.across !== null) node.position.x += at.from + at.by * a.across;
    node.rotation.y += a.turn * 2 * PI;
    node.rotation.z -= at.dir * a.lean * PI / 180;
  }

  return { change: change, carry: carry };
};
