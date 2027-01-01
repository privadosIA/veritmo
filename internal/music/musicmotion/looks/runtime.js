// What every look kit shares: seeded numbers, forgiving names, margins, the scenes of the song and the clock. A kit registers itself with
// Looks.kit(factory); a scene is a function body called with `look` (the verbs of the kit) and `scene` (its own words, beats and length).
(function () {
  var warnings = [], scenes = [], factory = null, built = null;

  function warn(msg) { if (warnings.indexOf(msg) < 0) warnings.push(msg); }

  function rng(seed) { // mulberry32
    var a = seed >>> 0;
    return function () {
      a = (a + 0x6D2B79F5) >>> 0;
      var t = a;
      t = Math.imul(t ^ (t >>> 15), t | 1);
      t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }

  function distance(a, b) {
    var row = [], i, j;
    for (j = 0; j <= b.length; j++) row[j] = j;
    for (i = 1; i <= a.length; i++) {
      var prev = row[0];
      row[0] = i;
      for (j = 1; j <= b.length; j++) {
        var keep = row[j];
        row[j] = Math.min(row[j] + 1, row[j - 1] + 1, prev + (a[i - 1] === b[j - 1] ? 0 : 1));
        prev = keep;
      }
    }
    return row[b.length];
  }

  // pick gives the name the kit has: the one asked for, or the nearest one with a warning that says both.
  function pick(kind, name, table, fallback) {
    if (name === undefined || name === null) return fallback;
    var asked = String(name).toLowerCase();
    if (Object.prototype.hasOwnProperty.call(table, asked)) return asked;
    var best = null, score = 1e9;
    Object.keys(table).forEach(function (k) { var d = distance(asked, k); if (d < score) { score = d; best = k; } });
    warn('unknown ' + kind + ' "' + name + '": drawn as "' + best + '"');
    return best;
  }

  function num(v, fallback) { return typeof v === 'number' && isFinite(v) ? v : fallback; }
  function clamp(v, a, b) { return v < a ? a : v > b ? b : v; }
  var ease = {
    inOut: function (p) { p = clamp(p, 0, 1); return p < 0.5 ? 4 * p * p * p : 1 - Math.pow(-2 * p + 2, 3) / 2; },
    out: function (p) { p = clamp(p, 0, 1); return 1 - Math.pow(1 - p, 3); },
    linear: function (p) { return clamp(p, 0, 1); }
  };

  // at reads a position given from 0 to 1; a thing whose half size is hx, hy is brought inside the frame.
  function at(what, value, fallback, hx, hy) {
    var v = Array.isArray(value) ? value : fallback;
    var x = num(v[0], fallback[0]), y = num(v[1], fallback[1]);
    hx = Math.min(hx || 0, 0.5);
    hy = Math.min(hy || 0, 0.5);
    var cx = clamp(x, hx, 1 - hx), cy = clamp(y, hy, 1 - hy);
    if (Math.abs(cx - x) > 1e-6 || Math.abs(cy - y) > 1e-6) warn(what + ' at [' + x + ', ' + y + '] was outside the frame: brought to [' + cx.toFixed(2) + ', ' + cy.toFixed(2) + ']');
    return [cx, cy];
  }

  function plain(s) { return String(s).toLowerCase().normalize('NFD').replace(/[^a-z0-9]/g, ''); }

  // sceneOf is what a scene body sees of the song: times in seconds from the start of the scene.
  function sceneOf(song, i) {
    var s = song.scenes[i];
    var rel = function (t) { return Math.round((t - s.start) * 1000) / 1000; };
    var lines = s.lines.map(function (l) {
      var words = l.words.map(function (w) { return { text: w.text, start: rel(w.start), end: rel(w.end) }; });
      return { text: words.map(function (w) { return w.text; }).join(' '), words: words, start: words[0].start, end: words[words.length - 1].end };
    });
    var next = song.scenes[i + 1];
    return {
      index: i,
      type: s.type || null, // how its letter looks, when it is not all the kit's own
      // the set it stands in and its light, and those of the scene before and after: what goes on from one to the next
      set: s.set || '', light: s.light || '', before: i > 0 ? song.scenes[i - 1].set || '' : '', after: next ? next.set || '' : '',
      run: run(song, i),
      duration: rel(s.end),
      lines: lines,
      beats: song.beats.filter(function (b) { return b >= s.start - 0.001 && b < s.end; }).map(rel),
      // every beat of the song seen from this scene, for the things that answer to it (also just before the scene starts)
      allBeats: song.beats.map(rel),
      downbeats: song.downbeats.map(rel),
      // when gives the time a word is sung.
      when: function (word) {
        for (var l = 0; l < lines.length; l++) {
          for (var w = 0; w < lines[l].words.length; w++) {
            if (plain(lines[l].words[w].text) === plain(word)) return lines[l].words[w].start;
          }
        }
        warn('no word "' + word + '" in this scene');
        return 0;
      }
    };
  }

  // run is how many scenes in a row before this one stand in its set.
  function run(song, i) {
    var n = 0;
    while (i - n - 1 >= 0 && song.scenes[i - n - 1].set === song.scenes[i].set && song.scenes[i].set) n++;
    return n;
  }

  // figures lays out the figure of a scene of a set, with no drawing: what stage needs to know of it.
  function wordTime(scene, asked, accent, main) { return window.Looks.shots.wordOf(scene, asked, accent, num(main && main['in'], 0)); }

  // viewAtEnd is the last view of a scene laid out in its set.
  function viewAtEnd(layout) {
    var follow = null;
    if (layout.figure) {
      var fig = window.Looks.figure.make(layout.figure.o);
      if (!layout.figure.o.anchor && !layout.figure.o.lie) fig.move(layout.figure.x, layout.figure.z);
      follow = function (t) { return fig.follow(t); };
    }
    return window.Looks.sets.camera(layout, layout.info.duration, follow);
  }

  // pulse is 1 on a beat (more on the first of a bar than on the others) and dies away before the next one.
  function pulse(scene, t) {
    var last = null, i;
    for (i = 0; i < scene.allBeats.length && scene.allBeats[i] <= t + 1e-6; i++) last = scene.allBeats[i];
    if (last === null) return 0;
    var strong = scene.downbeats.some(function (d) { return Math.abs(d - last) < 0.01; });
    return (strong ? 1 : 0.6) * Math.exp(-Math.max(0, t - last) * 7);
  }

  // The camera of a scene. A move goes from where the camera is to a place (from 0 to 1 of the frame) and a zoom, easing in and out; it keeps one point
  // still while it zooms, so it goes straight into what it looks at. It does not move while a key word comes in (holds): the time of the move is taken
  // from the rest of it.
  function camera(holds) {
    var moves = [], RAMP = 0.2, STEP = 1 / 60;
    function speed(s) {
      var v = 1;
      holds().forEach(function (h) {
        var d = s < h[0] ? h[0] - s : s > h[1] ? s - h[1] : 0;
        v = Math.min(v, ease.inOut(d / RAMP));
      });
      return v;
    }
    function run(a, b) {
      var n = Math.ceil((b - a) / STEP), sum = 0;
      if (n <= 0) return 0;
      for (var i = 0; i < n; i++) sum += speed(a + (i + 0.5) * (b - a) / n);
      return sum * (b - a) / n;
    }
    function progress(m, t) {
      if (t <= m.in) return 0;
      if (t >= m.in + m.over) return 1;
      var whole = run(m.in, m.in + m.over);
      if (whole < 0.05) return 0;
      return ease.inOut(run(m.in, t) / whole);
    }
    return {
      add: function (o) {
        o = o || {};
        var m = { in: num(o['in'], 0), over: Math.max(0.01, num(o['for'], 1)), to: null, zoom: null,
          up: typeof o.up === 'number' ? clamp(o.up, -0.5, 2) : null, tilt: typeof o.tilt === 'number' ? clamp(o.tilt, 0, 80) : null };
        if (Array.isArray(o.to)) m.to = [num(o.to[0], 0.5), num(o.to[1], 0.5)];
        if (o.zoom !== undefined) {
          m.zoom = clamp(num(o.zoom, 1), 0.4, 14);
          if (m.zoom !== o.zoom) warn('camera: zoom ' + o.zoom + ' brought to ' + m.zoom);
        }
        moves.push(m);
        moves.sort(function (x, y) { return x.in - y.in; });
      },
      state: function (t) {
        var x = 0.5, y = 0.5, z = 1, up = 0, tilt = 32;
        moves.forEach(function (m) {
          var e = progress(m, t);
          if (e <= 0) return;
          var tx = m.to ? m.to[0] : x, ty = m.to ? m.to[1] : y, tz = m.zoom || z;
          var nz = z * Math.pow(tz / z, e), w = Math.abs(tz - z) < 1e-6 ? 1 - e : (1 / nz - 1 / tz) / (1 / z - 1 / tz);
          x = tx + (x - tx) * w;
          y = ty + (y - ty) * w;
          if (m.up !== null) up = m.up + (up - m.up) * w;
          if (m.tilt !== null) tilt += (m.tilt - tilt) * e;
          z = nz;
        });
        return { x: x, y: y, zoom: z, up: up, tilt: tilt };
      }
    };
  }

  // typeset lays out a line for a kit that paints its own letters: the small words in their place, and the key word apart when it is written large.
  // measure(text, size) gives the width of a text. It fills holds with the moment the key word comes in.
  function typeset(line, o, measure, W, H, holds) {
    var out = { small: [], big: [], size: 0 };
    o = o || {};
    if (!line || !line.words) { warn('words: that is not a line of this scene'); return out; }
    var spot = o.spot; // the place the kit found for the small line, clear of the drawing
    var PLACES = { top: [0.5, 0.11, 0.88], bottom: [0.5, 0.89, 0.88], middle: [0.5, 0.5, 0.88], left: [0.19, 0.5, 0.3], right: [0.81, 0.5, 0.3] };
    var p = PLACES[pick('place', o.place, PLACES, 'bottom')];
    var size = out.size = spot ? spot.size : sizeOf(o);
    var accent = o.accent === undefined ? null : plain(o.accent), found = false;
    var isKey = function (w) { return accent !== null && plain(w.text) === accent; };
    line.words.forEach(function (w) { if (isKey(w)) { found = true; holds.push([w.start - 0.06, w.start + 0.34]); } });
    if (accent !== null && !found) warn('words: the line has no word "' + o.accent + '" to accent');
    var space = measure(' ', size);
    // with keep the key word written large stays in the small line too, pale, so that the line is read whole
    var rows = spot && spot.rows || wrap(line.words.filter(function (w) { return o.keep || !(o.big && isKey(w)); }), size, spot ? spot.max : p[2] * W, measure);
    var cx = p[0] * W, cy = p[1] * H;
    if (Array.isArray(o.at)) { cx = num(o.at[0], 0.5) * W; cy = num(o.at[1], 0.86) * H; }
    if (spot) { cx = spot.cx; cy = spot.cy; }
    var lead = size * (spot && spot.lead || 1.25), total = function (r) { return r.reduce(function (n, x) { return n + x.wide + space; }, -space); };
    var widest = Math.max.apply(null, rows.map(total));
    var mx = 0.05 * W + widest / 2, my = 0.05 * H + rows.length * lead / 2;
    var kx = clamp(cx, mx, W - mx), ky = spot && spot.free ? cy : clamp(cy, my, H - my); // free: a place outside what is clamped to
    if (!spot && Array.isArray(o.at) && (Math.abs(kx - cx) > 1 || Math.abs(ky - cy) > 1)) warn('words "' + line.text + '" were partly outside the frame: brought inside the margin');
    rows.forEach(function (row, ri) {
      var x = kx - total(row) / 2, y = ky + (ri - (rows.length - 1) / 2) * lead + size * 0.3;
      row.forEach(function (item) {
        out.small.push({ w: item.w, x: x, y: y, wide: item.wide, hot: isKey(item.w), dim: !!o.big && isKey(item.w) });
        x += item.wide + space;
      });
    });
    if (o.big) line.words.filter(isKey).forEach(function (w) {
      var part = num(o.big.size, 0.13), text = w.text.replace(/[.,;:]+$/, '');
      if (part < 0.12) { warn('the big word "' + w.text + '" was smaller than 0.12: made 0.12'); part = 0.12; }
      var a = at('the word "' + text + '"', o.big.at, [0.5, 0.5], 0.05, part / 2);
      out.big.push({ w: w, text: text, part: part, size: part * H, x: a[0] * W, y: a[1] * H, on: o.big.on,
        how: pick('way of a word', o.big.how, { pop: 1, stop: 1, ride: 1 }, 'pop'),
        until: Math.max(w.start + 0.2, num(o.big.until, w.start + 0.4)), out: Math.max(w.start + 0.5, num(o.big.out, 1e9)) });
    });
    return out;
  }

  // entrance is how a word of a line has come in at t: how much of it is there, how far it has still to rise, and, for one that comes letter by
  // letter or is drawn by hand, how much of each letter or of its stroke. first is when the line begins.
  function entrance(w, t, enter, first) {
    var from = w.start - 0.03, n = Math.max(1, Array.from(w.text).length), span = Math.max((w.end || w.start + 0.3) - w.start, 0.2);
    var step = Math.min(enter === 'typed' ? 0.07 : 0.045, span / n);
    if (enter === 'letter') return { alpha: t >= from ? 1 : 0, rise: 0, letter: function (i) { return ease.out((t - from - i * step) / 0.14); } };
    if (enter === 'typed') {
      var shown = t < from ? 0 : Math.floor((t - from) / step) + 1;
      return { alpha: shown ? 1 : 0, rise: 0, letter: function (i) { return i < shown ? 1 : 0; }, typing: shown > 0 && shown <= n + 2 ? Math.min(shown, n) : 0 };
    }
    // the whole line is there from its first word, pale, and each word is full as it is sung
    if (enter === 'line') return { alpha: ease.out((t - first + 0.03) / 0.25) * (0.42 + 0.58 * ease.out((t - from) / 0.2)), rise: 0 };
    if (enter === 'drawn') return { alpha: t >= from ? 1 : 0, rise: 0, pen: clamp((t - from) / Math.min(Math.max(span, 0.35), 0.8), 0, 1) };
    var a = ease.out((t - from) / 0.2);
    return { alpha: a, rise: 10 * (1 - a) };
  }

  // rowsOf is how many rows a line takes at a size.
  function rowsOf(words, size, max, measure) { return wrap(words, size, max, measure).length; }

  function sizeOf(o) { return o.size === 'large' ? 56 : o.size === 'small' ? 36 : 44; }

  function wrap(words, size, max, measure) {
    var space = measure(' ', size), rows = [[]], width = 0;
    words.forEach(function (w) {
      var wide = measure(w.text, size);
      if (width > 0 && width + space + wide > max) { rows.push([]); width = 0; }
      width += (width > 0 ? space : 0) + wide;
      rows[rows.length - 1].push({ w: w, wide: wide });
    });
    return rows;
  }

  // SAFE is the part of a vertical picture that the apps leave free, as parts of it: nothing that must be read goes out of it (add-vertical-films D3).
  // It is ours and not the rule of any network, and it is written here alone.
  var SAFE = { left: 0.12, right: 0.88, top: 0.15, bottom: 0.8 };
  // the line of a vertical picture stands from LINES[0] to LINES[1] of its height, and its letter is larger than in a wide one
  var LINES = [0.62, 0.8], SIZES = { small: 48, large: 72 }, LEAST = 44;

  // glue are the words that go with the one after them: a row is not left ending in one.
  var GLUE = /^(a|al|de|del|en|el|la|los|las|un|una|y|o|que|con|sin|por|para|mi|tu|su|me|te|se|lo|le|no|the|an|of|to|in|on|and|or|my|your|his|her|our|with|for|i)$/;

  // rowsBySense breaks a line in as few rows as fit in max, each of much the same width, after a mark when there is one and not after a word that
  // goes with the next, and never with one short word alone in the last. It gives null when it takes more than most rows.
  function rowsBySense(words, size, max, measure, most) {
    var space = measure(' ', size), wide = words.map(function (w) { return measure(w.text, size); }), n = words.length;
    if (!n || wide.some(function (w) { return w > max; })) return null;
    var fit = wrap(words, size, max, measure).length; // the fewest rows there can be
    if (fit > most) return null;
    var cost = function (from, to, last) { // of a row of the words from..to - 1
      var sum = -space;
      for (var i = from; i < to; i++) sum += wide[i] + space;
      if (sum > max) return null;
      var short = (max - sum) / max, bad = short * short;
      var end = words[to - 1].text;
      if (!last) {
        if (/[.,;:!?…]$/.test(end)) bad -= 0.25;
        else if (GLUE.test(plain(end))) bad += 100; // never, when the line breaks otherwise
      } else if (from && to - from === 1 && plain(end).length <= 4) bad += 4; // one short word alone
      return bad;
    };
    var seen = {};
    var best = function (from, rows) {
      var key = from + ' ' + rows;
      if (key in seen) return seen[key];
      var found = null;
      if (rows === 1) {
        var c = cost(from, n, true);
        if (c !== null) found = { cost: c, cuts: [n] };
      } else {
        for (var to = from + 1; to <= n - rows + 1; to++) {
          var here = cost(from, to, false), rest = here === null ? null : best(to, rows - 1);
          if (rest && (!found || here + rest.cost < found.cost)) found = { cost: here + rest.cost, cuts: [to].concat(rest.cuts) };
        }
      }
      return (seen[key] = found);
    };
    var made = best(0, Math.min(fit, n));
    // a row more, when it saves a short word left alone or a row that ends where it should not
    for (var count = fit + 1; count <= Math.min(most, n); count++) {
      var more = best(0, count);
      if (more && (!made || made.cost > more.cost + 2)) made = more;
    }
    if (!made) return null;
    var from = 0;
    var rows = made.cuts.map(function (to) {
      var row = words.slice(from, to).map(function (w, i) { return { w: w, wide: wide[from + i] }; });
      from = to;
      return row;
    });
    rows.glued = made.cost >= 90; // a row of it ends in a word that goes with the next
    return rows;
  }

  // upright finds the place of a line in a vertical picture: in its strip below, or just under the top the apps take, in at most three rows, the
  // letter smaller before it takes a fourth. pad is what the kit puts at each side of the words, a box or an edge.
  function upright(line, o, measure, W, H, above, pad) {
    var max = (SAFE.right - SAFE.left) * W - 2 * pad, asked = SIZES[o.size], size, rows = null, edge = 0.012 * H, s;
    var room = (LINES[1] - LINES[0]) * H - 2 * edge; // the box of the line is inside LINES too: over it stand the feet of the figure
    // a line of one or two rows uses the width there is, up to the large size; a longer one takes three, smaller
    var tries = [];
    if (!asked) for (s = SIZES.large; s > 60; s -= 2) tries.push([s, 2]);
    for (s = asked || 60; s >= LEAST; s -= 2) tries.push([s, 3]);
    var glued = null;
    for (var k = 0; k < tries.length; k++) {
      var got = rowsBySense(line.words, tries[k][0], max, measure, tries[k][1]);
      if (!got || got.length * tries[k][0] * 1.25 > room) continue;
      if (!got.glued) { rows = got; size = tries[k][0]; break; }
      if (!glued) glued = [got, tries[k][0]];
    }
    if (!rows && glued) { rows = glued[0]; size = glued[1]; }
    if (!rows) size = LEAST;
    for (; !rows && size > 20; size -= 2) rows = rowsBySense(line.words, size, max, measure, 4);
    if (!rows) rows = wrap(line.words, size, max, measure);
    var tall = rows.length * size * 1.25;
    var cy = above ? SAFE.top * H + edge + tall / 2 : Math.min((LINES[0] + LINES[1]) / 2 * H, LINES[1] * H - edge - tall / 2);
    return { cx: W / 2, cy: cy, size: size, max: max, rows: rows, free: true, cleared: false, box: [W / 2 - max / 2 - pad, cy - tall / 2, W / 2 + max / 2 + pad, cy + tall / 2] };
  }

  // stays is until when a small line is read: until the picture goes to the next scene, and never less than 0.8 s after its last word comes in.
  function stays(line, join, duration) {
    var last = line.words[line.words.length - 1].start;
    return Math.min(duration - 0.25, Math.max(join === null ? duration : join - 0.15, last + 0.8));
  }

  // findSpot looks for room for the small line: somewhere none of the boxes the drawing takes (in pixels, all the time the line is there) reaches,
  // as close as it can to where the scene asked. When the drawing leaves no room, cleared says so: the kit makes the drawing give way under the line.
  function findSpot(line, o, measure, W, H, boxes) {
    var PLACES = { top: [0.5, 0.11], bottom: [0.5, 0.89], middle: [0.5, 0.5], left: [0.19, 0.5], right: [0.81, 0.5] };
    var want = Array.isArray(o.at) ? [num(o.at[0], 0.5), num(o.at[1], 0.86)] : PLACES[o.place] || PLACES.bottom;
    var C = 8, gw = Math.ceil(W / C), gh = Math.ceil(H / C), grid = new Uint8Array(gw * gh), sum = new Int32Array((gw + 1) * (gh + 1)), x, y;
    boxes.forEach(function (b) {
      for (var j = Math.max(0, Math.floor(b[1] / C)); j <= Math.min(gh - 1, Math.floor(b[3] / C)); j++) {
        for (var i = Math.max(0, Math.floor(b[0] / C)); i <= Math.min(gw - 1, Math.floor(b[2] / C)); i++) grid[j * gw + i] = 1;
      }
    });
    for (y = 0; y < gh; y++) for (x = 0; x < gw; x++) sum[(y + 1) * (gw + 1) + x + 1] = grid[y * gw + x] + sum[y * (gw + 1) + x + 1] + sum[(y + 1) * (gw + 1) + x] - sum[y * (gw + 1) + x];
    var taken = function (x0, y0, x1, y1) {
      var a = Math.max(0, Math.floor(x0 / C)), b = Math.max(0, Math.floor(y0 / C)), c = Math.min(gw, Math.ceil(x1 / C)), d = Math.min(gh, Math.ceil(y1 / C));
      return sum[d * (gw + 1) + c] - sum[b * (gw + 1) + c] - sum[d * (gw + 1) + a] + sum[b * (gw + 1) + a];
    };
    var best = null, asked = sizeOf(o), PAD = 14;
    [asked, asked - 6, asked - 12].forEach(function (size, si) {
      [0.88, 0.6, 0.42, 0.3, 0.2].forEach(function (part) {
        var rows = wrap(line.words, size, part * W, measure), space = measure(' ', size);
        var wide = Math.max.apply(null, rows.map(function (r) { return r.reduce(function (n, i) { return n + i.wide + space; }, -space); }));
        var tall = rows.length * size * 1.25;
        if (rows.length > 4 || wide > 0.9 * W) return;
        for (var cy = 0.04 * H + tall / 2; cy <= 0.96 * H - tall / 2; cy += 12) {
          for (var cx = 0.04 * W + wide / 2; cx <= 0.96 * W - wide / 2; cx += 16) {
            var over = taken(cx - wide / 2 - PAD, cy - tall / 2 - PAD, cx + wide / 2 + PAD, cy + tall / 2 + PAD);
            var score = over * 1e6 + Math.hypot(cx - want[0] * W, cy - want[1] * H) + si * 160 + (rows.length - 1) * 70;
            if (!best || score < best.score) best = { score: score, cx: cx, cy: cy, size: size, max: part * W, cleared: over > 0, box: [cx - wide / 2, cy - tall / 2, cx + wide / 2, cy + tall / 2] };
          }
        }
      });
    });
    return best;
  }

  // coverage is the part of the frame the boxes of a drawing touch, from 0 to 1.
  function coverage(boxes, W, H) {
    var gw = 48, gh = 27, seen = {}, n = 0;
    boxes.forEach(function (b) {
      for (var j = Math.max(0, Math.floor(b[1] / H * gh)); j <= Math.min(gh - 1, Math.floor(b[3] / H * gh)); j++) {
        for (var i = Math.max(0, Math.floor(b[0] / W * gw)); i <= Math.min(gw - 1, Math.floor(b[2] / W * gw)); i++) {
          if (!seen[j * gw + i]) { seen[j * gw + i] = 1; n++; }
        }
      }
    });
    return n / (gw * gh);
  }

  // filled says whether the middle of a scene has something drawn: what it shows when it is first seen. Walls along the edges are not enough.
  function filled(boxes, W, H) {
    var x0 = 0.2 * W, y0 = 0.2 * H, w = 0.6 * W, h = 0.6 * H, inside = [];
    boxes.forEach(function (b) {
      if (b[2] > x0 && b[0] < x0 + w && b[3] > y0 && b[1] < y0 + h) inside.push([Math.max(0, b[0] - x0), Math.max(0, b[1] - y0), Math.min(w, b[2] - x0) - 1, Math.min(h, b[3] - y0) - 1]);
    });
    return coverage(inside, w, h) >= 0.08;
  }

  // arrival is how much of a word is there: it starts a frame before it is sung.
  function arrival(w) { return function (now) { return ease.out((now - (w.start - 0.03)) / 0.2); }; }

  // shapeName is what a scene asked to draw: a piece of the kit, a drawing of the set, or what stands for a name nobody has.
  // A name nobody has and nothing near it is left out: nothing is drawn to fill.
  function shapeName(asked, pieces) {
    var name = String(asked === undefined || asked === null ? '' : asked).toLowerCase();
    var has = function (n) { return Object.prototype.hasOwnProperty.call(pieces, n) || Object.prototype.hasOwnProperty.call(window.Looks.drawings, n); };
    if (has(name)) return name;
    var other = window.Looks.alias[name];
    if (other && has(other)) { warn('unknown shape "' + asked + '": drawn as "' + other + '"'); return other; }
    var near = Object.keys(pieces).filter(function (k) { return distance(name, k) <= 1 && name.length > 3; })[0];
    if (near) { warn('unknown shape "' + asked + '": drawn as "' + near + '"'); return near; }
    warn('there is no shape "' + asked + '" and none near it: left out');
    return null;
  }

  // company is the pieces a scene with one piece alone has behind it: two or three of the scene before, or else of the one after.
  function company(planned, previous, next) {
    if (planned.length !== 1) return [];
    var seen = {}, out = [];
    seen[planned[0].name] = true;
    seen.figure = true; // a figure is someone, not something that keeps company
    ((previous && previous.kept) || []).concat(next || []).forEach(function (n) {
      if (out.length < 3 && !seen[n]) { seen[n] = true; out.push(n); }
    });
    return out;
  }

  // hop is the small jump a piece gives at its word, from 0 to 1 and back.
  function hop(t, said) {
    var u = (t - said) / 0.55;
    return said > 0.05 && u > 0 && u < 1 ? Math.sin(Math.PI * u) : 0;
  }

  // subpaths reads a path written with M, L, C and Z: the commands of each stroke, in the form the kits draw.
  function subpaths(d) {
    var out = [], one = null;
    (d.match(/[MLCZ]|-?\d*\.?\d+/g) || []).forEach(function (t) {
      if (t === 'M') { one = []; out.push(one); }
      if (one) one.push(/[MLCZ]/.test(t) ? t : Number(t));
    });
    return out;
  }

  // told keeps a scene to what its plan says (scene.objects): its pieces and no others, what its figure does, its shot and its large word. The
  // body of the scene, whoever wrote it, only says when things come and where the words stand.
  function told(verbs, s) {
    if (!s.objects || !s.objects.length) return { verbs: verbs, end: function () {} };
    var left = s.objects.slice(), figures = 0, shot = false, out = {};
    for (var k in verbs) out[k] = verbs[k];
    ['line', 'arrow', 'dot', 'rays', 'wave', 'hands', 'move', 'beat'].forEach(function (n) { out[n] = function () {}; });
    var shape = function (o, name) {
      var copy = {};
      for (var key in o) copy[key] = o[key];
      copy.name = name;
      if (name === 'figure') {
        copy.does = s.does;
        delete copy['with'];
        figures++;
      }
      verbs.shape(copy);
    };
    out.shape = function (o) {
      o = o || {};
      var name = String(o.name === undefined || o.name === null ? '' : o.name).toLowerCase();
      if (left.indexOf(name) < 0 && window.Looks.alias[name]) name = window.Looks.alias[name];
      var at = left.indexOf(name);
      if (at >= 0) left.splice(at, 1);
      else if (!(name === 'figure' && s.pair && figures === 1)) return;
      shape(o, name);
    };
    out.shot = function (o) {
      o = typeof o === 'string' ? { name: o } : o || {};
      shot = true;
      verbs.shot({ name: s.shot, main: s.objects[0], word: s.word || undefined, apart: o.apart });
    };
    out.words = function (line, o) {
      var copy = {};
      for (var key in o || {}) copy[key] = o[key];
      var has = !!s.word && !!line && !!line.words && line.words.some(function (w) { return plain(w.text) === plain(s.word); });
      if (has) {
        copy.accent = s.word;
        if (s.type && s.type.big === 'none') delete copy.big;
        else copy.big = copy.big || {};
      } else {
        delete copy.accent;
        delete copy.big;
      }
      verbs.words(line, copy);
    };
    return {
      verbs: out,
      end: function () {
        left.slice().forEach(function (name) { shape({ role: name === s.objects[0] ? 'main' : 'side' }, name); });
        left = [];
        if (s.pair && figures === 1) shape({ role: 'side' }, 'figure');
        if (!shot) out.shot({});
      }
    };
  }

  // bigSpot finds room for a large word wide by tall pixels, over none of the boxes of what the scene shows: in the middle of the top, to a side,
  // or smaller; null when it fits nowhere, and then it is not written.
  function bigSpot(wide, tall, boxes, W, H, at) {
    var sizes = [1, 0.75], places = [0.5, 0.22, 0.78];
    for (var i = 0; i < sizes.length; i++) {
      for (var j = 0; j < places.length; j++) {
        var w = wide * sizes[i], h = tall * sizes[i], half = w / 2 + 16;
        if (half * 2 > W) continue;
        var cx = clamp(places[j] * W, half, W - half), cy = at * H;
        var x0 = cx - w / 2 - 8, x1 = cx + w / 2 + 8, y0 = cy - h / 2 - 4, y1 = cy + h / 2 + 4;
        if (!boxes.some(function (b) { return b[0] < x1 && b[2] > x0 && b[1] < y1 && b[3] > y0; })) return { x: cx, y: cy, s: sizes[i] };
      }
    }
    return null;
  }

  // CELL is the side of a square of the mask of what stands before a large word; HIDDEN the most of a letter that may be behind it.
  var CELL = 8, HIDDEN = 0.12;

  // mask is how much of each square of a frame W by H is behind what stands before a large word, from 0 to 1, over the moments looked at: add
  // takes one of the moments, as a function that says whether a square is covered then.
  function mask(W, H, moments) {
    var cols = Math.ceil(W / CELL), rows = Math.ceil(H / CELL), data = new Float32Array(cols * rows);
    return {
      cols: cols, rows: rows,
      add: function (covered) {
        for (var y = 0; y < rows; y++) for (var x = 0; x < cols; x++) if (covered(x, y)) data[y * cols + x] += 1 / moments;
      },
      // over is how much of a box of the frame is covered
      over: function (x0, y0, x1, y1) {
        var n = 0, sum = 0;
        for (var y = Math.max(0, Math.floor(y0 / CELL)); y < Math.min(rows, Math.ceil(y1 / CELL)); y++) {
          for (var x = Math.max(0, Math.floor(x0 / CELL)); x < Math.min(cols, Math.ceil(x1 / CELL)); x++, n++) sum += data[y * cols + x];
        }
        return n ? sum / n : 0;
      }
    };
  }

  // aside moves a large word that stands behind the figure to a side until every letter of it can be read: the place nearest to want where none
  // is hidden, as large as it was to be, or smaller; where there is none, the one that hides the least of the worst letter. wide and tall are its
  // size at want; letters where each begins and ends, as parts of its width; band the rows of the box that the letters take, as parts of it, or
  // several such bands, each looked at on its own.
  function aside(want, wide, tall, letters, band, seen, W) {
    var best = null, least = 9, sizes = [1, 0.85, 0.7], bands = Array.isArray(band[0]) ? band : [band];
    for (var i = 0; i < sizes.length; i++) {
      var w = wide * sizes[i], h = tall * sizes[i];
      for (var d = 0; d < W; d += 2 * CELL) {
        for (var side = -1; side <= 1; side += 2) {
          var x = want.x + side * d, y = want.y, left = x - w / 2, top = y - h / 2;
          if (d > 0 && (left < 16 || left + w > W - 16)) continue;
          var worst = 0;
          for (var k = 0; k < letters.length; k++) {
            for (var b = 0; b < bands.length; b++) worst = Math.max(worst, seen.over(left + letters[k][0] * w, top + bands[b][0] * h, left + letters[k][1] * w, top + bands[b][1] * h));
          }
          var at = { x: x, y: y, s: want.s * sizes[i] };
          if (worst <= HIDDEN) return chosen(at, worst); // a hand that waves is there only at some of the moments
          if (worst < least) { least = worst; best = at; }
        }
      }
    }
    return chosen(best || want, least);
  }

  // TALLEST_INK is the most of the height of a vertical picture that the ink of a large word takes. PEEK is how far under the crown of a head the
  // word is wanted to end, and SHOWS the least it ends under it for the head to be seen before the word.
  var TALLEST_INK = 0.17, PEEK = 0.035, SHOWS = 0.008;

  // over places the large word of a vertical picture behind the cast, using the free width over its head: a long word takes that width and a short
  // one is as tall as there is room for. ink is the box of the ink of the word at the size it was made ({w, h}), with each letter in it as parts of
  // that box ([x0, y0, x1, y1]); head the crown of who is before it; top the first row the word may take. It gives the middle of the ink (x, y)
  // and how much larger than made (s): the largest, and the nearest to having the head before the foot of its letters, that hides no letter more
  // than HIDDEN. The head shows before it when that can be with the word at 0.7 of its size or more.
  function over(ink, head, top, seen) {
    var frame = window.Looks.frame, left = SAFE.left * frame.w, right = SAFE.right * frame.w, free = right - left;
    var foot = Math.max(head.y + PEEK * frame.h, top + 0.06 * frame.h);
    var most = Math.min(free / ink.w, Math.min(foot - top, TALLEST_INK * frame.h) / ink.h), best = null, least = 9;
    var passes = [{ from: head.y + SHOWS * frame.h, down: 0.7 }, { from: 0, down: 0.5 }];
    for (var pass = 0; pass < passes.length; pass++) {
      for (var k = 1; k > passes[pass].down - 0.01; k -= 0.05) {
        var s = most * k, w = ink.w * s, h = ink.h * s, x0 = left + w / 2, x1 = Math.max(x0, right - w / 2), places = [];
        var middle = clamp(head.x, x0, x1);
        for (var y = foot; y >= Math.max(top + h, passes[pass].from) - 0.5; y -= CELL) {
          places.push([middle, y]);
          for (var d = 2 * CELL; middle - d >= x0 || middle + d <= x1; d += 2 * CELL) {
            if (middle - d >= x0) places.push([middle - d, y]);
            if (middle + d <= x1) places.push([middle + d, y]);
          }
        }
        // to a side costs more than higher: the head stays before the word when it can
        var far = function (p) { return Math.abs(p[0] - middle) * 2 + (foot - p[1]); };
        places.sort(function (a, b) { return far(a) - far(b); });
        for (var n = 0; n < places.length; n++) {
          var lx = places[n][0] - w / 2, ly = places[n][1] - h, worst = 0;
          for (var i = 0; i < ink.letters.length; i++) {
            var l = ink.letters[i];
            worst = Math.max(worst, seen.over(lx + l[0] * w, ly + l[1] * h, lx + l[2] * w, ly + l[3] * h + CELL / 2)); // the line of the figure goes a little farther than its shapes
          }
          var at = { x: places[n][0], y: places[n][1] - h / 2, s: s };
          if (worst <= HIDDEN * 0.9) return chosen(at, worst);
          if (worst < least) { least = worst; best = at; }
        }
      }
    }
    return chosen(best || { x: frame.w / 2, y: top + ink.h * most / 2, s: most }, least);
  }

  // inked measures a text as it is drawn with the font of ctx: the box of its ink about the start of its baseline ({x, y, w, h}) and, as parts of
  // that box, the room of each of its letters: as wide as the letter and from the top of the word to its baseline.
  function inked(ctx, text) {
    var all = ctx.measureText(text), x = -all.actualBoundingBoxLeft, y = -all.actualBoundingBoxAscent;
    var w = all.actualBoundingBoxLeft + all.actualBoundingBoxRight || 1, h = all.actualBoundingBoxAscent + all.actualBoundingBoxDescent || 1;
    var letters = [], so = '';
    Array.from(text).forEach(function (c) {
      var from = ctx.measureText(so).width;
      so += c;
      var one = ctx.measureText(c);
      if (c.trim()) letters.push([(from - one.actualBoundingBoxLeft - x) / w, 0, (from + one.actualBoundingBoxRight - x) / w, -y / h]);
    });
    return { x: x, y: y, w: w, h: h, letters: letters };
  }

  // chosen keeps how much of its worst letter is hidden where a large word was put, for who checks that it can be read.
  function chosen(at, worst) {
    (window.__hidden = window.__hidden || []).push(worst);
    return at;
  }

  // lettersOf is where each letter of a text begins and ends, as parts of its width.
  function lettersOf(text, width) {
    var all = width(text) || 1, out = [], so = '';
    Array.from(text).forEach(function (c) {
      var from = width(so) / all;
      so += c;
      if (c.trim()) out.push([from, width(so) / all]);
    });
    return out;
  }

  window.__warnings = warnings;
  window.Looks = {
    bigSpot: bigSpot, SAFE: SAFE, upright: upright, rowsBySense: rowsBySense, mask: mask, aside: aside, over: over, inked: inked, lettersOf: lettersOf, CELL: CELL, viewAtEnd: viewAtEnd, drawings: {}, alias: {}, takes: {}, shapeName: shapeName, subpaths: subpaths, company: company, hop: hop,
    warn: warn, pulse: pulse, findSpot: findSpot, stays: stays, coverage: coverage, filled: filled, camera: camera, typeset: typeset, arrival: arrival, entrance: entrance, rowsOf: rowsOf, rng: rng, pick: pick, num: num, clamp: clamp, ease: ease, at: at, plain: plain,
    kit: function (f) { factory = f; },
    // history runs every scene without drawing anything and gives how each one ends: its shot, its main piece and the pieces it had.
    history: function (song, names) {
      var table = {};
      names.forEach(function (n) { table[n] = true; });
      var asked = song.scenes.map(function (s, i) {
        var shot = null, pieces = [], accent;
        var verbs = {};
        ['line', 'arrow', 'dot', 'rays', 'wave', 'move', 'hands', 'beat', 'camera', 'portal', 'stretch'].forEach(function (n) { verbs[n] = function () {}; });
        verbs.words = function (line, o) { if (accent === undefined && o && o.accent !== undefined) accent = o.accent; };
        verbs.shot = function (o) { shot = typeof o === 'string' ? { name: o } : o || {}; };
        verbs.shape = function (o) {
          o = o || {};
          var name = shapeName(o.name, table);
          if (name) pieces.push({ name: name, id: o.id, role: o.role, o: o });
        };
        var kept = told(verbs, s);
        try {
          if (scenes[i]) scenes[i](kept.verbs, sceneOf(song, i));
          kept.end();
        } catch (e) {
          warn('scene ' + (i + 1) + ': ' + e.message);
        }
        return { shot: shot, pieces: pieces, accent: accent };
      });
      var previous = null;
      return asked.map(function (a, i) {
        var out = window.Looks.shots.direct(i, a.shot, a.pieces, previous);
        var next = asked[i + 1] ? asked[i + 1].pieces.map(function (p) { return p.name; }) : [];
        var s = sceneOf(song, i);
        out.kept = a.pieces.map(function (p) { return p.name; });
        if (!s.set) out.kept = out.kept.concat(company(a.pieces, previous, next)); // a set needs no company
        else {
          var layout = window.Looks.sets.stage({ set: s.set, light: s.light, shot: out.shot, main: out.main, pieces: a.pieces, run: s.run, duration: s.duration,
            word: wordTime(s, a.shot, a.accent, (a.pieces[out.index] || {}).o), from: s.before === s.set && previous ? previous.view : null,
            above: !!s.type && s.type.place === 'above', free: !!song.no_letter });
          out.view = viewAtEnd(layout);
        }
        previous = out;
        return { shot: out.shot, main: out.main, kept: out.kept, view: out.view };
      });
    },
    scene: function (i, body) { scenes[i] = body; },
    // start builds the scenes once the fonts of the kit are there, and hands the clock to them.
    start: function (song, fonts) {
      var ready = Promise.all(fonts.map(function (f) { return document.fonts.load(f); })).then(function () {
        window.Looks.given = !!song.given;
        window.Looks.draft = !!song.draft; // small and quick, to choose from
        window.Looks.letter = !song.no_letter;
        window.Looks.bare = !!song.bare; // the room of the letter is kept and no line is written in it
        window.Looks.bareWord = !!song.bare_word; // but the large words are drawn: they are of the picture
        var kit = factory(document.getElementById('stage'));
        var previous = null; // the shot and the main piece of the scene before
        var made = song.scenes.map(function (s, i) {
          var scene = sceneOf(song, i);
          var one = kit.scene(scene, rng(1000 + i));
          var kept = !song.only || song.only.indexOf(i) >= 0 ? told(one.verbs, s) : { verbs: one.verbs, end: function () {} };
          try {
            if (scenes[i]) scenes[i](kept.verbs, scene);
            kept.end();
          } catch (e) {
            warn('scene ' + (i + 1) + ': ' + e.message);
          }
          return one;
        });
        // every scene is asked for before any is arranged: a lone piece keeps company with those of the scene before (the first one, of the next).
        // In the page of one scene only that one and the next are built: song.before says how the one before them ended.
        var shown = made.map(function (one, i) {
          if (song.only && song.only.indexOf(i) < 0) {
            previous = (song.before && song.before[i]) || null;
            return one;
          }
          previous = one.done(previous, made[i + 1] && made[i + 1].names ? made[i + 1].names() : []) || previous;
          if (previous) chosen.push({ shot: previous.shot, main: previous.main, kept: previous.kept, view: previous.view });
          return one;
        });
        if (kit.prepare) kit.prepare();
        built = { kit: kit, shown: shown };
        // __shots is the shot and the main piece of each scene.
        window.__shots = function () { return chosen; };
      });
      var last = 0, chosen = [];
      var seek = function (t) {
        t += song.offset || 0;
        last = t;
        var i = 0;
        while (i < song.scenes.length - 1 && t >= song.scenes[i + 1].start - 1e-9) i++;
        built.kit.draw(i, t - song.scenes[i].start);
      };
      window.__seek = function (t) { return ready.then(function () { seek(t); }); };
      // __words is every word placed by the scenes, with how visible it is now.
      window.__words = function () {
        var out = [];
        built.shown.forEach(function (one, k) {
          one.words().forEach(function (w) {
            out.push({ scene: k + 1, text: w.text, key: !!w.key, size: w.size, at: Math.round((song.scenes[k].start + w.start) * 1000) / 1000, alpha: w.alpha(last - song.scenes[k].start) });
          });
        });
        return out;
      };
      // __camera is where the camera of the scene on screen is now.
      // __figure is where the head, the hips, the hands and the feet of the figure are on the picture now.
      window.__figure = function () { var i = onScreen(); return built.kit.figure ? built.kit.figure(i, last - song.scenes[i].start) : []; };
      // __covering is what of the set or of the scene stands between who looks and the figure now.
      window.__covering = function () { var i = onScreen(); return built.kit.covering ? built.kit.covering(i, last - song.scenes[i].start) : []; };
      window.__behind = function () { return built.kit.behind ? built.kit.behind() : []; };
      window.__camera = function () {
        var i = 0;
        while (i < song.scenes.length - 1 && last >= song.scenes[i + 1].start - 1e-9) i++;
        return built.shown[i].camera(last - song.scenes[i].start);
      };
      var onScreen = function () {
        var i = 0;
        while (i < song.scenes.length - 1 && last >= song.scenes[i + 1].start - 1e-9) i++;
        return i;
      };
      // __ink is how much of the frame the drawing covers now (words apart); __overlap, how many parts of it reach into the small line.
      window.__ink = function () { var i = onScreen(); return built.kit.ink(i, last - song.scenes[i].start); };
      window.__overlap = function () { var i = onScreen(); return built.kit.overlap(i, last - song.scenes[i].start); };
      // __bigs is the boxes of the large words seen now, and the size of the picture they must be in.
      window.__bigs = function () { var i = onScreen(); return built.kit.bigs(i, last - song.scenes[i].start); };
      // __letters is where each word of the line read now stands on the frame.
      window.__letters = function () { var i = onScreen(); return built.kit.letters ? built.kit.letters(i, last - song.scenes[i].start) : []; };
      // __heights is how tall each piece of a scene stands, in metres of its set (the figure too).
      window.__heights = function (i) { return built.kit.heights(i); };
      // __pieces is the pieces on screen now, with the box each takes in pixels, and the boxes of the small lines being read.
      window.__pieces = function () { var i = onScreen(); return built.kit.pieces(i, last - song.scenes[i].start); };
      // __joins is how each scene goes into the next: what it asked for, or what was done when the kit refused it.
      window.__joins = function () { return built.shown.map(function (one) { var j = one.join(); return j ? j.kind : ''; }); };
      // __lines is the small lines as they were placed.
      window.__lines = function () {
        var out = [];
        built.shown.forEach(function (one, k) { (one.lines ? one.lines() : []).forEach(function (l) { out.push({ scene: k + 1, text: l.text, cleared: l.cleared }); }); });
        return out;
      };
      window.__ready = ready;
    }
  };
})();
