// The figure: a jointed wooden mannequin with no face, moved by takes made once (figure.json). Both looks use this file: it decodes the takes, takes the
// hands to what the figure holds and says where the pieces it holds or sits on go. Everything is in metres, y up, the figure facing +z when its yaw is 0,
// and a function of the time: the same moment gives the same pose.
(function () {
  var TALL = 1.72, FPS = 15;
  var STORED = [0, 1, 2, 3, 4, 5, 6, 10, 11, 12, 13, 16, 17, 18, 19, 22, 23, 24, 25, 26, 27, 28, 29]; // the joints a take keeps; the others turn with their parent
  var PARENTS = [-1, 0, 1, 2, 3, 4, 5, 6, 6, 6, 3, 10, 11, 12, 13, 13, 3, 16, 17, 18, 19, 19, 0, 22, 23, 24, 0, 26, 27, 28];
  var OFFSETS = [
    [0, 0, 0], [-0.0001, 0.05, -0.0005], [0, 0.0713, -0.0003], [0, 0.0755, -0.0082], [-0.0018, 0.2631, -0.0055], [0, 0.0771, 0.023], [0, 0.0613, 0.0195], [0, 0.0048, 0.0309],
    [0.0321, 0.0538, 0.0759], [-0.0322, 0.0536, 0.0756], [0.0162, 0.2324, 0.0511], [0.1492, 0, -0.055], [0.2874, 0, 0], [0.2709, 0, 0], [0.1227, -0.0322, 0.0483], [0.1901, -0.0031, -0.0003],
    [-0.0138, 0.2318, 0.0521], [-0.1504, 0, -0.0555], [-0.2874, 0, 0], [-0.2713, 0, 0], [-0.1226, -0.0321, 0.048], [-0.19, -0.0031, -0.0003], [0.1004, -0.0843, 0.026], [0, -0.4322, -0.008],
    [0, -0.4216, -0.0348], [0, -0.0506, 0.1323], [-0.1005, -0.083, 0.0262], [0, -0.4336, -0.0081], [0, -0.4212, -0.0348], [0, -0.0508, 0.1328]];

  // ---- vectors and turns ([x, y, z] and [x, y, z, w])
  var add = function (a, b) { return [a[0] + b[0], a[1] + b[1], a[2] + b[2]]; };
  var sub = function (a, b) { return [a[0] - b[0], a[1] - b[1], a[2] - b[2]]; };
  var mul = function (a, k) { return [a[0] * k, a[1] * k, a[2] * k]; };
  var dot = function (a, b) { return a[0] * b[0] + a[1] * b[1] + a[2] * b[2]; };
  var len = function (a) { return Math.sqrt(dot(a, a)); };
  var unit = function (a) { var l = len(a); return l > 1e-9 ? mul(a, 1 / l) : [0, 1, 0]; };
  var cross = function (a, b) { return [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]]; };
  var qmul = function (a, b) {
    return [a[3] * b[0] + a[0] * b[3] + a[1] * b[2] - a[2] * b[1], a[3] * b[1] - a[0] * b[2] + a[1] * b[3] + a[2] * b[0],
      a[3] * b[2] + a[0] * b[1] - a[1] * b[0] + a[2] * b[3], a[3] * b[3] - a[0] * b[0] - a[1] * b[1] - a[2] * b[2]];
  };
  var rot = function (q, v) { var r = qmul(qmul(q, [v[0], v[1], v[2], 0]), [-q[0], -q[1], -q[2], q[3]]); return [r[0], r[1], r[2]]; };
  var yawQ = function (a) { return [0, Math.sin(a / 2), 0, Math.cos(a / 2)]; };
  var leanQ = function (a) { return [0, 0, Math.sin(a / 2), Math.cos(a / 2)]; }; // its head to the left of who looks
  var fromTo = function (a, b) {
    a = unit(a);
    b = unit(b);
    var c = cross(a, b), q = [c[0], c[1], c[2], 1 + dot(a, b)], n = Math.hypot(q[0], q[1], q[2], q[3]);
    return n < 1e-9 ? [1, 0, 0, 0] : [q[0] / n, q[1] / n, q[2] / n, q[3] / n];
  };
  var DEG = Math.PI / 180;

  function place(p) {
    for (var j = 1; j < 30; j++) p.P[j] = add(p.P[PARENTS[j]], rot(p.Q[PARENTS[j]], OFFSETS[j]));
  }

  // reach bends the arm that starts at joint a so that its wrist comes to the target, the elbow towards the pole.
  function reach(p, a, target, pole) {
    var s = p.P[a], m = p.P[a + 1], e = p.P[a + 2], up = len(sub(m, s)), low = len(sub(e, m)), to = sub(target, s);
    var d = Math.min(Math.max(len(to), Math.abs(up - low) + 1e-4), up + low - 1e-4), dir = unit(to);
    var side = unit(sub(pole, mul(dir, dot(pole, dir))));
    var cos = (up * up + d * d - low * low) / (2 * up * d);
    var mid = add(add(s, mul(dir, up * cos)), mul(side, up * Math.sqrt(Math.max(0, 1 - cos * cos))));
    var first = fromTo(sub(m, s), sub(mid, s));
    p.Q[a] = qmul(first, p.Q[a]);
    var second = fromTo(rot(first, sub(e, m)), sub(add(s, mul(dir, d)), mid));
    p.Q[a + 1] = qmul(second, qmul(first, p.Q[a + 1]));
    place(p);
  }

  // ---- takes
  var cache = {};
  function take(name) {
    var t = cache[name];
    if (t) return t;
    var made = window.Looks.takes[name], bytes = atob(made.data);
    var values = new Int16Array(bytes.length / 2);
    for (var i = 0; i < values.length; i++) values[i] = bytes.charCodeAt(2 * i) | (bytes.charCodeAt(2 * i + 1) << 8);
    t = cache[name] = { name: name, meta: made, values: values, step: 3 + 3 * STORED.length };
    t.frames = values.length / t.step;
    return t;
  }

  function stored(t, k) {
    var v = t.values, o = k * t.step, root = [v[o] / 1000, v[o + 1] / 1000, v[o + 2] / 1000], quats = [];
    for (var s = 0; s < STORED.length; s++) {
      var x = v[o + 3 + 3 * s] / 32767, y = v[o + 4 + 3 * s] / 32767, z = v[o + 5 + 3 * s] / 32767;
      quats.push([x, y, z, Math.sqrt(Math.max(0, 1 - x * x - y * y - z * z))]);
    }
    return { root: root, quats: quats };
  }

  // frameAt is where in the take the second s falls: past its end it holds, or, for what goes on (a dance, a wave), it goes back and forth over its end.
  function frameAt(t, s) {
    var f = Math.max(0, s * FPS), last = t.frames - 1;
    if (f <= last) return f;
    var from = t.meta.swing;
    if (from === undefined || from === null) return last;
    var span = last - from, u = (f - last) % (2 * span);
    return u < span ? last - u : from + (u - span);
  }

  function raw(t, s) {
    var f = frameAt(t, s), k = Math.floor(f), u = f - k, a = stored(t, k), b = stored(t, Math.min(t.frames - 1, k + 1));
    var p = { P: [], Q: [] };
    p.P[0] = add(mul(a.root, 1 - u), mul(b.root, u));
    var full = [];
    STORED.forEach(function (j, i) {
      var qa = a.quats[i], qb = b.quats[i], sign = qa[0] * qb[0] + qa[1] * qb[1] + qa[2] * qb[2] + qa[3] * qb[3] < 0 ? -1 : 1;
      var q = [0, 1, 2, 3].map(function (c) { return qa[c] * (1 - u) + qb[c] * sign * u; }), n = Math.hypot(q[0], q[1], q[2], q[3]);
      full[j] = [q[0] / n, q[1] / n, q[2] / n, q[3] / n];
    });
    for (var j = 0; j < 30; j++) p.Q[j] = full[j] || full[PARENTS[j]];
    place(p);
    return p;
  }

  // ---- what is held
  var GUITAR = { roll: Math.PI + 0.45, scale: 0.138 };
  function onGuitar(x, y, z) { // a point of the guitar as it was drawn lying, in metres from its sound hole once it stands and rolls
    var sx = x, sy = -z, c = Math.cos(GUITAR.roll), s = Math.sin(GUITAR.roll);
    return mul([sx * c - sy * s, sx * s + sy * c, y], GUITAR.scale);
  }

  // yawOf is where the chest (or the hips) look, over the floor, from the frames around s: what is held does not shake.
  function frameOf(t, joint, s) {
    var sin = 0, cos = 0, at = [0, 0, 0], n = 0;
    for (var k = -2; k <= 2; k++) {
      var p = raw(t, s + k * 0.08), v = rot(p.Q[joint], [0, 0, 1]), a = Math.atan2(v[0], v[2]);
      sin += Math.sin(a);
      cos += Math.cos(a);
      at = add(at, p.P[joint]);
      n++;
    }
    return { at: mul(at, 1 / n), yaw: Math.atan2(sin, cos) };
  }

  var SIDE = { 11: [1, 0, 0], 17: [-1, 0, 0] };
  function hand(p, arm, wrist, pole, fingers) {
    reach(p, arm, wrist, pole);
    var j = arm + 2;
    if (fingers) {
      p.Q[j] = qmul(fromTo(rot(p.Q[j], SIDE[arm]), fingers), p.Q[j]);
      place(p);
    }
  }

  // HOLDS takes the hands to what is held and gives where it goes: {name (a piece of the kit), at, q, scale}.
  var HOLDS = {
    guitar: function (t, p, s) {
      var f = frameOf(t, 3, s), q = yawQ(f.yaw), hole = add(f.at, rot(q, [-0.055, -0.085, 0.175]));
      var inside = function (v) { return add(hole, rot(q, v)); };
      var neck = inside(onGuitar(-3.7 + 0.45 * Math.sin(2 * Math.PI * 0.4 * s), 0.45, 0));
      hand(p, 11, add(neck, rot(q, [0.012, -0.058, -0.028])), rot(q, [0.5, -1, 0.1]), rot(q, [-0.35, 0.9, 0.25]));
      var pick = add(inside(onGuitar(0.5, 0.62, 0)), rot(q, [0, 0.035 * Math.sin(4 * Math.PI * s), 0]));
      var wrist = add(pick, rot(q, [-0.11, 0.06, 0.028]));
      hand(p, 17, wrist, rot(q, [-1, -0.15, -0.35]), sub(pick, wrist));
      return { name: 'guitar', at: hole, q: q, scale: GUITAR.scale, roll: GUITAR.roll };
    },
    book: function (t, p, s) {
      var f = frameOf(t, 3, s), q = yawQ(f.yaw), mid = add(f.at, rot(q, [0, -0.13, 0.3]));
      [[11, 1], [17, -1]].forEach(function (a) {
        hand(p, a[0], add(mid, rot(q, [a[1] * 0.14, -0.02, -0.02])), rot(q, [a[1], -1, -0.2]), rot(q, [-a[1] * 0.4, 0.2, 1]));
      });
      return { name: 'book', at: add(mid, rot(q, [0, -0.1, 0.05])), q: qmul(yawQ(f.yaw + Math.PI), [Math.sin(-0.28), 0, 0, Math.cos(-0.28)]), scale: 0.19 };
    },
    umbrella: function (t, p, s) {
      var f = frameOf(t, 3, s), q = yawQ(f.yaw), wrist = add(f.at, rot(q, [-0.2, -0.1, 0.24]));
      hand(p, 17, wrist, rot(q, [-0.6, -1, -0.2]), rot(q, [0.3, 0, 1]));
      return { name: 'umbrella', at: add(p.P[19], [0.02, -0.21, 0.03]), q: q, scale: 0.42 };
    },
    candle: function (t, p, s) {
      var f = frameOf(t, 3, s), q = yawQ(f.yaw), wrist = add(f.at, rot(q, [-0.07, -0.13, 0.3]));
      hand(p, 17, wrist, rot(q, [-1, -0.6, -0.2]), rot(q, [0.6, 0, 0.8]));
      return { name: 'candle', at: add(p.P[19], rot(q, [0.04, 0.03, 0.09])), q: q, scale: 0.13 };
    },
    suitcase: function (t, p, s) {
      var f = frameOf(t, 0, s), q = yawQ(f.yaw + Math.PI / 2), h = p.P[19];
      return { name: 'suitcase', at: [h[0], Math.max(0.01, h[1] - 0.5), h[2]], q: q, scale: 0.25 };
    },
    piano: function (t, p, s) {
      var f = frameOf(t, 0, s), q = yawQ(f.yaw), floor = [f.at[0], 0, f.at[2]];
      [[11, 1], [17, -1]].forEach(function (a) {
        var x = a[1] * (0.19 + 0.08 * Math.sin(2.2 * s + a[1])), y = 0.8 + 0.03 * Math.abs(Math.sin(5 * s + a[1] * 1.3));
        hand(p, a[0], add(floor, rot(q, [x, y, 0.36])), rot(q, [a[1], -0.7, -0.6]), rot(q, [0, -0.35, 1]));
      });
      return { name: 'piano', at: add(floor, rot(q, [0, 0, 0.66])), q: yawQ(f.yaw + Math.PI), scale: 0.69 };
    },
    drum: function (t, p, s) {
      var f = frameOf(t, 0, s), q = yawQ(f.yaw), floor = [f.at[0], 0, f.at[2]];
      // with the hands on the skin, which is just under them: with sticks lying on a low drum it read as standing on it
      [[11, 1], [17, -1]].forEach(function (a) {
        var lift = Math.abs(Math.sin(Math.PI * 2 * s + (a[1] > 0 ? 0 : Math.PI / 2)));
        hand(p, a[0], add(floor, rot(q, [a[1] * 0.2, 0.8 + 0.22 * lift, 0.34])), rot(q, [a[1], -1, -0.3]), rot(q, [0, -0.4, 1]));
      });
      return { name: 'drum', at: add(floor, rot(q, [0, 0, 0.72])), q: q, scale: 0.58 };
    },
    table: function (t, p, s) {
      var f = frameOf(t, 0, s), q = yawQ(f.yaw), floor = [f.at[0], 0, f.at[2]];
      hand(p, 17, add(floor, rot(q, [-0.14 + 0.05 * Math.sin(7 * s), 0.79, 0.34 + 0.015 * Math.sin(13 * s)])), rot(q, [-1, -0.4, -0.5]), rot(q, [0.3, -0.2, 1]));
      hand(p, 11, add(floor, rot(q, [0.2, 0.78, 0.32])), rot(q, [1, -0.4, -0.5]), rot(q, [-0.4, -0.1, 1]));
      return { name: 'table', at: add(floor, rot(q, [0, 0, 0.72])), q: q, scale: 0.52 };
    },
    door: function (t) {
      var a = raw(t, 0), v = rot(a.Q[0], [0, 0, 1]), yaw = Math.atan2(v[0], v[2]), q = yawQ(yaw);
      return { name: 'door', at: add([a.P[0][0], 0, a.P[0][2]], rot(q, [0, 0, 0.75])), q: q, scale: 0.88 };
    }
  };
  // HUG is how two who hug stand: face to face, gap metres from hips to hips, the second one side metres farther from who looks, its head beside
  // the other one's; from and to are the seconds in which the arms go round. Both do the same take, one as the other turned half round, so each
  // knows where the back of the other is without asking. The first takes the other by the shoulders, the second round the waist: no arm crosses another.
  // The take goes on leaning, which would take each head past the other: of two who hug it stops at hold, and from then on they only breathe.
  var HUG = { gap: 0.54, side: 0.16, from: 0.9, to: 2.1, hold: 2 };
  function embrace(p, meta, first, s) {
    var u = Math.min(1, Math.max(0, (s - HUG.from) / (HUG.to - HUG.from))), w = u * u * (3 - 2 * u);
    if (w <= 0) return;
    var yaw = (meta.yaw || 0) * DEG, ahead = [Math.sin(yaw), 0, Math.cos(yaw)], left = [Math.cos(yaw), 0, -Math.sin(yaw)];
    var mix = function (a, b, k) { return add(mul(a, 1 - k), mul(b, k)); };
    // back is a point of the back of the other one, over from its spine towards my left, high up its spine from the joint of the waist (0) to
    // that of the neck (1); out is how far behind its spine the wrist is
    var spine = mix(p.P[2], p.P[4], 0);
    var back = function (high, over, out) {
      var mine = mix(p.P[2], p.P[4], high);
      var fwd = HUG.gap - dot(mine, ahead) + out, lat = HUG.side - dot(mine, left) + over;
      return add(add(mul(ahead, fwd), mul(left, lat)), [0, mine[1], 0]);
    };
    [[17, -1], [11, 1]].forEach(function (a) { // the right one, then the left one
      var arm = a[0], way = a[1];
      var goal = first ? back(way < 0 ? 0.86 : 0.98, way * 0.11, 0.135) : back(way < 0 ? 0.22 : 0.36, way * 0.12, 0.13);
      var elbow = sub(p.P[arm + 1], p.P[arm]);
      var pole = add(mul(left, way), [0, first ? -0.15 : -0.7, 0]);
      hand(p, arm, mix(p.P[arm + 2], goal, w), mix(unit(elbow), unit(pole), w), mix(unit(rot(p.Q[arm + 2], SIDE[arm])), unit(add(mul(left, -way), mul(ahead, -0.15))), w));
    });
  }

  var HELD = ['guitar', 'piano', 'drum', 'table', 'door', 'book', 'umbrella', 'suitcase', 'candle', 'chair'];

  // make is a figure of a scene: o is what look.shape was given ({does, with, faces}).
  function make(o) {
    var does = o.does === undefined || o.does === null ? 'wait' : String(o.does).toLowerCase();
    if (!window.Looks.takes[does]) {
      window.Looks.warn('the figure cannot "' + o.does + '": it waits');
      does = 'wait';
    }
    var t = take(does), meta = t.meta, FACES = { front: 0, left: -75, right: 75, back: 180 };
    var toFace = function (way) { return FACES[way] !== undefined ? (FACES[way] - (meta.yaw || 0)) * DEG : 0; };
    var turn = o.faces !== undefined ? toFace(o.faces) : 0;
    var shift = [0, 0, 0];
    var pair = null; // 'first' or 'second' of two who hug
    // hug makes it one of two who hug: it looks at the other one, whatever was said of where it looks
    var hug = function (which) {
      if (does !== 'hug' || !which) return;
      pair = which;
      turn = toFace(which === 'first' ? 'right' : 'left') + (which === 'first' ? 15 : -15) * DEG; // in profile, not three quarters
    };
    hug(o.hug);
    var grip = meta.grip || null;
    if (o['with'] !== undefined && o['with'] !== null) {
      var asked = String(o['with']).toLowerCase();
      if (HELD.indexOf(asked) < 0) window.Looks.warn('the figure cannot hold "' + o['with'] + '": it holds nothing');
      else if (asked !== 'chair') grip = asked;
    }
    var lean = (o.lean || 0) * DEG; // the whole of it, on its feet, against what it leans on
    var turned = function (v) { return add(rot(leanQ(lean), rot(yawQ(turn), v)), shift); };
    var turnedQ = function (q) { return qmul(leanQ(lean), qmul(yawQ(turn), q)); };
    var seat = meta.seat;
    var yawOfQ = function (q) { var v = rot(q, [0, 0, 1]); return Math.atan2(v[0], v[2]); };
    var held = function (p, s) {
      var out = [];
      if (grip && HOLDS[grip]) out.push(HOLDS[grip](t, p, s));
      if (seat) out.push({ name: 'chair', at: [seat.x, 0, seat.z], q: yawQ(seat.yaw), scale: seat.scale });
      return out;
    };
    var end = (t.frames - 1) / FPS;
    // pose is the take at the second s, the arms round the other one when it is one of two who hug
    var pose = function (s) {
      var p = raw(t, pair && s > HUG.hold ? HUG.hold + 0.12 * Math.sin((s - HUG.hold) * 1.6) : s);
      if (pair && !grip) embrace(p, meta, pair === 'first', s);
      return p;
    };
    // anchored to a place of a set: what it uses (the chair, the piano, the door) goes where the set has it, and the figure with it
    if (o.anchor) {
      var use = held(raw(t, end), end).filter(function (h) { return h.name === o.anchor.prop; })[0];
      if (use) {
        if (o.anchor.yaw !== undefined && o.anchor.yaw !== null) turn = o.anchor.yaw * DEG - yawOfQ(use.q);
        var moved = rot(yawQ(turn), use.at);
        shift = [o.anchor.x - moved[0], 0, o.anchor.z - moved[2]];
      } else shift = [o.anchor.x, 0, o.anchor.z];
    }
    // on a bed: along it, the hips over its middle and the body on top
    if (o.lie) {
      var last = raw(t, end), axis = sub(last.P[6], last.P[0]);
      turn = o.lie.yaw * DEG - Math.atan2(axis[0], axis[2]);
      var hips = rot(yawQ(turn), last.P[0]);
      shift = [o.lie.x - hips[0], o.lie.top + 0.1 - hips[1], o.lie.z - hips[2]];
    }
    // box is what the whole body takes at the second s: [lowest, highest] of x, y and z
    var box = function (s) {
      var b = [[1e9, -1e9], [1e9, -1e9], [1e9, -1e9]];
      pose(s).P.forEach(function (p) {
        var v = turned(p);
        for (var a = 0; a < 3; a++) b[a] = [Math.min(b[a][0], v[a]), Math.max(b[a][1], v[a])];
      });
      return b;
    };
    var written = does.indexOf('mine:') === 0; // a movement of the person: what it takes is not known beforehand
    return {
      does: does, grip: grip, written: written,
      // crosses says that the movement goes across the whole set
      crosses: !!meta.cross,
      // middle is how high the middle of all it does stands, over a scene of so many seconds: where the camera of a movement of the person looks
      middle: function (seconds) {
        var lo = 1e9, hi = -1e9;
        for (var s = 0; s <= seconds; s += 0.2) {
          var y = box(s)[1];
          lo = Math.min(lo, y[0]);
          hi = Math.max(hi, y[1]);
        }
        return Math.max(0.45, Math.min(1.1, (lo + hi) / 2));
      },
      hug: hug,
      // shift moves the whole figure over the floor
      shift: function (x, z) { shift = [x, 0, z]; },
      // move puts it that much further over the floor, from where it is
      move: function (x, z) { shift = [shift[0] + x, shift[1], shift[2] + z]; },
      // at gives the pose at the second s: {P, Q, held: [{name, at, q, scale}]}.
      at: function (s) {
        var p = pose(s), has = held(p, s);
        return {
          P: p.P.map(turned), Q: p.Q.map(turnedQ),
          held: has.map(function (h) { return { name: h.name, at: turned(h.at), q: turnedQ(h.q), scale: h.scale, roll: h.roll }; })
        };
      },
      // where the hips are over the floor, followed softly: what the camera of a scene goes after. Of a movement of the person, the middle of the
      // body: lying down, the hips are not it
      follow: function (s) {
        var x = 0, z = 0, n = 0;
        for (var k = -4; k <= 4; k++) {
          var v;
          if (written) {
            var b = box(Math.max(0, s + k * 0.15));
            v = [(b[0][0] + b[0][1]) / 2, 0, (b[2][0] + b[2][1]) / 2];
          } else v = turned(stored(t, Math.round(frameAt(t, Math.max(0, s + k * 0.15)))).root);
          x += v[0];
          z += v[2];
          n++;
        }
        return [x / n, z / n];
      }
    };
  }

  // ---- the pieces of a figure as flat shapes, for the look that draws with lines: {pts, depth?, accent} closed polygons in the place of the figure.
  function hull(pts) { // the outline of points as they are seen from the front (x, y), each keeping its depth
    var p = pts.slice().sort(function (a, b) { return a[0] - b[0] || a[1] - b[1]; });
    var turn = function (o, a, b) { return (a[0] - o[0]) * (b[1] - o[1]) - (a[1] - o[1]) * (b[0] - o[0]); };
    var half = function (list) {
      var out = [];
      list.forEach(function (q) {
        while (out.length > 1 && turn(out[out.length - 2], out[out.length - 1], q) <= 0) out.pop();
        out.push(q);
      });
      out.pop();
      return out;
    };
    return half(p).concat(half(p.slice().reverse()));
  }
  // the boxes of the pieces of the kit of the miniature: [x, y, z, wide, tall, deep] in their own units
  var BOXES = {
    chair: [[0, 0.95, 0, 1.1, 0.14, 1], [-0.45, 0.47, 0.4, 0.12, 0.95, 0.12], [0.45, 0.47, 0.4, 0.12, 0.95, 0.12], [-0.45, 1.05, -0.4, 0.12, 2.1, 0.12],
      [0.45, 1.05, -0.4, 0.12, 2.1, 0.12], [0, 1.75, -0.4, 1, 0.5, 0.08]],
    piano: [[0, 1, -0.2, 2.6, 2, 0.6], [0, 2.05, -0.18, 2.75, 0.14, 0.75], [0, 0.98, 0.3, 2.6, 0.18, 0.55], [-1.18, 0.45, 0.48, 0.14, 0.9, 0.14], [1.18, 0.45, 0.48, 0.14, 0.9, 0.14]],
    table: [[0, 1.3, 0, 2.4, 0.16, 1.2], [-1, 0.62, -0.45, 0.14, 1.24, 0.14], [1, 0.62, -0.45, 0.14, 1.24, 0.14], [-1, 0.62, 0.45, 0.14, 1.24, 0.14], [1, 0.62, 0.45, 0.14, 1.24, 0.14]],
    door: [[-0.65, 1.15, 0, 0.14, 2.3, 0.3], [0.65, 1.15, 0, 0.14, 2.3, 0.3], [0, 2.37, 0, 1.44, 0.14, 0.3]],
    suitcase: [[0, 0.82, 0, 2.2, 1.45, 0.65], [0, 1.72, 0, 0.6, 0.3, 0.1]],
    book: [[-0.56, 0.82, -0.05, 1.1, 1.55, 0.12], [0.56, 0.82, -0.05, 1.1, 1.55, 0.12]],
    candle: [[0, 0.06, 0, 1.2, 0.12, 1.2], [0, 0.87, 0, 0.54, 1.5, 0.54]]
  };
  function solids(h) {
    var at = function (x, y, z) { return add(h.at, rot(h.q, mul([x, y, z], h.scale))); };
    var out = [], ring = function (r, y, x, z) {
      var pts = [];
      for (var i = 0; i < 20; i++) pts.push(at((x || 0) + r * Math.cos(i * Math.PI / 10), y, (z || 0) + r * Math.sin(i * Math.PI / 10)));
      return pts;
    };
    (BOXES[h.name] || []).forEach(function (b) {
      var pts = [];
      for (var i = 0; i < 8; i++) pts.push(at(b[0] + (i & 1 ? 0.5 : -0.5) * b[3], b[1] + (i & 2 ? 0.5 : -0.5) * b[4], b[2] + (i & 4 ? 0.5 : -0.5) * b[5]));
      out.push({ pts: hull(pts) });
    });
    if (h.name === 'candle') out.push({ pts: [at(0, 1.7, 0), at(0.22, 2, 0), at(0, 2.4, 0), at(-0.22, 2, 0)], accent: true });
    if (h.name === 'drum') {
      out.push({ pts: hull(ring(1, 0.1).concat(ring(1, 1.2))) });
      out.push({ pts: ring(0.93, 1.23) });
    }
    if (h.name === 'umbrella') {
      var dome = [];
      for (var i = 0; i <= 10; i++) { var a = Math.PI * i / 10; dome.push(at(-1.15 * Math.cos(a), 1.55 + 0.95 * Math.sin(a), 0)); }
      out.push({ pts: [at(-0.04, 0.3, 0), at(0.04, 0.3, 0), at(0.04, 1.6, 0), at(-0.04, 1.6, 0)] }, { pts: dome, accent: true });
    }
    if (h.name === 'guitar') {
      var lying = function (x, y, z) { return add(h.at, rot(h.q, onGuitar(x * 0.06, y, z * 0.06))); };
      out.push({ pts: [[-20, 0], [-18, 13], [-8, 19], [3, 15], [11, 17], [16, 24], [26, 24], [35, 12], [36, 0], [35, -12], [26, -24], [16, -24], [11, -17], [3, -15], [-8, -19], [-18, -13]]
        .map(function (q) { return lying(q[0], 0.4, q[1]); }) });
      out.push({ pts: [lying(-66, 0.45, -4), lying(-12, 0.45, -4), lying(-12, 0.45, 4), lying(-66, 0.45, 4)] });
      out.push({ pts: [lying(-84, 0.45, -7), lying(-66, 0.45, -5), lying(-66, 0.45, 5), lying(-84, 0.45, 7)] });
      var hole = [];
      for (var k = 0; k < 14; k++) hole.push(lying(8 * Math.cos(k * Math.PI / 7), 0.5, 8 * Math.sin(k * Math.PI / 7)));
      out.push({ pts: hole });
    }
    return out;
  }

  // pointOn gives the point (x, y, z) of a held thing, in the measures its solids are written in, where it is in the place of the figure: for a
  // look that draws more on it. A guitar is written lying, as it was drawn.
  function pointOn(h) {
    return function (x, y, z) {
      return add(h.at, rot(h.q, h.name === 'guitar' ? onGuitar(x * 0.06, y, z * 0.06) : mul([x, y, z], h.scale)));
    };
  }

  // TALLNESS is how tall a piece of the kit is beside the figure, in metres; what is not here is a small thing of half a metre.
  var TALLNESS = { house: 3, building: 4, tree: 3, streetlamp: 2.9, lighthouse: 4, mountain: 3.6, door: 2.1, window: 1.5, car: 1.45, bus: 2.9, train: 2.2, boat: 2.6, rowboat: 0.9,
    plane: 1.2, bicycle: 1.05, bridge: 1.6, island: 1.6, bed: 0.8, table: 0.8, desk: 0.78, sofa: 0.85, chair: 0.95, piano: 1.45, drum: 0.7, ladder: 2.2, fence: 0.9, umbrella: 1.1,
    suitcase: 0.55, balloon: 1.6, frame: 0.8, clock: 1.1, sun: 1.9, moon: 1.3, star: 1.1, cloud: 1.4, rain: 1.8, wave: 1, fire: 0.8, flower: 0.6, rose: 0.6, heart: 0.8,
    record: 0.6, banknote: 0.4, coins: 0.35, coat: 1.7, mirror: 1.7, lantern: 1.8, shoes: 0.3, globe: 0.8, guitar: 1.05, note: 0.7, leaf: 0.5, microphone: 1.4, radio: 0.45, phone: 0.35, path: 0.3, anchor: 0.9 };

  window.Looks.figure = { make: make, HUG: HUG, TALL: TALL, tallness: function (name) { return TALLNESS[name] || 0.5; }, parents: PARENTS, offsets: OFFSETS, rot: rot, holds: HELD, solids: solids, pointOn: pointOn };
})();
