// The sets of a film: whole places that the kit puts, with their ground, their back and their fixed pieces, the same for both looks. A set is laid
// out in metres (a figure is 1.72 tall), x to the right, z towards who looks. This file says where things go and how the camera sees them, with no
// drawing: each look draws it its way, and the dry run of a film gets the same answers.
(function () {
  // fixtures: p the piece, x z, m its height, yaw degrees, y how high it stands, use what a figure can do with it
  var SETS = {
    street: { ground: 'street', back: 'city', stations: [[0, 0], [1.5, 0.2], [-1.4, 0.2]], fixed: [
      { p: 'building', x: -4.3, z: -3.4, m: 4.2 }, { p: 'building', x: -1.9, z: -4.6, m: 3.4 }, { p: 'house', x: 3.3, z: -3.2, m: 3 },
      { p: 'streetlamp', x: -2.1, z: -1.5, m: 2.9 }, { p: 'streetlamp', x: 2.2, z: -1.7, m: 2.9 }, { p: 'car', x: 4.8, z: -0.9, m: 1.45, yaw: -12 }] },
    room: { ground: 'boards', back: 'wall', wall: 0xc9b493, stations: [[0.1, 0.1], [-0.7, 0.3], [0.9, 0.3]], fixed: [
      { p: 'bed', x: -2.2, z: -1.5, m: 0.85, use: 'bed' }, { p: 'window', x: 0.1, z: -2.85, m: 1.45, y: 0.95 },
      { p: 'table', x: 2.3, z: -1.7, m: 0.78, use: 'table' }, { p: 'chair', x: 1.45, z: -1.35, m: 0.95, yaw: 35, use: 'chair' },
      { p: 'door', x: 3.2, z: -2.0, m: 2.1, yaw: -130, use: 'door' }, { p: 'frame', x: -1.35, z: -2.9, m: 0.6, y: 1.55 }, { p: 'lantern', x: -3.6, z: -2.4, m: 1.8 }] },
    studio: { ground: 'boards', back: 'wall', wall: 0x8b7d9b, stations: [[0, 0.1], [1.0, 0.3], [-0.8, 0.3]], fixed: [
      { p: 'piano', x: -2.0, z: -1.6, m: 1.45, yaw: -68, use: 'piano' }, { p: 'microphone', x: 0.9, z: -1.6, m: 1.45 },
      { p: 'guitar', x: 2.1, z: -1.9, m: 1.05, use: 'guitar' }, { p: 'drum', x: 3.0, z: -1.2, m: 0.7, use: 'drum' },
      { p: 'record', x: -0.4, z: -2.9, m: 0.55, y: 1.55 }, { p: 'frame', x: 1.55, z: -2.9, m: 0.6, y: 1.45 },
      { p: 'table', x: 0.1, z: -2.6, m: 0.7 }, { p: 'radio', x: 0.1, z: -2.55, m: 0.36, y: 0.72 }] },
    field: { ground: 'grass', back: 'sky', stations: [[0, 0], [1.5, 0.1], [-1.5, 0.1]], fixed: [
      { p: 'tree', x: -3.0, z: -2.2, m: 3.2 }, { p: 'tree', x: 3.7, z: -3.3, m: 3.7 }, { p: 'tree', x: -5.6, z: -4.8, m: 3.1 },
      { p: 'mountain', x: -2.2, z: -11, m: 4.4 }, { p: 'mountain', x: 4.6, z: -12, m: 5.2 }, { p: 'fence', x: 1.5, z: -2.7, m: 0.85 },
      { p: 'fence', x: 2.7, z: -2.7, m: 0.85 }, { p: 'flower', x: -1.7, z: -1.3, m: 0.5 }, { p: 'flower', x: 2.3, z: -1.0, m: 0.42 },
      { p: 'flower', x: -2.6, z: -0.6, m: 0.36 }] },
    beach: { ground: 'sand', back: 'sea', stations: [[0, 0], [1.4, 0.1], [-1.2, 0.2]], fixed: [
      { p: 'umbrella', x: -2.4, z: -1.5, m: 1.9 }, { p: 'chair', x: -1.55, z: -1.2, m: 0.8, yaw: 30, use: 'chair' },
      { p: 'rowboat', x: 3.0, z: -2.3, m: 0.85 }, { p: 'anchor', x: 2.3, z: -1.0, m: 0.6 }, { p: 'boat', x: -1.4, z: -4.2, m: 2.4 },
      { p: 'island', x: 4.5, z: -10, m: 1.6 }] },
    snow: { ground: 'snow', back: 'sky', snowing: true, stations: [[0, 0], [1.4, 0.1], [-1.4, 0.1]], fixed: [
      { p: 'tree', x: -2.8, z: -2.0, m: 3, tint: 0xdfe8ea }, { p: 'tree', x: 3.3, z: -2.8, m: 3.5, tint: 0xdfe8ea }, { p: 'house', x: -4.8, z: -4.2, m: 3 },
      { p: 'streetlamp', x: 2.0, z: -1.6, m: 2.9 }, { p: 'fence', x: -0.7, z: -2.6, m: 0.85 }, { p: 'fence', x: 0.5, z: -2.6, m: 0.85 },
      { p: 'mountain', x: 2.0, z: -11, m: 5, tint: 0xe8eef2 }] },
    stage: { ground: 'stage', back: 'curtain', stations: [[0, 0.1], [1.0, 0.2], [-0.9, 0.2]], fixed: [
      { p: 'microphone', x: -0.9, z: -1.0, m: 1.45 }, { p: 'piano', x: -2.5, z: -1.7, m: 1.45, yaw: -68, use: 'piano' },
      { p: 'drum', x: 2.1, z: -1.7, m: 0.8, use: 'drum' }, { p: 'guitar', x: 1.0, z: -2.0, m: 1.05, use: 'guitar' },
      { p: 'lantern', x: -3.7, z: -1.6, m: 2.1 }, { p: 'lantern', x: 3.7, z: -1.6, m: 2.1 }] },
    table: { ground: 'table', back: 'none', stations: [[0, 0], [1.1, 0.2], [-1.1, 0.2]], fixed: [
      { p: 'candle', x: -2.6, z: -1.5, m: 0.6 }, { p: 'frame', x: 2.6, z: -1.8, m: 0.8 }, { p: 'cup', x: 2.4, z: -0.6, m: 0.3 },
      { p: 'book', x: -2.4, z: -0.5, m: 0.34 }] }
  };
  var LIGHTS = ['day', 'night', 'dawn', 'rain'];
  // under a roof (or on a table), what belongs outdoors is there as a little model, not as itself
  var INDOORS = { room: 1, studio: 1, stage: 1, table: 1 };
  var OUTDOOR = { house: 1, building: 1, tree: 1, mountain: 1, car: 1, bus: 1, train: 1, plane: 1, boat: 1, rowboat: 1, island: 1, bridge: 1, streetlamp: 1,
    fence: 1, lighthouse: 1 };
  // on the toy table the sky is a toy too: nothing flies there, and a sun at its size would stand taller than the figure
  var SKY = { sun: 1, moon: 1, star: 1, cloud: 1, rain: 1, wave: 1 };

  // what flies or hangs is in the air, on nothing; what is small and indoors, on a low table
  var AIR = { moon: 1, star: 1, sun: 1, cloud: 1, rain: 1, bird: 1, butterfly: 1, plane: 1 };
  var SMALL = { cup: 1, glass: 1, bottle: 1, letter: 1, page: 1, key: 1, lock: 1, ring: 1, book: 1, candle: 1, crown: 1, phone: 1, radio: 1, banknote: 1,
    coins: 1, globe: 1, camera: 1, headphones: 1, hourglass: 1 };
  var LOW = 0.5; // how high that table is
  // what carries its light at the very top, and the acts that are of light: the picture has to reach up to it
  var TOPPED = { streetlamp: 1, lighthouse: 1 }, OF_LIGHT = { 'goes-on': 1, 'goes-out': 1, flickers: 1, 'is-lit': 1 };
  // what is as long as a road is wide: beside the action most of it would be out of the picture, so it goes behind, hardly to a side
  var ROAD = { bus: 1, car: 1 };

  // what a scene's piece makes the figure do, when the figure can use it
  var USES = { bed: { does: 'sleep' }, piano: { does: 'piano' }, chair: { does: 'sitting' }, door: { does: 'open-door' }, table: { does: 'write' },
    drum: { does: 'drum' }, guitar: { does: 'guitar-standing' }, book: { does: 'read' }, umbrella: { with: 'umbrella' }, suitcase: { with: 'suitcase' },
    candle: { with: 'candle' } };
  // how wide the things of a set are, in metres, for what the scene brings not to stand behind one; what is not here is taken as narrower than tall
  var WIDE = { bed: 1.9, table: 1.3, chair: 0.65, door: 1.1, piano: 1.6, drum: 0.9, car: 3.2, fence: 1.2, umbrella: 1.6, streetlamp: 0.3, lantern: 0.55,
    microphone: 0.3, guitar: 0.55, radio: 0.5, rowboat: 2, boat: 2.6, tree: 2, house: 3, building: 3 };
  var GOING = 0.3; // a figure that goes farther than this over the floor is one that walks

  // travelOf is where a figure goes over the floor in a scene, as {from, to, word: where it is when the word of the scene comes}; null when it
  // stays where it stands.
  function travelOf(fig, info) {
    if (!Looks.figure || fig.o.lie || fig.crosses) return null;
    var walker = Looks.figure.make(fig.o);
    if (!fig.o.anchor) walker.move(fig.x, fig.z);
    var from = 1e9, to = -1e9;
    for (var s = 0; s <= info.duration + 0.5; s += 0.25) {
      var x = walker.follow(s)[0];
      from = Math.min(from, x);
      to = Math.max(to, x);
    }
    return to - from > GOING ? { from: from, to: to, word: walker.follow(info.word || 0)[0] } : null;
  }

  // clearPlaces puts what the scene brings and stands on the floor where it is seen: never behind a thing of the set, and never where a figure
  // that walks passes in front of it, which would leave it between its legs. What is already well stays where it is.
  function clearPlaces(places, pieces, others, fixed, fig, info) {
    var travel = fig ? travelOf(fig, info) : null;
    var taken = [];
    others.forEach(function (i) {
      var at = places[i];
      if (!at || at.hidden) return;
      var wide = Math.max(0.4, Math.min(1.6, at.m)), half = wide / 2;
      if (at.air || pieces[i].name === 'figure') return;
      // what is nearer to who looks than the thing and stands where it would be: the things of the set, and the one the figure uses
      var held = fig && fig.o.anchor ? [{ p: fig.o.anchor.prop, x: fig.o.anchor.x, z: fig.o.anchor.z, m: 1 }] : [];
      var behind = fixed.concat(held).filter(function (f) { return !f.hidden && !f.y && f.z > at.z - 0.1; }).map(function (f) {
        var w = (WIDE[f.p] || f.m * 0.7) / 2;
        return [f.x - w, f.x + w];
      });
      var passed = travel && at.z > fig.z - 1.2 ? [[travel.from - 0.3, travel.to + 0.3]] : [];
      var overlaps = function (x, list) { return list.some(function (r) { return x + half > r[0] && x - half < r[1]; }); };
      if (!overlaps(at.x, behind.concat(passed))) {
        taken.push([at.x - half, at.x + half]);
        return;
      }
      // the nearest free place, on the side where the figure is when the thing is named
      var near = travel ? travel.word : fig ? fig.x : at.x;
      var blocked = behind.concat(passed, taken, fig && !travel ? [[fig.x - 0.45, fig.x + 0.45]] : []);
      var best = null, cost = 1e9, reach = Looks.frame.tall ? 0.9 : 2.4;
      for (var x = near - reach; x <= near + reach; x += 0.05) {
        if (overlaps(x, blocked)) continue;
        var c = Math.abs(x - near) + 0.25 * Math.abs(x - at.x);
        if (c < cost) {
          cost = c;
          best = x;
        }
      }
      if (best === null) { // nowhere free: in front of all of them, to a side
        best = near + (at.x < near ? -1 : 1) * ((Looks.frame.tall ? 0.45 : 1) + half);
        at.z = Math.max.apply(null, [at.z].concat(fixed.filter(function (f) { return !f.hidden && !f.y && f.z < 0.6; }).map(function (f) { return f.z + 0.45; })));
      }
      at.x = best;
      taken.push([best - half, best + half]);
    });
  }

  // what a movement needs of the set: the fixture it is done with
  var NEEDS = { sleep: 'bed', sitting: 'chair', 'sit-down': 'chair', 'get-up': 'chair', 'guitar-sitting': 'chair', piano: 'piano',
    drum: 'drum', write: 'table', 'open-door': 'door' };
  // movements that already take up the hands: a piece of the scene does not change them
  var BUSY = { piano: 1, drum: 1, write: 1, read: 1, 'guitar-standing': 1, 'guitar-sitting': 1, 'open-door': 1, carry: 1, sleep: 1, 'lie-down': 1,
    window: 1, lean: 1 };
  // what a figure leans on, and how far from it its feet stand
  var POSTS = { streetlamp: 0.42, umbrella: 0.42 };

  var clamp = Looks.clamp, ease = Looks.ease;
  var mix = function (a, b, u) { return a + (b - a) * u; };

  // the views of each shot: [at the start, at its word, at the end]: H the metres the picture is tall, dx the camera beside the focus, yaw and tilt
  // degrees. None is so close or so far to the side that a figure in focus leaves the picture.
  var v = function (H, dx, yaw, tilt) { return { H: H * 0.82, dx: dx * 0.82, yaw: yaw || 0, tilt: tilt }; };
  var CAMERA = {
    travelling: [v(3.6, -1.3, -6, 14), v(3.2, -0.2, 0, 13), v(3.1, 0.3, 5, 12)],
    close: [v(4.4, 0.3, 0, 15), v(3.2, 0.1, 0, 12), v(2.55, 0, 0, 11)],
    low: [v(3.0, -0.3, -10, 6), v(2.8, 0, 0, 6), v(2.65, 0.3, 10, 7)],
    reveal: [v(2.6, 0, 0, 9), v(3.6, 0, 0, 13), v(4.8, 0, 0, 17)],
    orbit: [v(3.3, 0, -24, 13), v(3.1, 0, 0, 13), v(3.3, 0, 24, 13)],
    pair: [v(3.6, 0.5, 0, 12), v(3.0, 0, 0, 12), v(3.0, -0.4, 0, 12)],
    overhead: [v(3.6, 0, 0, 34), v(3.3, 0, 0, 24), v(3.3, 0, 0, 18)],
    crossing: [v(3.4, 0.8, 0, 11), v(3.2, 0, 0, 11), v(3.4, -0.8, 0, 11)]
  };

  // A vertical picture (add-vertical-films D2) frames the same sets with views of its own: H is the metres it is tall, and it is a little more than
  // half as wide. In them a standing figure takes about half of the height, from 15 to 63 % of it, and the line of the song goes under it.
  var u = function (H, dx, yaw, tilt) { return { H: H, dx: dx, yaw: yaw || 0, tilt: tilt }; };
  var UPRIGHT = {
    travelling: [u(3.8, -0.45, -6, 14), u(3.6, -0.1, 0, 13), u(3.55, 0.15, 5, 12)],
    close: [u(3.8, 0.1, 0, 15), u(3.55, 0, 0, 12), u(3.3, 0, 0, 11)],
    low: [u(3.6, -0.1, -10, 6), u(3.5, 0, 0, 6), u(3.4, 0.1, 10, 7)],
    reveal: [u(3.35, 0, 0, 9), u(3.6, 0, 0, 13), u(3.8, 0, 0, 17)],
    orbit: [u(3.65, 0, -24, 13), u(3.55, 0, 0, 13), u(3.65, 0, 24, 13)],
    pair: [u(3.8, 0, 0, 12), u(3.65, 0, 0, 12), u(3.65, 0, 0, 12)],
    overhead: [u(3.8, 0, 0, 30), u(3.7, 0, 0, 22), u(3.6, 0, 0, 18)],
    crossing: [u(3.7, 0.12, 0, 11), u(3.6, 0, 0, 11), u(3.7, -0.12, 0, 11)]
  };
  var TALLEST = 5; // a vertical picture is never taller, for a movement that goes far: the camera goes with it
  // how far to a side the things of a set stand in a vertical picture, of where they stand in a wide one: at full width none would be in it
  var NEAR = 0.55;
  // what need not be whole in a vertical picture of a scene that is about it: three quarters of it are enough
  var LARGE = { house: 1, bus: 1, building: 1, 'building-skyscraper': 1 };

  function blend(a, b, e) {
    var out = {};
    for (var k in a) out[k] = mix(a[k], b[k], e);
    out.H = a.H * Math.pow(b.H / a.H, e);
    return out;
  }

  // aside puts the small things of a scene beside the figure in a vertical picture, whole and never behind it: smaller when there is no room for
  // their width, and, for a figure that walks, where it gets to (the next one where it starts from), so that it does not pass in front of them.
  // Says whether it moved any.
  function aside(places, pieces, others, used, fixture, fixed, fig, info) {
    var BODY = 0.32, ROOM = 0.6, travel = travelOf(fig, info), n = 0, first = 0;
    // at an instrument the body and what it sits on take more of the floor
    var playing = info.pieces.some(function (p) { return p.name === 'figure' && p.o && (p.o.does === 'piano' || p.o.does === 'drum'); });
    var ahead = travel && travel.to < travel.from ? -1 : 1;
    others.forEach(function (i) {
      var p = pieces[i], at = places[i];
      if (i === used || p.name === 'figure' || !at || at.air || ROAD[p.name] || p.o && p.o.act) return;
      var thing = at.hidden ? fixture(p.name) : at;
      if (!thing || thing.m > 1.8 || thing.y && !thing.table) return;
      var wide = WIDE[p.name] || thing.m;
      if (wide > ROOM) {
        thing.m *= ROOM / wide;
        wide = ROOM;
      }
      // but a note, that is thin, is seen there: farther it would leave the picture
      var out = (playing && p.name !== 'note' ? 0.7 : BODY) + wide / 2;
      if (travel) thing.x = n % 2 ? travel.from - ahead * out : travel.to + ahead * out;
      else {
        var side = (thing.x < fig.x ? -1 : 1);
        if (n === 1 && side === first) side = -side; // one to each side
        if (!n) first = side;
        thing.x = fig.x + side * out;
      }
      // nor behind a thing of the set: it comes forward of what would be over it
      fixed.forEach(function (f) {
        if (f !== thing && !f.hidden && !f.y && f.z >= thing.z && Math.abs(f.x - thing.x) < ((WIDE[f.p] || f.m) + wide) / 2) thing.z = f.z + 0.3;
      });
      if (at.hidden) at.x = thing.x;
      n++;
    });
    return n > 0;
  }

  // stage lays out a scene in its set. info is {set, light, shot, main (name), pieces [{name, role, o}], run (how many scenes of this set came
  // before in a row), duration, word, from (the last view of the scene before, when it was in this set)}.
  function stage(info) {
    var set = SETS[info.set] || SETS.table, name = SETS[info.set] ? info.set : 'table';
    var tall = Looks.frame.tall, near = tall ? NEAR : 1;
    var station = set.stations[info.run % set.stations.length];
    station = [station[0] * near, station[1]];
    var pieces = info.pieces, figures = [], others = [];
    pieces.forEach(function (p, i) { (p.name === 'figure' ? figures : others).push(i); });
    var places = pieces.map(function () { return null; });
    var fixed = set.fixed.map(function (f) { return { p: f.p, x: f.x * near, z: f.z, m: f.m, y: f.y || 0, yaw: f.yaw || 0, tint: f.tint, use: f.use, hidden: false, lit: false }; });
    if (tall) fixed.forEach(function (f) { if (TOPPED[f.p]) f.m = Math.min(f.m, 2.25); });
    var fixture = function (p) { return fixed.filter(function (f) { return f.p === p && !f.hidden; })[0]; };

    var fig = null;
    if (figures.length) {
      var o = {};
      for (var key in pieces[figures[0]].o) o[key] = pieces[figures[0]].o[key];
      var does = String(o.does || 'wait').toLowerCase(), used = -1;
      var written = does.indexOf('mine:') === 0; // a movement of the person: the body does that and nothing else, whatever things are there
      // a piece of the scene it can use, it uses: the piece is then the one in its hands or under it
      others.forEach(function (i) {
        var u = USES[pieces[i].name];
        if (used >= 0 || !u) return;
        if (u.does && (does === u.does || NEEDS[does] === pieces[i].name)) used = i;
        else if (pieces[i].o && pieces[i].o.act) return; // a piece with something of its own to do is left to do it
        else if (u.does && !BUSY[does] && !written) { does = u.does; used = i; }
        else if (u['with'] && !BUSY[does] && !written) { o['with'] = u['with']; used = i; }
      });
      // and what the set has for what it does, it uses too: it lies on the bed, plays that piano, opens that door
      var need = NEEDS[does] || does === 'lie-down' && fixture('bed') && 'bed', mine = null;
      if (need) {
        mine = fixture(need); // the set's own, also when the scene brings one: there is one of each
        if (need === 'bed') {
          if (does === 'lie-down') does = 'sleep';
          var bed = mine || { x: station[0], z: station[1] - 0.2, m: 0.85, p: 'bed', y: 0, yaw: 0, hidden: false };
          if (!mine) fixed.push(bed);
          bed.used = true;
          o.lie = { x: bed.x, z: bed.z, top: 0.5, yaw: 90 };
        } else {
          var at = mine ? { x: mine.x, z: mine.z, yaw: mine.yaw } : { x: station[0], z: station[1] - 0.1, yaw: need === 'piano' ? -68 : null }; // a piano sideways: its back would hide who plays
          if (mine) mine.hidden = true; // what the figure uses is drawn with it, at its size
          o.anchor = { prop: need, x: at.x, z: at.z, yaw: at.yaw };
        }
      }
      // two movements have no take of their own: the figure waits, by the window with its back to who looks, or leaning on a post
      var stand = null;
      if (does === 'window') {
        var pane = fixture('window');
        if (pane) {
          stand = [pane.x + 0.45, pane.z + 0.7];
          o.faces = 'back';
        }
        does = 'wait';
      } else if (does === 'lean') {
        var post = fixed.filter(function (f) { return POSTS[f.p] && !f.hidden; })[0];
        if (post) {
          var side = post.x > 0 ? -1 : 1; // on the side of the middle of the set
          post.used = true;
          stand = [post.x + side * POSTS[post.p], post.z + 0.06];
          o.lean = side * 11;
          o.faces = 'front';
        }
        does = 'wait';
      }
      o.does = does;
      if (used >= 0) places[used] = { hidden: true };
      var x = need && o.anchor ? o.anchor.x : need && o.lie ? o.lie.x : stand ? stand[0] : station[0];
      var z = need && o.anchor ? o.anchor.z : need && o.lie ? o.lie.z : stand ? stand[1] : station[1];
      // a movement that crosses the set does so from its middle, in front of all that stands there
      var crosses = written && !!(Looks.takes[does] && Looks.takes[does].cross);
      if (crosses) {
        x = 0;
        z = Math.max(station[1], 0.2);
      }
      fig = { index: figures[0], o: o, x: x, z: z, written: written, crosses: crosses };
      places[figures[0]] = { x: x, z: z };
      if (figures.length > 1) {
        var second = {};
        for (var k2 in o) second[k2] = o[k2];
        delete second.anchor;
        delete second.lie;
        var hugs = does === 'hug', HUG = Looks.figure.HUG;
        if (hugs) { // face to face: the second one a little farther, so that it is drawn under the first
          o.hug = 'first';
          second.hug = 'second';
        }
        fig.beside = hugs ? HUG.gap : tall ? 0.85 : 1.0;
        places[figures[1]] = { x: x + fig.beside, z: z - (hugs ? HUG.side : 0), o: second };
      }
    }

    // the other pieces stand close round the action, each at its size; a small thing on a little stand, so that it is seen
    var focusX = fig ? fig.x : station[0], focusZ = fig ? fig.z : station[1];
    // in a vertical picture they are in front and behind rather than at the sides
    var SLOTS = tall ? [[-0.72, -0.5], [0.72, -0.4], [-0.62, 0.45], [0.66, 0.5], [-0.8, -1.3], [0.8, -1.2]] :
      [[-1.15, -0.45], [1.15, -0.35], [-0.95, 0.45], [1.05, 0.5], [-1.9, -0.9], [1.9, -0.8]], slot = 0;
    var mainIndex = -1;
    pieces.forEach(function (p, i) { if (mainIndex < 0 && p.name === info.main) mainIndex = i; });
    if (mainIndex < 0 && pieces.length) mainIndex = 0;
    others.slice().sort(function (a, b) { return (a === mainIndex ? -1 : 0) - (b === mainIndex ? -1 : 0); }).forEach(function (i) {
      if (places[i]) return;
      var p = pieces[i], same = fixture(p.name), m = Math.max(0.34, Looks.figure.tallness(p.name));
      if (same && !same.lit) { // the set has it already: that one is the one the scene is about
        same.lit = true;
        if (ROAD[p.name] && name === 'street') {
          same.x = focusX + (same.x < focusX ? -0.9 : 0.9) * (tall ? 0.5 : 1);
          same.z = Math.min(focusZ - 2.4, -2.4);
        } else if (p.o && p.o.act) { // what acts is brought near what happens, where it is seen
          var reach = same.m > 2.2 ? 2.4 : 1.7;
          same.x = focusX + clamp(same.x - focusX, -reach, reach);
          if (p.name === 'door') same.yaw = -20; // and a door turns its face, to be seen opening
        }
        if (tall && same.m <= 1.8 && !ROAD[p.name]) { // what the scene is about is in the picture, beside the figure
          var from = same.x - focusX;
          same.x = focusX + (from < 0 ? -1 : 1) * clamp(Math.abs(from), 0.6, 0.75);
        }
        if (tall && !fig && i === mainIndex && !same.y) { // what a scene with no figure is about stands in front, on the floor, in the middle
          same.x = focusX;
          same.z = 0;
        }
        places[i] = { hidden: true, x: same.x, z: same.z, m: same.m, y: same.y };
        return;
      }
      if (tall && TOPPED[p.name]) m = Math.min(m, 2.25);
      var x, z, y = 0, table = false, air = !!AIR[p.name] && name !== 'table', model = INDOORS[name] && (OUTDOOR[p.name] || name === 'table' && SKY[p.name]);
      if (model) m = name === 'table' ? 0.85 : 0.55; // on the toy table it is the toy itself, not a model on a stand
      if (i === mainIndex && !fig) {
        x = station[0];
        z = station[1] - 0.15;
      } else {
        var s = SLOTS[slot++ % SLOTS.length];
        x = focusX + s[0];
        z = focusZ + s[1];
      }
      if (air) {
        m = Math.min(Math.max(m, 0.6), 1);
        y = 2.1 - m; // under the top edge of the picture, whatever its size
        x = focusX + (x < focusX ? -1.3 : 1.3) * near;
        z = focusZ - 1.2;
      } else if (name === 'table') {
        y = 0;
      } else if (model || INDOORS[name] && SMALL[p.name]) {
        table = true;
        y = LOW;
        m = Math.max(m, 0.4);
      } else if (ROAD[p.name]) {
        x = focusX + (x < focusX ? -0.9 : 0.9) * (tall ? 0.5 : 1) * (i === mainIndex && !fig ? 0 : 1);
        z = Math.min(focusZ - 2.4, -2.4);
      } else if (m > 1.8) { // what is large stands behind, to a side
        x = focusX + (x < focusX ? -2.1 : 2.1) * near * (i === mainIndex && !fig ? 0 : 1);
        z = Math.min(focusZ - 1.8, -1.9);
      }
      if (fig && fig.crosses) z = Math.min(z, focusZ - 1.4); // out of the way of who crosses
      if (tall && !fig && i === mainIndex && !air && !table) z = 0;
      // a piano shows its keys, not its back
      places[i] = { x: x, z: z, m: m, y: y, table: table, air: air, yaw: p.name === 'piano' ? -68 : 0 };
    });
    clearPlaces(places, pieces, others, fixed, fig, info);
    var beside = false;
    if (tall && fig && !fig.written) beside = aside(places, pieces, others, used, fixture, fixed, fig, info);

    // where the camera looks: the figure as it moves; else the main piece
    var focus = { x: focusX, y: 0.95, z: focusZ };
    if (!fig && mainIndex >= 0 && places[mainIndex]) {
      var at2 = places[mainIndex];
      focus = { x: at2.x !== undefined ? at2.x : station[0], y: (at2.y || 0) + Math.min(2.2, at2.m || 1) / 2, z: at2.z !== undefined ? at2.z : station[1] };
    }
    var top = 0;
    pieces.forEach(function (p, i) {
      var at3 = places[i];
      // nor is a bus a bus without its roof
      if (at3 && (p.name === 'bus' && name === 'street' && !tall || TOPPED[p.name] && p.o && OF_LIGHT[p.o.act])) top = Math.max(top, (at3.y || 0) + (at3.m || 0));
    });
    var main = null;
    if (!fig && mainIndex >= 0 && places[mainIndex] && !places[mainIndex].air) {
      var its = places[mainIndex], what = pieces[mainIndex].name, high = its.m || 1;
      main = { name: what, x: focus.x, z: focus.z, y: its.y || 0, m: high, wide: WIDE[what] || high * 1.1 };
    }
    return { set: name, spec: set, light: LIGHTS.indexOf(info.light) >= 0 ? info.light : 'day', fixed: fixed, places: places, figure: fig, focus: focus, info: info, top: top, main: main, beside: beside };
  }

  // camera gives the view of a laid out scene at t: {x, y, z (the point looked at), H, yaw, tilt}. follow(t) is where the figure is from its spot.
  function camera(layout, t, follow) {
    var info = layout.info, table = Looks.frame.tall ? UPRIGHT : CAMERA, views = table[info.shot] || table.orbit, duration = info.duration;
    var on = clamp(info.word, 0, Math.max(0, duration - 0.3));
    t = clamp(t, 0, duration);
    var smooth = function (u) { return 0.45 * u + 0.55 * u * u * (3 - 2 * u); };
    var now = on < 0.6 ? blend(views[1], views[2], smooth(t / duration)) : t < on ? blend(views[0], views[1], smooth(t / on)) : blend(views[1], views[2], smooth((t - on) / Math.max(0.3, duration - on)));
    var focus = layout.focus, x = focus.x, z = focus.z, y = focus.y;
    if (layout.figure) {
      var f = follow ? follow(t) : [x, z];
      x = f[0];
      z = f[1];
      y = layout.figure.o.lie ? 0.8 : 0.98;
      now.H = Math.max(now.H, 2.4); // a figure is whole in the picture
      now.dx = clamp(now.dx, -0.5, 0.5);
      if (layout.figure.written) { // what fit found: nothing to a side, and as wide as the movement takes
        y = layout.figure.y || y;
        now.H = Math.max(now.H, layout.figure.tall || 2.4);
        now.dx = 0;
      }
    }
    var out;
    if (Looks.frame.tall) {
      out = upright(layout, now, x, z);
    } else {
      if (layout.top) now.H = Math.max(now.H, (layout.top + 0.25 - y) / 0.56); // and so is the lamp that does something
      // the word written large stands over the picture: what is looked at sits a little under the middle
      out = { x: x + now.dx, y: y + now.H * 0.06, z: z, H: now.H, yaw: now.yaw, tilt: now.tilt };
    }
    var from = info.from, reach = 1.5;
    if (layout.figure && layout.figure.written) from = null; // on its way it could leave part of the figure out
    if (Looks.frame.tall && (layout.main || layout.info.big)) from = null; // on its way the thing would be cut, or the head over the word
    if (from && t < reach) { // the camera goes on from where it was
      var to = out;
      out = blend(from, out, ease.inOut(t / reach));
      if (layout.figure) { // but never so far that the figure is out of the picture
        if (Looks.frame.tall) { // nor, in a narrow one, so far that it is at its edge or its feet under the line
          out.x = clamp(out.x, to.x - 0.06 * out.H, to.x + 0.06 * out.H);
          out.y = clamp(out.y, to.y - 0.02 * out.H, to.y + 0.02 * out.H);
          out.z = to.z;
        } else {
          out.x = clamp(out.x, x - out.H * 0.6, x + out.H * 0.6);
        }
      }
    }
    return out;
  }

  // upright is the view of a vertical picture: what is looked at stands above the line of the song, or under it when the line is above.
  function upright(layout, now, x, z) {
    var fig = layout.figure, H = now.H, dx = now.dx, middle = layout.focus.y, lift = 0, thing = layout.main;
    if (!fig && thing) { // the thing the scene is about: whole (three quarters of a house), and standing where the floor is, over the line
      var part = LARGE[thing.name] ? 0.92 : 1;
      H = Math.max(H, part * thing.wide * 2.1, part * thing.m / 0.5);
      var base = layout.info.free ? 0.5 + thing.m / H / 2 : layout.info.above ? 0.74 : 0.59;
      return { x: thing.x, y: thing.y + (base - 0.5) * H, z: thing.z, H: H, yaw: 0, tilt: now.tilt };
    }
    if (fig) {
      middle = fig.o.lie ? 0.7 : 0.86;
      if (fig.o.lie) H = Math.max(H, 3.9); // the whole bed
      if (fig.o.anchor && fig.o.anchor.prop === 'piano') { // higher on the picture, so that the line does not cover the piano, and towards it
        middle = 0.66;
        dx += 0.3;
      }
      if (fig.written) { middle = fig.y || 0.86; H = Math.min(TALLEST, Math.max(H, fig.tall || 0)); dx = 0; }
      if (fig.o.anchor && fig.o.anchor.prop === 'drum') { H *= 1.15; lift = 0.02; } // the whole drum, and no line over it
      if (fig.beside) dx += fig.beside / 2; // both whole
      dx = clamp(dx, -0.6, 0.6);
      if (layout.beside && !fig.beside) dx = clamp(dx, -0.05, 0.05); // what stands beside the figure stays in the picture
    }
    // a large word stands behind the figure and over its head: the figure is smaller, 36 % of the frame, to leave it room
    if (layout.info.big && fig && !fig.o.lie && !fig.o.anchor && !fig.written && !layout.info.free) {
      // the same view all the scene: the head does not rise over the word after it was placed
      // a figure in the round stands higher in the picture than a drawn one: a little farther, its feet where they were
      var far = 4.02 * 41 / 36 * (layout.info.round ? 1.055 : 1);
      // the feet over the line; with the line above they go down, and the word stands between the line and the head
      return { x: x + dx, y: (layout.info.above ? 0.27 : 0.137) * far, z: z, H: far, yaw: now.yaw, tilt: now.tilt };
    }
    if (layout.top) H = Math.max(H, (layout.top + 0.1 - middle) / 0.385);
    // where the middle of it falls under the middle of the picture, as a part of its height
    if (layout.info.above && !layout.info.free) H *= 1.12; // with the line above, the figure is smaller and lower: air between them
    var under = layout.info.free ? 0.025 : layout.info.above ? -0.074 : 0.128 + lift;
    var y = middle - under * H;
    if (layout.info.big && fig && fig.o.anchor && !layout.info.free) { // who sits at an instrument goes farther too, the floor where it was
      y *= 1.2;
      H *= 1.2;
    }
    return { x: x + dx, y: y, z: z, H: H, yaw: now.yaw, tilt: now.tilt };
  }

  // fit opens the picture of a movement of the person until the figure is inside it at every moment of the scene. made are the figures, and
  // beyond(t) says how far from the middle of the picture they go at t, as the look draws them: 1 is as far as they may.
  function fit(layout, duration, made, beyond) {
    if (!layout.figure || !layout.figure.written || !made) return;
    var times = [];
    for (var t = 0; t < duration; t += 0.2) times.push(t);
    times.push(Math.max(0, duration - 0.02));
    layout.figure.y = made.middle(duration);
    layout.figure.tall = 2.4;
    for (var pass = 0; pass < 6; pass++) {
      var worst = 0;
      times.forEach(function (at) { worst = Math.max(worst, beyond(at)); });
      if (worst <= 1) return;
      layout.figure.tall = Math.max(layout.figure.tall, camera(layout, 0).H) * Math.min(1.6, worst * 1.04);
    }
  }

  // beyondOf is how far out of the picture a point of the frame is, the middle being 0 and as far as a figure may go 1.
  function beyondOf(x, y, wide, tall) {
    var u = 2 * x / wide - 1, v = 1 - 2 * y / tall;
    return Math.max(Math.abs(u) / 0.92, v / 0.92, -v / 0.94);
  }

  // travel is where the figure of a laid out scene goes over the floor, when it walks
  var travel = function (layout) { return layout.figure ? travelOf(layout.figure, layout.info) : null; };

  Looks.sets = { names: Object.keys(SETS), lights: LIGHTS, spec: function (n) { return SETS[n]; }, stage: stage, camera: camera, fit: fit, beyondOf: beyondOf, travel: travel };
})();
