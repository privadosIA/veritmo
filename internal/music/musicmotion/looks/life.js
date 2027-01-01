// What each piece of the miniature does on its own. A gesture moves the body of the piece, or the parts its maker named (userData.part), for the moment t of
// the scene: the same moment gives the same picture. o has the beat (0 to 1), the number of the bar and the length of the scene. Units are those of the maker.
(function () {
  var sin = Math.sin, cos = Math.cos, PI = Math.PI;

  // parts gives the parts of a body with a name, each with where it was made.
  function parts(body, name) {
    var out = [];
    body.traverse(function (n) {
      if (n.userData.part !== name) return;
      if (!n.userData.base) n.userData.base = { p: n.position.clone(), r: n.rotation.clone(), s: n.scale.clone(), m: n.material };
      out.push(n);
    });
    return out;
  }
  var each = function (body, name, f) { parts(body, name).forEach(function (n, i) { f(n, n.userData.base, i); }); };

  var advance = function (far) { return function (b, t, o) { b.position.x = (t / o.duration - 0.5) * far; b.position.y = Math.abs(sin(t * 11)) * 0.025; }; };
  var sway = function (angle, speed) { return function (b, t) { b.rotation.z = sin(t * speed) * angle; }; };
  var hang = function (angle, speed) { return function (b, t) { b.rotation.z = sin(t * speed) * angle; b.position.y = sin(t * speed * 2) * 0.03; }; };
  var float = function (high, speed) { return function (b, t) { b.position.y = sin(t * speed) * high; b.position.x = sin(t * speed * 0.6) * high * 0.8; }; };
  var bounce = function (high) { return function (b, t, o) { b.scale.set(1 + o.beat * 0.05, 1 - o.beat * high, 1 + o.beat * 0.05); }; };
  var flicker = function (b, t) {
    each(b, 'flame', function (n, base, i) {
      var k = 1 + 0.16 * sin(t * 17 + i * 2.1) + 0.09 * sin(t * 31 + i);
      n.scale.set(base.s.x * (2 - k), base.s.y * k, base.s.z);
      n.position.x = base.p.x + sin(t * 13 + i) * 0.015;
    });
  };
  // windows come on and go off with the bars; not while something in the scene is doing something (o.still): then nothing of light moves on its own
  var windows = function (b, t, o) {
    if (o.still) return;
    each(b, 'window', function (n, base, i) { n.material = (o.bar * 5 + i * 7) % 4 < 2 ? n.userData.lit : n.userData.dark; });
  };
  var spin = function (name, speed) { return function (b, t) { each(b, name, function (n, base) { n.rotation.z = base.r.z - t * speed; }); }; };

  Looks.life = {
    // a figure does the movement of its take
    figure: function (body, t) { body.userData.play(t); },
    house: function (b, t, o) { if (!o.still) each(b, 'window', function (n) { n.material.emissiveIntensity = 0.6 + (o.bar % 2) * 1.1 + o.beat * 0.6; }); },
    building: windows,
    window: function (b, t, o) { if (o.still) return; windows(b, t, o); each(b, 'curtain', function (n, base, i) { n.scale.x = base.s.x * (1 + 0.22 * sin(t * 2.3 + i * 1.7)); }); },
    frame: sway(0.05, 2.2),
    page: function (b, t) { b.rotation.x = -0.05 - Math.max(0, sin(t * 2.6)) * 0.12; b.rotation.z = sin(t * 4.1) * 0.025; },
    clock: function (b, t) { each(b, 'hand', function (n, base, i) { n.rotation.z = base.r.z - t * (i ? 4.2 : 0.55); }); },
    leaf: hang(0.22, 2.4),
    note: float(0.18, 3.1),
    guitar: function (b, t, o) { b.rotation.z = sin(t * 1.9) * 0.05; b.position.x = sin(t * 60) * 0.012 * o.beat; },
    tree: sway(0.07, 1.7),
    sun: function (b, t, o) { each(b, 'ball', function (n, base) { n.scale.copy(base.s).multiplyScalar(1 + o.beat * 0.12); n.material.emissiveIntensity = 1 + o.beat; }); },
    car: function (b, t, o) { advance(2.2)(b, t, o); spin('wheel', 9)(b, t); },
    train: function (b, t, o) {
      advance(2.4)(b, t, o);
      spin('wheel', 7)(b, t);
      each(b, 'smoke', function (n, base, i) {
        var p = (t * 0.7 + i / 3) % 1;
        n.position.set(base.p.x - p * 0.9, base.p.y + p * 1.1, base.p.z);
        n.scale.setScalar(0.5 + p);
      });
    },
    boat: function (b, t) { b.rotation.z = sin(t * 2.1) * 0.09; b.position.y = sin(t * 4.2) * 0.04; },
    heart: function (b, t, o) { var k = 1 + o.beat * 0.16; b.scale.set(k, k, k); },
    moon: hang(0.14, 1.5),
    star: function (b, t, o) { b.rotation.y = sin(t * 1.8) * 0.5; var k = 1 + o.beat * 0.1; b.scale.set(k, k, k); },
    door: function (b, t) { each(b, 'leaf', function (n, base) { n.rotation.y = base.r.y - 0.45 * (0.5 - 0.5 * cos(t * 1.9)); }); },
    bridge: function (b, t, o) { each(b, 'walker', function (n, base) { n.position.x = -1.7 + ((t / o.duration) % 1) * 3.4; n.position.y = base.p.y + 0.36 * (1 - Math.pow(n.position.x / 2, 2)) + Math.abs(sin(t * 8)) * 0.05; }); },
    bird: function (b, t) {
      var p = (t * 1.35) % 1;
      b.position.y = p < 0.45 ? sin(p / 0.45 * PI) * 0.35 : 0;
      each(b, 'wing', function (n, base) { n.rotation.x = base.r.x + (p < 0.45 ? sin(t * 30) * 0.5 : 0); });
    },
    umbrella: hang(0.16, 2),
    chair: function (b, t) { b.rotation.x = sin(t * 2.4) * 0.07; },
    flower: sway(0.11, 2.3),
    rose: sway(0.08, 1.9),
    cloud: float(0.14, 1.4),
    rain: function (b, t) {
      each(b, 'drop', function (n, base) {
        var p = (t * 1.1 + base.p.x * 0.7 + 3) % 1;
        n.position.y = 1.55 - p * 1.45 + (base.p.y - n.userData.centre);
      });
      b.children.forEach(function (n) { if (n.userData.part === 'string') n.visible = false; });
    },
    mountain: function (b, t, o) { each(b, 'cloud', function (n, base) { n.position.x = -1.6 + ((t / o.duration + 0.15) % 1) * 3.2; }); },
    wave: function (b, t) {
      each(b, 'crest', function (n, base, i) { n.position.x = base.p.x + sin(t * 2.6 + i * 2) * 0.22; n.position.y = base.p.y + cos(t * 2.6 + i * 2) * 0.07; });
    },
    island: function (b, t) { each(b, 'palm', function (n, base, i) { n.rotation.z = base.r.z + sin(t * 2.4 + i) * 0.12; }); },
    lighthouse: function (b, t) { each(b, 'beam', function (n) { n.rotation.y = t * 2.2; }); },
    fire: flicker,
    candle: flicker,
    streetlamp: function (b, t, o) { if (!o.still) each(b, 'lamp', function (n) { n.material.emissiveIntensity = 0.7 + o.beat * 1.4 + 0.15 * sin(t * 23); }); },
    bed: function (b, t) { each(b, 'blanket', function (n, base) { n.scale.y = base.s.y * (1 + 0.5 * (0.5 - 0.5 * cos(t * 2))); }); },
    table: sway(0.015, 3),
    glass: function (b, t, o) { b.rotation.z = sin(t * 3.2) * 0.04; each(b, 'wine', function (n, base) { n.rotation.z = -b.rotation.z * 2.5; }); },
    bottle: sway(0.06, 2.7),
    cup: function (b, t) {
      each(b, 'steam', function (n, base, i) {
        var p = (t * 0.55 + i / 6) % 1;
        n.position.set(base.p.x + sin(t * 3 + i) * 0.07, 1.2 + p * 0.85, base.p.z);
        n.scale.setScalar(1.3 - p);
      });
    },
    letter: function (b, t) { b.position.y = Math.abs(sin(t * 2.2)) * 0.2; b.rotation.z = sin(t * 2.2) * 0.07; },
    book: function (b, t) { each(b, 'side', function (n, base) { n.rotation.y = base.r.y * (1 + 0.6 * sin(t * 2)); }); },
    key: function (b, t) { b.rotation.y = sin(t * 1.7) * 0.8; b.position.y = Math.abs(sin(t * 1.7)) * 0.08; },
    lock: function (b, t) { var p = (t * 0.6) % 1; each(b, 'shackle', function (n, base) { n.position.y = base.p.y + (p > 0.5 ? sin((p - 0.5) * 2 * PI) * 0.2 : 0); }); },
    phone: function (b, t) {
      var p = (t * 0.9) % 1, k = p < 0.45 ? sin(p / 0.45 * PI) : 0;
      b.position.x = sin(t * 75) * 0.07 * k;
      each(b, 'grip', function (n, base) { n.position.y = base.p.y + Math.abs(sin(t * 38)) * 0.12 * k; });
    },
    radio: bounce(0.09),
    microphone: function (b, t, o) { b.rotation.z = sin(t * 2.2) * 0.07; var k = 1 + o.beat * 0.05; b.scale.set(k, k, k); },
    piano: function (b, t) { each(b, 'key', function (n, base, i) { n.position.y = base.p.y - (Math.floor(t * 7 + i * 5) % 9 === 0 ? 0.07 : 0); }); },
    drum: function (b, t, o) { bounce(0.1)(b, t, o); each(b, 'stick', function (n, base, i) { n.position.y = base.p.y + 0.2 * (1 - o.beat) * (i ? 1 : 0.6); }); },
    suitcase: function (b, t) { b.position.y = Math.max(0, sin(t * 4)) * 0.14; b.rotation.z = sin(t * 2) * 0.05; },
    plane: function (b, t, o) { advance(2)(b, t, o); b.position.y = sin(t * 2.3) * 0.18; b.rotation.z = sin(t * 1.7) * 0.07; },
    bicycle: function (b, t, o) { advance(1.8)(b, t, o); spin('wheel', 7)(b, t); },
    rowboat: function (b, t) { b.rotation.z = sin(t * 2) * 0.1; b.position.y = sin(t * 4) * 0.05; },
    anchor: hang(0.13, 1.8),
    ladder: sway(0.035, 2.2),
    path: function (b, t) { each(b, 'stone', function (n, base, i) { n.position.y = base.p.y + Math.max(0, sin(t * 4 - i * 1.1)) * 0.1; }); },
    fence: function (b, t) { each(b, 'picket', function (n, base, i) { n.rotation.z = base.r.z + sin(t * 3 - i * 0.8) * 0.05; }); },
    crown: function (b, t) { b.rotation.y = t * 0.9; },
    ring: function (b, t) { b.rotation.y = sin(t * 1.6) * 0.9; each(b, 'stone', function (n) { n.rotation.y = t * 3; }); },
    balloon: float(0.22, 1.9),
    record: function (b, t) { each(b, 'disc', function (n) { n.rotation.z = -t * 2.6; }); },
    banknote: function (b, t) { each(b, 'note', function (n, base) { n.rotation.z = sin(t * 2.3) * 0.08; }); },
    coins: function (b, t) { each(b, 'coin', function (n) { n.rotation.y = sin(t * 2.1) * 0.9; }); },
    coat: function (b, t) { each(b, 'coat', function (n) { n.rotation.z = sin(t * 1.7) * 0.06; }); },
    mirror: function (b, t) { each(b, 'shine', function (n, base) { n.position.x = base.p.x + sin(t * 1.3) * 0.28; }); },
    lantern: function (b, t, o) { each(b, 'lantern', function (n) { n.rotation.z = sin(t * 2.2) * 0.14; }); },
    shoes: function (b, t) { each(b, 'shoe', function (n, base, i) { n.position.y = Math.max(0, sin(t * 4 + i * Math.PI)) * 0.16; }); },
    globe: function (b, t) { each(b, 'earth', function (n) { n.rotation.y = t * 0.9; }); },
    butterfly: function (b, t) { each(b, 'wing', function (n, base, i) { n.rotation.y = base.r.y * (1 + 2.4 * Math.abs(sin(t * 7))); }); b.position.y = sin(t * 2.6) * 0.15; }
  };
})();
