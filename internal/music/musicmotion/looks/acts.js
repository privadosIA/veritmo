// What a thing does in its scene besides standing there (acts.go names them): how each movement goes in time. The kits only say how it looks in their
// drawing. The same moment gives the same picture.
(function () {
  var sin = Math.sin, abs = Math.abs, exp = Math.exp, PI = Math.PI;
  var clamp = function (v) { return Math.max(0, Math.min(1, v)); };
  var ease = function (v) { v = clamp(v); return v < 0.5 ? 2 * v * v : 1 - Math.pow(-2 * v + 2, 2) / 2; };
  var grown = function (p) { return p <= 0 ? 0 : p >= 1 ? 1 : 1 + 2.2 * Math.pow(p - 1, 3) + 1.2 * Math.pow(p - 1, 2); };
  var vehicles = { car: true, train: true, bus: true, boat: true };
  // a light that comes on or goes out does not do it at once
  var stutter = function (u) { return sin(u * 61) > 0.2 ? 1 : 0; };

  // phase is how far t is from one beat to the next, 0 to 1; with no beats to go by, half a second is one.
  function phase(beats, t) {
    var last = 0, next = null;
    for (var i = 0; i < (beats || []).length; i++) {
      if (beats[i] <= t) last = beats[i];
      else { next = beats[i]; break; }
    }
    return next === null ? (t * 2) % 1 : clamp((t - last) / (next - last));
  }

  // BEGINS is when an act that no word names begins: with the scene, but late enough to be seen beginning.
  var BEGINS = 0.6;
  // moving are the acts that carry the whole piece: a piece the figure is using does none of them.
  var MOVING = { appears: true, grows: true, spins: true, jumps: true, floats: true, falls: true, leaves: true, crosses: true, stops: true, escapes: true };

  // acted is where a piece is in its act at t. said is when the word that names it is sung (0 when none does) and o has the beat (0 to 1), the length of
  // the scene and whether the figure is using the piece. It gives:
  //   k, x, y     how many times larger it is, and how far it has moved, in its own widths and heights (y up)
  //   turn, lean  how much it has turned on itself (in full turns) and how far it has fallen on its side (degrees)
  //   out         how much of the way out of the frame it has gone
  //   drive       how much of the way it still has to drive to its place; across how much of the way across it has gone
  //   light       how much it is lit, 0 to 1; null when the act has nothing to do with light
  //   open        how much it is open, 0 to 1; null when it does not open
  //   hands       the turns of the long hand of a clock; null for what is no clock
  //   spin        the turns of a disc; broken how much it has come apart; shown false before it appears
  function acted(piece, act, t, said, o) {
    var start = Math.max(said || 0, BEGINS), u = t - start, on = u >= 0;
    var a = { piece: piece, act: act, u: u, k: 1, x: 0, y: 0, turn: 0, lean: 0, out: 0, drive: 0, across: null, light: null, dusk: 0, open: null, hands: null, spin: null, broken: 0, shown: true };
    if (o.used && MOVING[act] && !(piece === 'record' && act === 'spins')) return a;
    switch (act) {
      case 'appears':
        a.shown = on;
        a.k = grown(u / 0.6);
        break;
      case 'grows':
        a.k = 1 + 0.45 * ease(u / 1.2);
        break;
      case 'spins':
        if (piece === 'record') a.spin = on ? u * 1.4 : 0;
        else a.turn = on ? u / 1.6 : 0;
        break;
      case 'jumps':
        a.y = on ? 0.32 * sin(PI * phase(o.beats, t)) : 0;
        break;
      case 'floats':
        a.y = ease(u / 1.4) * (0.24 + 0.05 * sin(u * 2.2));
        a.x = ease(u / 1.4) * 0.05 * sin(u * 1.3);
        break;
      case 'falls':
        a.lean = u < 0.8 ? 90 * Math.pow(clamp(u / 0.8), 2) : 90 - 9 * abs(sin((u - 0.8) * 11)) * exp(-(u - 0.8) * 5);
        break;
      case 'leaves':
        a.out = Math.pow(clamp(u / 2.4), 2);
        break;
      case 'crosses':
        a.across = ease(u / Math.max(1.5, Math.min(3.6, o.duration - start)));
        break;
      case 'stops':
        if (vehicles[piece]) {
          var rest = 1 - clamp(t / (start + 0.4));
          a.drive = rest * rest;
        } else a.hands = on ? start / 2.4 + 0.07 * (1 - exp(-u * 8)) : t / 2.4;
        break;
      case 'runs':
        a.hands = on ? start / 2.4 + u / 1.1 : t / 2.4;
        break;
      case 'runs-back':
        a.hands = on ? start / 2.4 - u / 1.3 : t / 2.4;
        break;
      case 'goes-on':
      case 'is-lit':
        a.light = !on ? 0 : u < 0.4 ? stutter(u) : 1;
        break;
      case 'goes-out':
        a.light = !on ? 1 : u < 0.4 ? stutter(u) : 0;
        break;
      case 'flickers':
        a.light = !on || sin(u * 13) + sin(u * 29) + sin(u * 47) > -0.4 ? 1 : 0.05;
        break;
      case 'opens':
        a.open = ease(u / 1.1);
        break;
      case 'closes':
        a.open = 1 - ease(u / 1.1);
        break;
      case 'beats':
        // a song with no beats found still has a heart that beats
        a.k = 1 + 0.26 * (o.beats && o.beats.length ? o.beat : exp(-3.5 * phase(null, t)));
        break;
      case 'breaks':
        a.broken = ease(u / 0.45);
        break;
      case 'escapes':
        a.y = on ? 0.55 * Math.pow(u, 1.7) : 0;
        a.x = on ? 0.14 * sin(u * 3.1) : 0;
        break;
    }
    // where there is light the scene loses some while a lamp does something, from just before, or it would not be noticed
    if (a.light !== null) a.dusk = ease((u + 0.5) / 0.6);
    return a;
  }

  // dims is how much of that loss each light of the day takes: what is already dark does not need it
  Looks.dims = function (light) { return light === 'night' ? 0 : light === 'rain' || light === 'dawn' ? 0.6 : 1; };
  Looks.acted = acted;
})();
