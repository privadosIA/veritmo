// Inked comic: the diagram's own drawing, inked. A brush line that swells and thins, areas of solid black, dots for the shade, two flat colours a
// light printed slightly off register, the line of the song in a caption box and the large word in heavy capitals. It moves on twos. It goes before
// the diagram kit: it tells it its skin (see diagram.js), gives the lights their colours and paints over each frame the kit draws.
(function () {
  // paper and accent are the two flat colours of each light; ink is the black; second draws what is inside a shape of the background, so that it is
  // known
  var LIGHTS = {
    day: { paper: '#f6c945', ink: '#141010', soft: '#2b2320', second: '#e0742c', accent: '#d9402a', glow: '#fff1b8' },
    night: { paper: '#3b5bb5', ink: '#0b0a14', soft: '#181a36', second: '#86a2ea', accent: '#ff9d2e', glow: '#ffe08a' },
    dawn: { paper: '#f08a6a', ink: '#1a0d18', soft: '#3d1f3c', second: '#b4527a', accent: '#5e2a78', glow: '#ffd27a' },
    rain: { paper: '#6fadb0', ink: '#0c171c', soft: '#1b3038', second: '#cfe8df', accent: '#e4523a', glow: '#f4e58c' }
  };
  // cream is the white of the page; the word being sung is red on it (lettering.go offers colours read on cream)
  var CREAM = '#fbf2dc', INK = '#0d0a0e', RED = '#d9402a', SUNG = '#c02a14';
  // INKS are the colours a person can give the letter (lettering.go comicInks)
  var INKS = { ink: '#0d0a0e', red: '#c02a14', indigo: '#3d4a78', wood: '#8a5a38', terracotta: '#c0603f', soft: '#6b6470' };
  var WOOD = '#a9642f', DARKWOOD = '#6b3820', SKINHEAD = '#e9d9ae', METAL = '#d8d2c0', GUITAR = '#e0933a', PAGE = '#f3e3b4';
  var W = Looks.frame.w, H = Looks.frame.h, NS = 'http://www.w3.org/2000/svg';

  var lum = function (hex) {
    var part = function (i) { var c = parseInt(hex.slice(1 + 2 * i, 3 + 2 * i), 16) / 255; return c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4); };
    return 0.2126 * part(0) + 0.7152 * part(1) + 0.0722 * part(2);
  };

  // ---- what the figure holds: it is the white of the page, so what it holds has its own colour and what tells it apart
  var HELD = {
    piano: function (n) { return n === 0 ? DARKWOOD : n < 3 ? WOOD : DARKWOOD; }, // the case, the lid and the keyboard's shelf, the legs
    drum: function (n) { return n === 0 ? '#c8382c' : SKINHEAD; },
    chair: function () { return WOOD; }, table: function () { return WOOD; }, door: function () { return DARKWOOD; },
    suitcase: function (n) { return n === 0 ? '#b4452f' : DARKWOOD; },
    book: function () { return PAGE; },
    guitar: function (n) { return n === 0 ? GUITAR : n === 3 ? INK : DARKWOOD; },
    umbrella: function () { return DARKWOOD; },
    candle: function (n) { return n === 0 ? DARKWOOD : '#f0c95a'; }
  };

  // the colour of a thing the scene brings: the white of the page, unless it is known by another
  var OBJECTS = { heart: '#c02a14', 'heart-broken': '#c02a14', balloon: '#d9402a', rose: '#d9402a', apple: '#d9402a', globe: '#5fa3b8', world: '#5fa3b8',
    sun: '#ffd27a', moon: '#ffe08a', star: '#ffe08a', stars: '#ffe08a', flame: '#ff8a2a', fire: '#ff8a2a', leaf: '#6f9e4c', tree: '#6f9e4c',
    plant: '#6f9e4c', bird: '#86a2ea', butterfly: '#e0742c', droplet: '#86c4dc', wave: '#86c4dc', key: '#f0c95a', crown: '#f0c95a', ring: '#f0c95a',
    bell: '#f0c95a', coins: '#f0c95a', campfire: '#ff8a2a',
    dog: '#c98a4b', cat: '#a39bb0', horse: '#a9673c', fish: '#ee8454', mountain: '#8f7aa6', kayak: '#e4523a',
    umbrella: '#e4523a', bus: '#f2b134', train: '#3f9c7a', bike: '#5fa3b8', sailboat: '#ef8a62', ship: '#b4452f', plane: '#9fc0d8',
    home: '#d98a5b', door: '#a9642f', window: '#ffd98a', bed: '#c96a7b', armchair: '#7a9a55', lamp: '#ffd27a', bulb: '#ffe08a', pencil: '#f0c95a',
    cup: '#d9644a', coffee: '#8a5a38', glass: '#a9dbe8', bottle: '#5f9e6e', mail: '#f0a58a', book: '#c0603f', phone: '#4f9a8c', camera: '#8d8697', guitar: '#e0933a' };

  // details are drawn over the solids, in the measures of each thing (figure.js BOXES and solids), so that they follow it from any side
  function details(h) {
    var at = Looks.figure.pointOn(h), rot = Looks.figure.rot, out = [];
    var area = function (pts, fill, width, shown) { out.push({ pts: pts, fill: fill, stroke: INK, width: width, shown: shown }); };
    var line = function (pts, stroke, width, shown) { out.push({ pts: pts, open: true, stroke: stroke || INK, width: width, shown: shown }); };
    // towards is whether a side of the thing whose outward way is v looks at who watches
    var towards = function (v) { return rot(h.q, v)[2] > 0.12; };
    // a face of a box: of the side "front", "back", "left" or "right", a point at u along it and y up
    var face = function (b, side) {
      var x0 = b[0] - b[3] / 2, x1 = b[0] + b[3] / 2, z0 = b[2] - b[5] / 2, z1 = b[2] + b[5] / 2;
      var out1 = { front: [0, 0, 1], back: [0, 0, -1], left: [-1, 0, 0], right: [1, 0, 0] }[side];
      return {
        seen: towards(out1),
        p: function (u, y) {
          if (side === 'front') return at(x0 + u * (x1 - x0), y, z1);
          if (side === 'back') return at(x1 - u * (x1 - x0), y, z0);
          if (side === 'left') return at(x0, y, z0 + u * (z1 - z0));
          return at(x1, y, z1 - u * (z1 - z0));
        }
      };
    };
    var rect = function (f, u0, u1, y0, y1) { return [f.p(u0, y0), f.p(u1, y0), f.p(u1, y1), f.p(u0, y1)]; };
    var sides = ['front', 'back', 'left', 'right'];
    var ring = function (r, y, from, to, steps) {
      var pts = [];
      for (var k = 0; k <= steps; k++) { var a = from + (to - from) * k / steps; pts.push(at(r * Math.cos(a), y, r * Math.sin(a))); }
      return pts;
    };

    if (h.name === 'piano') {
      var cabinet = [0, 1, -0.2, 2.6, 2, 0.6], shelf = [0, 0.98, 0.3, 2.6, 0.18, 0.55], lid = [0, 2.05, -0.18, 2.75, 0.14, 0.75];
      sides.forEach(function (side) {
        var f = face(cabinet, side), keys = face(shelf, side), top = face(lid, side);
        var wide = side === 'front' || side === 'back';
        // the panels of the case
        area(rect(f, wide ? 0.08 : 0.18, wide ? 0.92 : 0.82, 1.22, 1.84), WOOD, 0.8, f.seen);
        area(rect(f, wide ? 0.08 : 0.18, wide ? 0.92 : 0.82, 0.16, 0.76), WOOD, 0.8, f.seen && side !== 'front');
        line([top.p(0, 2.05), top.p(1, 2.05)], GUITAR, 1.4, top.seen); // the edge of the lid
        // the keys: on the side of who plays all of them; seen from a side, the end of the keyboard
        var shown = keys.seen && side !== 'back', count = side === 'front' ? 17 : 5;
        area(rect(keys, 0.03, 0.97, 0.93, 1.2), CREAM, 0.9, shown);
        for (var k = 1; k < count; k++) line([keys.p(0.03 + 0.94 * k / count, 0.93), keys.p(0.03 + 0.94 * k / count, 1.2)], INK, 0.45, shown);
        for (var b = 1; b < count; b++) {
          var black = b % 7 !== 3 && b % 7 !== 0, u = 0.03 + 0.94 * b / count, half = 0.94 / count * 0.3;
          area(rect(keys, u - half, u + half, 1.04, 1.2), INK, 0.3, shown && black);
        }
      });
    }
    if (h.name === 'drum') {
      // the front half of the shell, by the ways of its sides that look at who watches
      var front = [];
      for (var k = 0; k < 48; k++) {
        var a = k * Math.PI / 24;
        if (rot(h.q, [Math.cos(a), 0, Math.sin(a)])[2] > -0.05) front.push(k);
      }
      front.sort(function (i, j) { return at(Math.cos(i * Math.PI / 24), 0, Math.sin(i * Math.PI / 24))[0] - at(Math.cos(j * Math.PI / 24), 0, Math.sin(j * Math.PI / 24))[0]; });
      var around = function (r, y) { return front.map(function (k) { var a = k * Math.PI / 24; return at(r * Math.cos(a), y, r * Math.sin(a)); }); };
      var cords = [];
      for (var c = 0; c < front.length; c += 3) { var a1 = front[c] * Math.PI / 24; cords.push(at(1.01 * Math.cos(a1), (c / 3) % 2 ? 1.08 : 0.24, 1.01 * Math.sin(a1))); }
      line(cords, CREAM, 1.3);
      area(ring(0.93, 1.23, 0, 2 * Math.PI, 40), SKINHEAD, 1);
      line(ring(0.7, 1.24, 0, 2 * Math.PI, 40), DARKWOOD, 0.6);
      [[1.02, 1.17], [1.02, 0.17]].forEach(function (hoop) { line(around(hoop[0], hoop[1]), INK, 4.5); line(around(hoop[0], hoop[1]), METAL, 2); });
    }
    if (h.name === 'table') {
      sides.forEach(function (side) { var f = face([0, 1.3, 0, 2.4, 0.16, 1.2], side); line([f.p(0.03, 1.3), f.p(0.97, 1.3)], DARKWOOD, 1, f.seen); });
    }
    if (h.name === 'door') {
      sides.forEach(function (side) { var f = face([0, 2.37, 0, 1.44, 0.14, 0.3], side); line([f.p(0.04, 2.37), f.p(0.96, 2.37)], WOOD, 1.4, f.seen); });
    }
    if (h.name === 'suitcase') {
      sides.forEach(function (side) {
        var f = face([0, 0.82, 0, 2.2, 1.45, 0.65], side), wide = side === 'front' || side === 'back';
        area(rect(f, wide ? 0.18 : 0.4, wide ? 0.27 : 0.6, 0.1, 1.545), DARKWOOD, 0.6, f.seen);
        area(rect(f, 0.73, 0.82, 0.1, 1.545), DARKWOOD, 0.6, f.seen && wide);
        line([f.p(0, 1.15), f.p(1, 1.15)], INK, 0.8, f.seen);
      });
    }
    if (h.name === 'book') {
      [-0.56, 0.56].forEach(function (x) {
        ['front', 'back'].forEach(function (side) {
          var f = face([x, 0.82, -0.05, 1.1, 1.55, 0.12], side);
          line(rect(f, 0, 1, 0.045, 1.595).concat([f.p(0, 0.045)]), RED, 2.2, f.seen);
          for (var k = 0; k < 5; k++) line([f.p(0.14, 1.35 - 0.24 * k), f.p(k === 4 ? 0.6 : 0.86, 1.35 - 0.24 * k)], INK, 0.55, f.seen);
        });
      });
      line([at(0, 0.05, 0.03), at(0, 1.6, 0.03)], INK, 1.4);
    }
    if (h.name === 'guitar') {
      var y = 0.55;
      [-2.6, 0, 2.6].forEach(function (z) { line([at(16, y, z), at(-78, y, z * 0.7)], CREAM, 0.45); });
      area([at(15, y, -7), at(19, y, -7), at(19, y, 7), at(15, y, 7)], DARKWOOD, 0.6); // the bridge
      [-20, -30, -40, -50, -59].forEach(function (x) { line([at(x, y, -4), at(x, y, 4)], METAL, 0.6); }); // the frets
    }
    if (h.name === 'umbrella') {
      [0.22, 0.4, 0.6, 0.78].forEach(function (f) { line([at(0, 2.5, 0), at(-1.15 * Math.cos(Math.PI * f), 1.55, 0)], INK, 0.7); });
    }
    return out;
  }

  Looks.skin = {
    font: 'Fredoka', weight: 700, ink: INKS.ink, accent: INKS.red, boxed: true,
    fill: function (name, n) { return HELD[name] && HELD[name](n); },
    details: details,
    // the large word: heavy capitals, a black edge and a black shadow; a dark colour of the person's takes a cream edge
    big: { font: "'L-anton'", weight: 400, upper: true, fill: CREAM, shadow: INK, edge: function (chosen) { return chosen && lum(chosen) < 0.16 ? CREAM : INK; } }
  };
  Object.keys(LIGHTS).forEach(function (k) { Looks.diagramSets.palettes[k] = LIGHTS[k]; });

  // ---- over each frame
  var el = function (tag, attrs, parent) {
    var e = document.createElementNS(NS, tag);
    for (var k in attrs) e.setAttribute(k, attrs[k]);
    if (parent) parent.appendChild(e);
    return e;
  };
  var each = function (list, fn) { Array.prototype.forEach.call(list, fn); };
  // hash is a number from 0 to 1 that only depends on what it is given: the same moment is the same picture
  var hash = function (n) { var x = Math.sin(n * 127.1 + 311.7) * 43758.5453; return x - Math.floor(x); };
  // view reads where the camera of a scene has its drawing: a point [x, y] of the drawing is at [a x + e, d y + f] on the picture
  var view = function (cam) {
    var m = cam.transform.baseVal.consolidate();
    return m ? m.matrix : { a: 1, b: 0, c: 0, d: 1, e: 0, f: 0 };
  };

  var said = [], lights = []; // the seconds each word comes in and the light, of each scene
  var start = Looks.start;
  Looks.start = function (song, fonts) {
    said = song.scenes.map(function (s) {
      return (s.lines || []).reduce(function (all, l) { return all.concat(l.words.map(function (w) { return w.start - s.start; })); }, []);
    });
    lights = song.scenes.map(function (s) { return s.light || ''; });
    start(song, fonts);
  };
  // on twos: the pose of the twelfth of a second before, except that a word comes in at its time (40 ms late at most)
  function twos(i, t) {
    var at = Math.floor(t * 12 + 1e-6) / 12;
    (said[i] || []).forEach(function (s) { var due = s - 0.03; if (due > at && due <= t) at = due; });
    return at;
  }

  function filters(defs) {
    var size = 'filterUnits="userSpaceOnUse" x="0" y="0" width="' + W + '" height="' + H + '" color-interpolation-filters="sRGB"';
    // the dark of the drawing: what is inked
    var dark = function (result) { return '<feColorMatrix in="SourceGraphic" type="matrix" values="0 0 0 0 0.05  0 0 0 0 0.04  0 0 0 0 0.05  -4 -4 -4 6 -4.2" result="' + result + '"/>'; };
    // the swell of the line is the ink moved four ways and laid over itself: dilating it (feMorphology) took half of the time of the filter
    var moved = [[1.7, 0], [-1.7, 0], [0, 1.7], [0, -1.7]];
    var swollen = moved.map(function (d, k) { return '<feOffset in="lines" dx="' + d[0] + '" dy="' + d[1] + '" result="moved' + k + '"/>'; }).join('') +
      '<feMerge result="fat"><feMergeNode in="lines"/>' + moved.map(function (d, k) { return '<feMergeNode in="moved' + k + '"/>'; }).join('') + '</feMerge>';
    var text = '<filter id="brush" ' + size + '>' + dark('lines') + swollen +
      '<feTurbulence type="fractalNoise" baseFrequency="0.018" numOctaves="2" seed="7" result="noise"/>' +
      '<feColorMatrix in="noise" type="matrix" values="0 0 0 0 0  0 0 0 0 0  0 0 0 0 0  12 0 0 0 -5.6" result="patches"/>' +
      '<feComposite in="fat" in2="patches" operator="in" result="swell"/>' +
      '<feMerge result="inked"><feMergeNode in="SourceGraphic"/><feMergeNode in="swell"/></feMerge>' +
      '<feDisplacementMap in="inked" in2="noise" scale="5" xChannelSelector="R" yChannelSelector="G"/></filter>' +
      // a shadow is the shape it comes from, in black
      '<filter id="blacken"><feColorMatrix type="matrix" values="0 0 0 0 0.05  0 0 0 0 0.04  0 0 0 0 0.05  0 0 0 1 0"/></filter>' +
      // the plate of the second colour: the ink again, in that colour
      '<filter id="plate" ' + size + '>' + dark('lines') + '<feFlood flood-color="#ff3b1f" result="red"/><feComposite in="red" in2="lines" operator="in"/></filter>' +
      '<pattern id="dots" width="11" height="11" patternUnits="userSpaceOnUse" patternTransform="rotate(28)"><circle cx="5.5" cy="5.5" r="2.7" fill="' + INK + '"/></pattern>' +
      '<pattern id="finedots" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(58)"><circle cx="4" cy="4" r="1.5" fill="' + INK + '"/></pattern>';
    var doc = new DOMParser().parseFromString('<svg xmlns="' + NS + '">' + text + '</svg>', 'image/svg+xml');
    Array.prototype.slice.call(doc.documentElement.childNodes).forEach(function (n) { defs.appendChild(document.importNode(n, true)); });
  }

  function inked(kit, stage) {
    var svg = stage.querySelector('svg'), reading = svg.children[3], made = {}, casts = 0, caption = null, ready = false;

    function setup() {
      ready = true;
      svg.children[1].style.display = 'none'; // the grid of the drawing sheet
      each(svg.querySelectorAll('svg > g'), function (g) { if (g.getAttribute('opacity') === '0.6') g.style.display = 'none'; });
      filters(el('defs', {}, svg));
      // the panel: a white gutter and a black frame round the picture
      var frame = el('g', { fill: 'none' }, svg);
      el('rect', { x: 7, y: 7, width: W - 14, height: H - 14, stroke: CREAM, 'stroke-width': 14 }, frame);
      el('rect', { x: 16, y: 16, width: W - 32, height: H - 32, stroke: INK, 'stroke-width': 7 }, frame);
    }

    function sceneParts(i, cam) {
      var holder = cam.parentNode, pen = LIGHTS[lights[i]] || LIGHTS.day;
      var behind = el('g', {}, holder);
      holder.insertBefore(behind, cam);
      var sky = el('path', { fill: INK }, behind), skyDots = el('rect', { x: 0, width: W, fill: 'url(#finedots)', opacity: 0.55 }, behind);
      var ground = el('rect', { x: 0, width: W, fill: pen.accent, opacity: 0.62 }, behind);
      var groundDots = el('rect', { x: 0, width: W, fill: 'url(#dots)', opacity: 0.5 }, behind);
      var horizon = el('path', { fill: INK }, behind), shade = el('g', { fill: INK }, behind);
      // the off register plate, over the drawing
      var plate = el('g', { filter: 'url(#plate)', opacity: 0.6, style: 'mix-blend-mode:multiply' }, holder);
      holder.insertBefore(plate, cam.nextSibling);
      el('use', { href: '#cam' + i, transform: 'translate(4 2.5)' }, plate);
      return { sky: sky, skyDots: skyDots, ground: ground, groundDots: groundDots, horizon: horizon, shade: shade, pen: pen, dark: lights[i] === 'night' };
    }

    // brush is a band of ink with a ragged edge along y, thick to thin
    function brush(y, thick, seed) {
      var top = [], under = [];
      for (var k = 0; k <= 32; k++) {
        var x = W * k / 32;
        top.push((k ? 'L' : 'M') + x.toFixed(1) + ' ' + (y + (hash(seed + k) - 0.5) * 5).toFixed(1));
        under.unshift('L' + x.toFixed(1) + ' ' + (y + thick * (0.25 + hash(seed * 3 + k))).toFixed(1));
      }
      return top.join(' ') + under.join(' ') + 'Z';
    }

    // kinds marks the paths of a piece as the kit made them: the lines that draw it, the paper behind a closed one, a light, what its gesture adds
    function kinds(g, pen) {
      var paper = pen.paper.toLowerCase();
      each(g.children, function (n) {
        if (n.tagName !== 'path' || n.getAttribute('data-kind')) return;
        var kind = n.hasAttribute('pathLength') ? 'line' : n.getAttribute('stroke') !== 'none' ? 'extra'
          : (n.getAttribute('fill') || '').toLowerCase() === paper ? 'back' : 'glow';
        n.setAttribute('data-kind', kind);
      });
      var of = function (kind) { return g.querySelectorAll(':scope > [data-kind="' + kind + '"]'); };
      return { line: of('line'), back: of('back'), extra: of('extra') };
    }
    // a line has a paper behind it when the part is filled: the windows of a car are not
    var backed = function (line) {
      var n = line.previousElementSibling;
      while (n && n.getAttribute('data-kind') === 'glow') n = n.previousElementSibling;
      return !!n && n.getAttribute('data-kind') === 'back';
    };

    // tones fills the heart, the clock, the car and the cloud, and gives the shapes of the background their second tone
    function tones(cam, pen) {
      each(cam.querySelectorAll('g[data-piece]'), function (g) {
        var name = g.getAttribute('data-piece'), part = kinds(g, pen);
        var set = g.getAttribute('data-set') || (part.line.length && (part.line[0].getAttribute('stroke') || '').toLowerCase() === pen.soft.toLowerCase() ? 'yes' : 'no');
        g.setAttribute('data-set', set);
        if (name === 'heart') { // the drawing of the set leaves it open: the fill closes it
          each(part.line, function (n) { n.setAttribute('fill', RED); n.setAttribute('stroke', INK); });
        } else if (name === 'clock' || name === 'cloud') {
          each(part.back, function (n) { n.setAttribute('fill', CREAM); });
          each(part.line, function (n) { n.setAttribute('stroke', INK); });
          each(part.extra, function (n) { n.setAttribute('stroke', INK); });
        } else if (name === 'candle') { // the flame, the highest of its shapes, is lit
          var flame = Array.prototype.slice.call(part.back).sort(function (a, b) { return a.getBBox().y - b.getBBox().y; })[0];
          each(part.back, function (n) { n.setAttribute('fill', n === flame ? pen.glow : pen.second); });
          each(part.line, function (n) { n.setAttribute('stroke', INK); });
          each(part.extra, function (n) { n.setAttribute('stroke', pen.glow); });
        } else if (name === 'car') {
          each(part.back, function (n, k) { n.setAttribute('fill', Number(n.getAttribute('data-n') || k) ? INK : RED); });
          each(part.line, function (n) { if (!backed(n)) n.setAttribute('fill', CREAM); n.setAttribute('stroke', INK); });
        } else if (name === 'tree' && pen === LIGHTS.day) { // a crown in the dark tone is a hole in the sky of day
          each(part.back, function (n) { n.setAttribute('fill', pen.second); });
          each(part.line, function (n) { n.setAttribute('stroke', INK); });
        } else if (name === 'bed-lain') { // the bed under who lies: the mattress is seen against the wall, and the pillow against the mattress
          each(part.back, function (n, k) { n.setAttribute('fill', k < 2 ? pen.soft : k === 2 ? pen.second : CREAM); });
          each(part.line, function (n) { n.setAttribute('stroke', INK); });
        } else if (set !== 'yes') { // a thing of the scene is solid: its colour, and the second tone in what is inside it
          each(part.back, function (n) { n.setAttribute('fill', OBJECTS[name] || (Number(n.getAttribute('data-n')) ? pen.second : CREAM)); });
          each(part.line, function (n) { n.setAttribute('stroke', INK); });
          each(part.extra, function (n) { n.setAttribute('stroke', INK); });
        } else {
          // the first shape is the object and the others what is in it; the stakes of a fence are all alike, and the petals of a flower are its colour
          var tone = function (k) { return name === 'flower' || k && name !== 'fence' ? pen.second : pen.soft; };
          each(part.back, function (n, k) { n.setAttribute('fill', tone(k)); });
          each(part.line, function (n, k) { n.setAttribute('stroke', k ? pen.second : pen.soft); });
          each(part.extra, function (n) { n.setAttribute('stroke', pen.second); });
        }
      });
    }

    // cast lays under each figure its own shape, thrown on the floor from its feet: it takes the pose
    function cast(cam, one) {
      while (one.shade.firstChild) one.shade.removeChild(one.shade.firstChild);
      each(cam.querySelectorAll('g'), function (g) {
        if (!g.pose || !g.transform.baseVal.numberOfItems) return;
        var box = g.getBBox(), m = g.transform.baseVal.consolidate().matrix;
        if (!box.height) return;
        var low = box.y + box.height, feet = Math.max(m.b * box.x + m.d * low + m.f, m.b * (box.x + box.width) + m.d * low + m.f);
        g.id = g.id || 'figure' + (casts += 1);
        var v = view(cam);
        var thrown = el('g', { transform: 'matrix(' + [v.a, v.b, v.c, v.d, v.e, v.f].join(' ') + ') matrix(1 0 -0.65 -0.3 ' +
          (0.65 * feet).toFixed(2) + ' ' + (1.3 * feet).toFixed(2) + ')', filter: 'url(#blacken)' }, one.shade);
        el('use', { href: '#' + g.id }, thrown);
      });
    }

    function paint(i, cam, one) {
      var v = view(cam), floor = v.d * (H * 0.8) + v.f, pen = one.pen;
      one.ground.setAttribute('y', floor.toFixed(1));
      one.ground.setAttribute('height', Math.max(0, H - floor).toFixed(1));
      one.groundDots.setAttribute('y', (floor + (H - floor) * 0.45).toFixed(1));
      one.groundDots.setAttribute('height', Math.max(0, (H - floor) * 0.55).toFixed(1));
      one.horizon.setAttribute('d', brush(floor - 3, 9, 11 + i));
      // the dark overhead: solid at night, dots by day
      var high = one.dark ? H * 0.17 : 0, torn = ['M0 0H' + W];
      for (var k = 24; k >= 0; k--) torn.push('L' + (W * k / 24).toFixed(1) + ' ' + (high + hash(5 + i + k) * 34).toFixed(1));
      one.sky.setAttribute('d', high ? torn.join(' ') + 'Z' : '');
      one.skyDots.setAttribute('y', high);
      one.skyDots.setAttribute('height', Math.max(0, floor * 0.32 - high));
      // the paper of the figure is the white of the page
      var paper = pen.paper.toLowerCase();
      each(cam.querySelectorAll('[data-part]'), function (n) {
        if ((n.getAttribute('stroke') || '').toLowerCase() === paper) n.setAttribute('stroke', CREAM);
        if ((n.getAttribute('fill') || '').toLowerCase() === paper) n.setAttribute('fill', CREAM);
      });
      tones(cam, pen);
      // no soft shades: the paper does not fade under the line, a lamp throws a flat round of light, and the line of the set is heavy
      each(cam.parentNode.children, function (n) {
        if (n.tagName === 'rect' && /^url\(#(?!dots|finedots)/.test(n.getAttribute('fill') || '')) n.style.display = 'none';
      });
      each(svg.querySelectorAll('#lamplight stop'), function (stop, k) {
        stop.setAttribute('offset', [0, 0.42, 0.43, 1][k]);
        stop.setAttribute('stop-opacity', [0.55, 0.55, 0, 0][k]);
      });
      cam.setAttribute('stroke-width', (Number(cam.getAttribute('stroke-width')) * 1.5).toFixed(3));
      cast(cam, one);
    }

    // boxed lays the caption box round the words of the line there are now
    function boxed() {
      if (!caption) {
        caption = el('rect', { fill: CREAM, stroke: INK, 'stroke-width': 5 });
        svg.insertBefore(caption, reading);
      }
      var box = null, shown = {};
      var unseen = function (node) {
        var style = getComputedStyle(node);
        return style.display === 'none' || style.visibility === 'hidden' || Number(style.opacity) === 0;
      };
      // in a vertical picture the box of a line has its width and its place from its first word, and grows down a row at a time: a line with a word
      // on the screen takes all of them across and at the top, and at the foot only the rows that have begun
      var begun = {}, row = function (g) { return g.getAttribute('data-line') + ' ' + g.querySelector('text').getAttribute('y'); };
      if (Looks.frame.tall) each(reading.querySelectorAll('[data-line]'), function (g) {
        for (var up = g; up && up !== reading; up = up.parentNode) if (unseen(up)) return;
        shown[g.getAttribute('data-line')] = true;
        begun[row(g)] = true;
      });
      each(reading.querySelectorAll('text'), function (t) {
        // the lines of other scenes are in the group too, hidden
        var whole = Looks.frame.tall && t.closest('[data-line]');
        if (whole && !shown[whole.getAttribute('data-line')]) return;
        for (var up = whole ? whole.parentNode : t; up && up !== reading; up = up.parentNode) {
          var style = getComputedStyle(up);
          if (style.display === 'none' || style.visibility === 'hidden' || Number(style.opacity) === 0) return;
        }
        if (!t.textContent.trim()) return;
        var b = t.getBBox();
        if (!b.width) return;
        var r = [b.x, b.y, b.x + b.width, whole && !begun[row(whole)] ? 0 : b.y + b.height]; // a row not yet begun adds nothing to the foot
        box = box ? [Math.min(box[0], r[0]), Math.min(box[1], r[1]), Math.max(box[2], r[2]), Math.max(box[3], r[3])] : r;
      });
      caption.style.display = box ? '' : 'none';
      if (!box) return;
      caption.setAttribute('x', box[0] - 20);
      caption.setAttribute('y', box[1] - 6);
      caption.setAttribute('width', box[2] - box[0] + 40);
      caption.setAttribute('height', box[3] - box[1] + 12);
    }

    var plain = kit.draw.bind(kit);
    kit.draw = function (i, t) {
      var at = twos(i, t);
      plain(i, at);
      if (!ready) setup();
      // at a join the next scene is there too: both are inked
      [i, i + 1].forEach(function (k) {
        var cam = svg.querySelector('#cam' + k);
        if (!cam || cam.parentNode.style.display === 'none') return;
        made[k] = made[k] || sceneParts(k, cam);
        paint(k, cam, made[k]);
        cam.parentNode.setAttribute('filter', 'url(#brush)');
      });
      boxed();
    };
    return kit;
  }

  var register = Looks.kit;
  Looks.kit = function (factory) { register(function (stage) { return inked(factory(stage), stage); }); };
})();
