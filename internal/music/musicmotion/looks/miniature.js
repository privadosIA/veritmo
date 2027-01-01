// Miniature: small solid pieces on a table, shallow focus and a slow camera. three.js drawn on the CPU.
// There is one table, and each scene stands on it far from the others: a join draws the next scene over this one (through a window, or along a thread), so no
// piece of one scene can ever stand between the camera and another. Large words are drawn last, over everything.
// A place is [x, depth] from 0 to 1 over the ground of the scene, and `up` is the height over it (in parts of the height of the frame).
Looks.kit(function (stage) {
  var W = Looks.frame.w, FULL = Looks.frame.h, FONT = 'Grotesk';
  // The table fills its world: no corner of the picture stays free for as long as a line is sung. So the small line has a band of its own under the
  // picture, and the picture is H tall.
  // A vertical picture has no band: its line always goes over it.
  var TALL = Looks.frame.tall, BAND = Looks.letter && !TALL ? 104 : 0, LAYOUT = FULL - BAND;
  // H is the rows the renderer draws now: LAYOUT, or all the frame in a scene whose line goes over the picture (see frame)
  var H = LAYOUT;
  // without a line there is no band: the picture is as wide as with it, and shows more above and below
  var WIDER = Looks.letter || TALL ? 1 : FULL / (FULL - 104);
  var UW = 16, UH = 9, FOV = 35, AWAY = 15; // the ground of a scene in units, and how far the camera is at zoom 1
  var COLOURS = { cream: 0xf3e9d2, terracotta: 0xc0603f, sage: 0x8ba07a, indigo: 0x3d4a78, mustard: 0xe0a53a, wood: 0x8a5a38, red: 0xc8382c };
  var clamp = Looks.clamp, ease = Looks.ease, num = Looks.num;
  var css = function (c) { return '#' + ('000000' + c.toString(16)).slice(-6); };
  var channels = function (hex) { var n = parseInt(hex.slice(1), 16); return [n >> 16 & 255, n >> 8 & 255, n & 255]; };
  var luminance = function (hex) { var c = channels(hex); return (0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]) / 255; };
  var darker = function (hex) { return '#' + channels(hex).map(function (v) { return ('0' + Math.round(v * 0.42).toString(16)).slice(-2); }).join(''); };

  stage.style.position = 'relative';
  var renderer = new THREE.WebGLRenderer({ antialias: false, alpha: true, preserveDrawingBuffer: true });
  renderer.setSize(W, H);
  renderer.shadowMap.enabled = true;
  if (Looks.draft) renderer.setPixelRatio(0.4);
  renderer.shadowMap.type = THREE.PCFSoftShadowMap;
  stage.appendChild(renderer.domElement);
  renderer.setClearColor(0x000000, 0);
  var over = document.createElement('canvas');
  over.width = W;
  over.height = FULL;
  over.style.cssText = 'position:absolute;left:0;top:0';
  stage.appendChild(over);
  var ctx = over.getContext('2d');

  var world = new THREE.Scene();
  var wood = new THREE.Color(0x8a6240); // the colour of the wood, should the table ever end in the picture
  world.background = wood;
  var camera = new THREE.PerspectiveCamera(FOV, W / H, 0.1, 200);
  var hemi = new THREE.HemisphereLight(0xfff1de, 0x8a6a58, 0.66);
  world.add(hemi);
  var sun = new THREE.DirectionalLight(0xffdfb0, 0.68);
  sun.castShadow = true;
  sun.shadow.mapSize.set(1536, 1536);
  sun.shadow.bias = -0.0006;
  sun.shadow.normalBias = 0.02;
  world.add(sun, sun.target);
  var sunFrom = [-0.55, 1.1, 0.7], behind = null; // where the sun of the scene looked at is, and what stands behind it
  function lightOn(at, reach) {
    sun.position.set(at.x + reach * sunFrom[0], reach * sunFrom[1], at.z + reach * sunFrom[2]);
    sun.target.position.set(at.x, 0, at.z);
    var c = sun.shadow.camera;
    c.left = c.bottom = -reach;
    c.right = c.top = reach;
    c.near = 0.1;
    c.far = reach * 4;
    c.updateProjectionMatrix();
  }

  function texture(w, h, paint) {
    var c = document.createElement('canvas');
    c.width = w;
    c.height = h;
    paint(c.getContext('2d'), w, h);
    var t = new THREE.CanvasTexture(c);
    t.anisotropy = 4;
    return t;
  }

  // the table: planks of wood. It goes along under the camera, by whole planks, so that no scene ever stands off its end
  var table;
  (function () {
    var chance = Looks.rng(12);
    var t = texture(1024, 1024, function (c, w, h) {
      for (var i = 0; i < 8; i++) {
        var y = i * h / 8, v = Math.floor(chance() * 18);
        c.fillStyle = 'rgb(' + (168 - v) + ',' + (124 - v) + ',' + (86 - v) + ')';
        c.fillRect(0, y, w, h / 8);
        c.strokeStyle = 'rgba(80,48,28,0.25)';
        for (var k = 0; k < 26; k++) {
          c.beginPath();
          var yy = y + chance() * h / 8;
          c.moveTo(0, yy);
          c.bezierCurveTo(w * 0.3, yy + chance() * 14 - 7, w * 0.6, yy + chance() * 14 - 7, w, yy);
          c.stroke();
        }
        c.fillStyle = 'rgba(50,28,16,0.45)';
        c.fillRect(0, y, w, 3);
      }
    });
    t.wrapS = t.wrapT = THREE.RepeatWrapping;
    t.repeat.set(32, 32);
    table = new THREE.Mesh(new THREE.PlaneGeometry(800, 800), new THREE.MeshLambertMaterial({ map: t }));
    table.rotation.x = -Math.PI / 2;
    table.receiveShadow = true;
    world.add(table);
  })();

  // ---- the lens: what is near and far from the point the camera looks at goes soft, and the top and bottom of the frame too
  var target = new THREE.WebGLRenderTarget(W, LAYOUT, { minFilter: THREE.LinearFilter, magFilter: THREE.LinearFilter });
  target.depthTexture = new THREE.DepthTexture(W, LAYOUT);
  var lensScene = new THREE.Scene(), lensCamera = new THREE.OrthographicCamera(-1, 1, 1, -1, 0, 1);
  var lens = new THREE.ShaderMaterial({
    uniforms: { picture: { value: target.texture }, depth: { value: target.depthTexture }, focus: { value: AWAY }, near: { value: camera.near }, far: { value: camera.far }, tall: { value: LAYOUT }, dusk: { value: 0 } },
    vertexShader: 'varying vec2 uvv; void main(){ uvv = uv; gl_Position = vec4(position.xy, 0.0, 1.0); }',
    fragmentShader: [
      'uniform sampler2D picture; uniform sampler2D depth; uniform float focus, near, far, tall, dusk; varying vec2 uvv;',
      'float dist(vec2 p){ float d = texture2D(depth, p).x * 2.0 - 1.0; return 2.0 * near * far / (far + near - d * (far - near)); }',
      'float soft(vec2 p){ float d = dist(p); float a = abs(d - focus) / focus; float band = max(0.0, abs(p.y - 0.5) - ' + (TALL ? '0.36' : '0.24') + ');',
      '  return clamp(max(0.0, a - 0.07) * 26.0 + band * 22.0, 0.7, 9.0); }',
      'void main(){ float r = soft(uvv); vec3 sum = texture2D(picture, uvv).rgb; float n = 1.0;',
      '  for (int i = 1; i < 30; i++) { float a = float(i) * 2.39996; float k = sqrt(float(i) / 30.0);',
      '    vec2 p = uvv + vec2(cos(a), sin(a)) * k * r / vec2(' + W + '.0, tall);',
      '    float w = clamp(soft(p) / r, 0.15, 1.0); sum += texture2D(picture, p).rgb * w; n += w; }',
      '  vec3 c = sum / n; vec2 q = uvv - 0.5; c *= 1.0 - dot(q, q) * 0.42; c *= 1.0 - 0.08 * dusk;',
      '  gl_FragColor = vec4(c, 1.0); }'
    ].join('\n'),
    depthTest: false, depthWrite: false
  });
  lensScene.add(new THREE.Mesh(new THREE.PlaneGeometry(2, 2), lens));

  // frame sets how much of the frame a scene draws. A scene whose line goes over the picture keeps the framing of the others, so nothing of it
  // moves or changes size, and sees further down: the floor goes on under the line.
  function frame(one) {
    var rows = one.veil ? FULL : LAYOUT;
    if (rows === H) return;
    H = rows;
    renderer.setSize(W, H);
    target.setSize(W, H);
    lens.uniforms.tall.value = H;
    if (H === LAYOUT) camera.clearViewOffset();
    else camera.setViewOffset(W, LAYOUT, 0, 0, W, H);
  }

  // ---- pieces
  function matte(colour, extra) {
    var o = { color: colour };
    for (var k in extra) o[k] = extra[k];
    return new THREE.MeshLambertMaterial(o);
  }
  function mesh(geometry, material, parent, x, y, z) {
    var m = new THREE.Mesh(geometry, material);
    m.position.set(x || 0, y || 0, z || 0);
    m.castShadow = m.receiveShadow = true;
    if (parent) parent.add(m);
    return m;
  }
  // wheel is a tyre with two spokes on its face, so that it is seen to turn
  function wheel(r, wide, material, parent, x, y, z) {
    var g = new THREE.Group(), face = z > 0 ? 1 : -1;
    g.position.set(x, y, z);
    g.userData.part = 'wheel';
    disc(r, wide, material, g, 0, 0, 0).rotation.x = Math.PI / 2;
    [0, Math.PI / 2].forEach(function (a) { block(r * 1.6, r * 0.2, 0.02, matte(COLOURS.cream), g, 0, 0, face * (wide / 2 + 0.01)).rotation.z = a; });
    parent.add(g);
  }
  function block(w, h, d, material, parent, x, y, z) { return mesh(new THREE.BoxGeometry(w, h, d), material, parent, x, y, z); }
  function disc(r, h, material, parent, x, y, z) { return mesh(new THREE.CylinderGeometry(r, r, h, 48), material, parent, x, y, z); }
  function slab(shape, deep, material, parent) {
    return mesh(new THREE.ExtrudeGeometry(shape, { depth: deep, bevelEnabled: true, bevelSize: 0.03, bevelThickness: 0.03, bevelSegments: 2, curveSegments: 24 }), material, parent);
  }

  var photo = function (n) {
    var skies = ['#9cc4d6', '#e7b48a', '#aab0d8'];
    return texture(384, 288, function (c, w, h) {
      c.fillStyle = skies[n % 3];
      c.fillRect(0, 0, w, h);
      c.fillStyle = '#f2c14e';
      c.beginPath();
      c.arc(w * 0.74, h * 0.28, 30, 0, 7);
      c.fill();
      c.fillStyle = '#7d946c';
      c.beginPath();
      c.moveTo(0, h);
      c.lineTo(0, h * 0.62);
      c.quadraticCurveTo(w * 0.25, h * 0.25, w * 0.52, h * 0.7);
      c.quadraticCurveTo(w * 0.75, h * 0.42, w, h * 0.66);
      c.lineTo(w, h);
      c.fill();
      c.fillStyle = '#a7603f';
      c.beginPath();
      c.moveTo(0, h);
      c.quadraticCurveTo(w * 0.5, h * 0.66, w, h * 0.9);
      c.lineTo(w, h);
      c.fill();
    });
  };
  var written = function (seed) {
    var chance = Looks.rng(seed);
    return texture(256, 340, function (c, w, h) {
      c.fillStyle = '#f7efdc';
      c.fillRect(0, 0, w, h);
      c.strokeStyle = '#4a4258';
      c.lineWidth = 6;
      c.lineCap = 'round';
      for (var y = 52; y < h - 30; y += 34) {
        var x = 30, end = 120 + chance() * 100;
        c.beginPath();
        c.moveTo(x, y);
        for (; x < end; x += 12) c.lineTo(x, y + (chance() - 0.5) * 7);
        c.stroke();
      }
    });
  };

  // Each maker builds a piece of size 1 standing on the ground at 0,0,0 and facing +z; it gives the parts that light, beat or move.
  var MAKERS = {
    // an open house: the window is a real hole, and what stands inside is seen through it
    house: function (g, main) {
      var wall = matte(main), roof = matte(COLOURS.terracotta), dark = matte(COLOURS.wood), inside = matte(0xffd9a0, { emissive: 0x6b4420 });
      var w = 5.2, h = 3.3, d = 3.2, t = 0.16;
      var hole = { x: -0.55, y: 1.62, w: 2.5, h: 1.41 };
      var front = d / 2, lo = hole.y - hole.h / 2, hi = hole.y + hole.h / 2, left = hole.x - hole.w / 2, right = hole.x + hole.w / 2;
      block(left + w / 2, h, t, wall, g, (left - w / 2) / 2, h / 2, front);
      block(w / 2 - right, h, t, wall, g, (right + w / 2) / 2, h / 2, front);
      block(hole.w, lo, t, wall, g, hole.x, lo / 2, front);
      block(hole.w, h - hi, t, wall, g, hole.x, (h + hi) / 2, front);
      block(w, h, t, inside, g, 0, h / 2, -d / 2);
      block(t, h, d, inside, g, -w / 2, h / 2, 0);
      block(t, h, d, inside, g, w / 2, h / 2, 0);
      block(w, 0.05, d, matte(0xb98a5e), g, 0, 0.03, 0);
      [-1, 1].forEach(function (s) {
        var tri = new THREE.Shape();
        tri.moveTo(-w / 2, 0);
        tri.lineTo(w / 2, 0);
        tri.lineTo(0, 1.55);
        slab(tri, t * 0.6, wall, g).position.set(0, h, s * d / 2 - 0.05);
        var side = block(Math.hypot(w / 2, 1.55) + 0.35, 0.18, d + 0.5, roof, g, s * w / 4 * 1.04, h + 0.82, 0);
        side.rotation.z = -s * Math.atan2(1.55, w / 2);
      });
      block(0.45, 1.1, 0.45, roof, g, 1.5, h + 1.3, -0.4);
      var room = block(w - 0.4, h - 0.3, 0.02, matte(0xffd9a0, { emissive: 0x6b4420 }), g, 0, h / 2, -d / 2 + t);
      room.userData.part = 'window';
      // the desk of the studio, where the clock of the next scene stands
      block(2.4, 0.08, 0.9, dark, g, hole.x, 1.14, -0.45);
      [-1.1, 1.1].forEach(function (x) { block(0.08, 1.1, 0.08, dark, g, hole.x + x, 0.55, -0.45); });
      // the frame of the window, its sill and the door
      var f = matte(COLOURS.cream);
      block(hole.w + 0.24, 0.12, 0.3, f, g, hole.x, hi + 0.06, front);
      block(hole.w + 0.34, 0.14, 0.4, f, g, hole.x, lo - 0.07, front + 0.05);
      block(0.12, hole.h, 0.3, f, g, left - 0.06, hole.y, front);
      block(0.12, hole.h, 0.3, f, g, right + 0.06, hole.y, front);
      block(0.9, 1.7, 0.1, dark, g, 1.75, 0.85, front + 0.1);
      mesh(new THREE.SphereGeometry(0.07, 12, 8), matte(COLOURS.mustard), g, 1.45, 0.85, front + 0.2);
      var glow = new THREE.PointLight(0xffb45a, 0.9, 9, 1.6);
      glow.position.set(hole.x, 2.7, 0.9);
      g.add(glow);
      return { height: 4.9, glow: glow, pane: { x: hole.x, y: hole.y, z: front, w: hole.w, h: hole.h } };
    },
    frame: function (g, main, n) {
      block(1.5, 1.14, 0.09, matte(main), g, 0, 0.57, 0);
      mesh(new THREE.PlaneGeometry(1.3, 0.96), matte(0xffffff, { map: photo(n), emissive: 0x262626 }), g, 0, 0.57, 0.05);
      block(0.12, 0.8, 0.06, matte(COLOURS.wood), g, 0, 0.36, -0.22).rotation.x = 0.45;
      return { height: 1.14 };
    },
    page: function (g, main, n) {
      block(0.86, 1.14, 0.03, matte(main), g, 0, 0.57, 0);
      mesh(new THREE.PlaneGeometry(0.8, 1.08), matte(0xffffff, { map: written(40 + n) }), g, 0, 0.57, 0.02);
      return { height: 1.14 };
    },
    clock: function (g, main) {
      var body = disc(1.0, 0.24, matte(COLOURS.wood), g, 0, 1.12, 0);
      body.rotation.x = Math.PI / 2;
      var face = disc(0.89, 0.04, matte(main, { emissive: 0x4a4438 }), g, 0, 1.12, 0.12);
      face.rotation.x = Math.PI / 2;
      mesh(new THREE.TorusGeometry(0.93, 0.055, 12, 64), matte(COLOURS.mustard), g, 0, 1.12, 0.13);
      for (var i = 0; i < 12; i++) {
        var a = i / 12 * 2 * Math.PI;
        block(0.035, i % 3 ? 0.09 : 0.17, 0.02, matte(COLOURS.indigo), g, Math.sin(a) * 0.76, 1.12 + Math.cos(a) * 0.76, 0.15).rotation.z = -a;
      }
      block(0.9, 0.14, 0.5, matte(COLOURS.wood), g, 0, 0.07, 0);
      [[0.45, 0.075, COLOURS.indigo, 0.7], [0.72, 0.045, COLOURS.red, 0]].forEach(function (h) {
        var pivot = new THREE.Group();
        pivot.position.set(0, 1.12, 0.17);
        pivot.rotation.z = -h[3];
        pivot.userData.part = 'hand';
        block(h[1], h[0], 0.03, matte(h[2]), pivot, 0, h[0] / 2, 0);
        g.add(pivot);
      });
      return { height: 2.12, centre: { x: 0, y: 1.12, z: 0.17 }, radius: 0.89 };
    },
    leaf: function (g, main) {
      var s = new THREE.Shape();
      s.moveTo(-0.5, 0);
      s.quadraticCurveTo(-0.15, 0.42, 0.5, 0.06);
      s.quadraticCurveTo(0.05, -0.4, -0.5, 0);
      var leaf = new THREE.Group();
      leaf.position.set(0, 0.6, 0);
      leaf.rotation.z = 1.15;
      slab(s, 0.06, matte(main), leaf);
      block(1.05, 0.035, 0.02, matte(COLOURS.wood), leaf, -0.04, 0.01, 0.1).rotation.z = 0.05;
      block(0.06, 0.2, 0.06, matte(COLOURS.wood), g, -0.2, 0.08, 0);
      g.add(leaf);
      return { height: 1.1 };
    },
    note: function (g, main) {
      var head = mesh(new THREE.SphereGeometry(0.22, 24, 16), matte(main), g, 0, 0.2, 0);
      head.scale.set(1.25, 0.9, 0.8);
      block(0.055, 0.9, 0.055, matte(main), g, 0.24, 0.66, 0);
      block(0.34, 0.09, 0.055, matte(main), g, 0.4, 1.0, 0).rotation.z = -0.55;
      return { height: 1.15 };
    },
    // standing on its end: it is built lying, its sound hole at 0,0, the body to the right and the neck to the left, and then raised
    guitar: function (stood, main) {
      var k = 0.06, body = new THREE.Shape(), up = new THREE.Group(), g = new THREE.Group();
      up.position.set(0, 36 * k, 0);
      up.rotation.z = -Math.PI / 2 + 0.3;
      g.rotation.x = Math.PI / 2;
      up.add(g);
      stood.add(up);
      body.moveTo(-20 * k, 0);
      [[-20, 13, -15, 19, -8, 19], [-1, 19, 0, 14, 5, 14], [11, 14, 11, 25, 22, 25], [32, 25, 36, 13, 36, 0], [36, -13, 32, -25, 22, -25],
        [11, -25, 11, -14, 5, -14], [0, -14, -1, -19, -8, -19], [-15, -19, -20, -13, -20, 0]].forEach(function (c) {
        body.bezierCurveTo(c[0] * k, c[1] * k, c[2] * k, c[3] * k, c[4] * k, c[5] * k);
      });
      var box = slab(body, 0.34, matte(main), g);
      box.rotation.x = -Math.PI / 2;
      disc(9.5 * k, 0.03, matte(COLOURS.wood), g, 0, 0.385, 0);
      disc(7.5 * k, 0.035, matte(0x2a1a14), g, 0, 0.39, 0);
      block(50 * k, 0.16, 7.4 * k, matte(COLOURS.wood), g, -41 * k, 0.4, 0);
      for (var i = 0; i < 7; i++) block(0.03, 0.02, 7.4 * k, matte(COLOURS.cream), g, (-62 + i * 7) * k, 0.49, 0);
      block(19 * k, 0.18, 13 * k, matte(COLOURS.wood), g, -75 * k, 0.39, 0);
      for (var j = 0; j < 3; j++) {
        [-1, 1].forEach(function (s) { disc(0.1, 0.09, matte(COLOURS.cream), g, (-82 + j * 6) * k, 0.4, s * 9 * k); });
      }
      block(3.5 * k, 0.14, 18 * k, matte(COLOURS.wood), g, 21.5 * k, 0.45, 0);
      [-1, 1].forEach(function (s) { block(102 * k, 0.015, 0.02, matte(COLOURS.cream), g, -31 * k, 0.54, s * 2.4 * k); });
      return { height: 100 * k };
    },
    tree: function (g, main) {
      block(0.16, 0.5, 0.16, matte(COLOURS.wood), g, 0, 0.25, 0);
      mesh(new THREE.ConeGeometry(0.5, 0.9, 20), matte(main), g, 0, 0.9, 0);
      mesh(new THREE.ConeGeometry(0.38, 0.75, 20), matte(main), g, 0, 1.35, 0);
      return { height: 1.72 };
    },
    // a lamp with a round shade, the sun of a model
    sun: function (g, main) {
      block(0.06, 1.4, 0.06, matte(COLOURS.wood), g, 0, 0.7, 0).userData.part = 'post';
      mesh(new THREE.SphereGeometry(0.42, 32, 20), matte(main, { emissive: 0x7a4c10 }), g, 0, 1.55, 0).userData.part = 'ball';
      return { height: 1.95 };
    }
  };
  var SOLID = {
    building: function (g, main) {
      var wall = matte(main), dark = matte(COLOURS.indigo, { emissive: 0x1a1a30 }), lit = matte(0xffd9a0, { emissive: 0x80541c });
      block(1.4, 3.2, 1.1, wall, g, 0, 1.6, 0);
      block(1.55, 0.14, 1.25, matte(COLOURS.terracotta), g, 0, 3.27, 0);
      for (var r = 0; r < 4; r++) {
        for (var c = 0; c < 3; c++) {
          var pane = block(0.24, 0.38, 0.04, (r * 3 + c) % 4 === 1 ? lit : dark, g, -0.42 + c * 0.42, 0.75 + r * 0.66, 0.56);
          pane.userData = { part: 'window', lit: lit, dark: dark };
        }
      }
      block(0.34, 0.5, 0.06, matte(COLOURS.wood), g, 0, 0.25, 0.57);
      return { height: 3.34 };
    },
    car: function (g, main) {
      var paint = matte(main), glass = matte(0x9cc4d6, { emissive: 0x20303a }), tyre = matte(0x2a2230);
      block(2.6, 0.55, 1.2, paint, g, 0, 0.62, 0);
      block(1.35, 0.55, 1.12, paint, g, -0.15, 1.15, 0);
      block(0.55, 0.36, 1.16, glass, g, -0.5, 1.17, 0);
      block(0.55, 0.36, 1.16, glass, g, 0.2, 1.17, 0);
      [-0.85, 0.85].forEach(function (x) { [-0.6, 0.6].forEach(function (z) { wheel(0.34, 0.22, tyre, g, x, 0.34, z); }); });
      mesh(new THREE.SphereGeometry(0.11, 12, 8), matte(0xfff1b0, { emissive: 0x8a7420 }), g, 1.32, 0.66, 0.34);
      return { height: 1.45 };
    },
    train: function (g, main) {
      var paint = matte(main), trim = matte(COLOURS.mustard), tyre = matte(0x2a2230);
      var boiler = disc(0.55, 1.6, paint, g, 0.35, 0.95, 0);
      boiler.rotation.z = Math.PI / 2;
      block(0.95, 1.5, 1.1, paint, g, -0.9, 1.15, 0);
      block(1.1, 0.14, 1.25, matte(COLOURS.terracotta), g, -0.9, 1.96, 0);
      block(0.4, 0.45, 1.16, matte(0xffd9a0, { emissive: 0x6b4420 }), g, -0.9, 1.45, 0);
      disc(0.17, 0.5, trim, g, 0.85, 1.65, 0);
      disc(0.58, 0.1, trim, g, 1.18, 0.95, 0).rotation.z = Math.PI / 2;
      block(2.7, 0.18, 0.9, tyre, g, -0.05, 0.42, 0);
      [-1.05, -0.3, 0.45, 1.1].forEach(function (x) { [-0.52, 0.52].forEach(function (z) { wheel(0.3, 0.16, tyre, g, x, 0.3, z); }); });
      [0, 1, 2].forEach(function (i) { mesh(new THREE.SphereGeometry(0.19, 16, 10), matte(0xf6f1e8), g, 0.85, 2.05 + i * 0.2, 0).userData.part = 'smoke'; });
      return { height: 2.05 };
    },
    boat: function (g, main) {
      var hull = new THREE.Shape();
      hull.moveTo(-1.4, 0.55);
      hull.lineTo(1.5, 0.55);
      hull.quadraticCurveTo(1.0, 0.02, 0.5, 0);
      hull.lineTo(-0.8, 0);
      hull.quadraticCurveTo(-1.25, 0.1, -1.4, 0.55);
      slab(hull, 0.7, matte(main), g).position.z = -0.35;
      block(0.09, 2.0, 0.09, matte(COLOURS.wood), g, 0, 1.55, 0);
      [[[0.1, 0.75], [1.15, 0.75], [0.1, 2.45]], [[-0.1, 0.85], [-0.95, 0.85], [-0.1, 2.1]]].forEach(function (p) {
        var sail = new THREE.Shape();
        sail.moveTo(p[0][0], p[0][1]);
        sail.lineTo(p[1][0], p[1][1]);
        sail.lineTo(p[2][0], p[2][1]);
        slab(sail, 0.04, matte(COLOURS.cream), g);
      });
      return { height: 2.55 };
    },
    heart: function (g, main) {
      var s = new THREE.Shape();
      s.moveTo(0, 0.15);
      s.bezierCurveTo(-1.5, 1.05, -1.15, 2.15, -0.5, 2.15);
      s.bezierCurveTo(-0.15, 2.15, 0, 1.9, 0, 1.72);
      s.bezierCurveTo(0, 1.9, 0.15, 2.15, 0.5, 2.15);
      s.bezierCurveTo(1.15, 2.15, 1.5, 1.05, 0, 0.15);
      var whole = slab(s, 0.42, matte(main, { emissive: 0x2a0806 }), g);
      whole.position.z = -0.21;
      whole.userData.part = 'whole';
      block(0.8, 0.14, 0.6, matte(COLOURS.wood), g, 0, 0.07, 0);
      return { height: 2.2 };
    },
    moon: function (g, main) {
      var s = new THREE.Shape();
      s.absarc(0, 1.35, 0.9, Math.PI * 0.38, Math.PI * 1.62, false);
      s.quadraticCurveTo(-0.55, 1.35, 0.9 * Math.cos(Math.PI * 0.38), 1.35 + 0.9 * Math.sin(Math.PI * 0.38));
      slab(s, 0.26, matte(main, { emissive: 0x6a6040 }), g).position.z = -0.13;
      block(0.06, 0.55, 0.06, matte(COLOURS.wood), g, -0.3, 0.28, 0).userData.part = 'post';
      disc(0.32, 0.08, matte(COLOURS.wood), g, -0.3, 0.04, 0).userData.part = 'post';
      return { height: 2.25 };
    },
    star: function (g, main) {
      var s = new THREE.Shape();
      for (var i = 0; i < 10; i++) {
        var a = Math.PI / 2 + i * Math.PI / 5, r = i % 2 ? 0.45 : 1.05;
        s[i ? 'lineTo' : 'moveTo'](r * Math.cos(a), 1.35 + r * Math.sin(a));
      }
      slab(s, 0.24, matte(main, { emissive: 0x503808 }), g).position.z = -0.12;
      block(0.06, 0.6, 0.06, matte(COLOURS.wood), g, 0, 0.3, 0).userData.part = 'post';
      disc(0.34, 0.08, matte(COLOURS.wood), g, 0, 0.04, 0).userData.part = 'post';
      return { height: 2.4 };
    },
    door: function (g, main) {
      var frame = matte(COLOURS.cream);
      block(0.14, 2.3, 0.3, frame, g, -0.65, 1.15, 0);
      block(0.14, 2.3, 0.3, frame, g, 0.65, 1.15, 0);
      block(1.44, 0.14, 0.3, frame, g, 0, 2.37, 0);
      block(1.16, 2.3, 0.04, matte(0xffd9a0, { emissive: 0x80541c }), g, 0, 1.15, -0.12);
      var leaf = new THREE.Group();
      leaf.position.set(-0.58, 0, 0.1);
      leaf.rotation.y = -0.7; // ajar, with light behind
      block(1.14, 2.28, 0.09, matte(main), leaf, 0.57, 1.14, 0);
      mesh(new THREE.SphereGeometry(0.08, 12, 8), matte(COLOURS.mustard), leaf, 0.98, 1.1, 0.1);
      leaf.userData.part = 'leaf';
      g.add(leaf);
      return { height: 2.45 };
    },
    bridge: function (g, main) {
      var stone = matte(main), arch = new THREE.Shape();
      arch.moveTo(-2, 0);
      arch.lineTo(-2, 1.0);
      arch.quadraticCurveTo(0, 1.75, 2, 1.0);
      arch.lineTo(2, 0);
      arch.lineTo(1.35, 0);
      arch.quadraticCurveTo(0, 1.9, -1.35, 0);
      slab(arch, 0.8, stone, g).position.z = -0.4;
      [-0.42, 0.42].forEach(function (z) {
        for (var i = 0; i <= 6; i++) {
          var x = -1.8 + i * 0.6, y = 1.02 + 0.36 * (1 - (x / 2) * (x / 2));
          block(0.09, 0.35, 0.09, matte(COLOURS.wood), g, x, y + 0.12, z);
        }
      });
      var walker = new THREE.Group();
      walker.position.set(-1.7, 1.1, 0);
      walker.userData.part = 'walker';
      block(0.22, 0.4, 0.2, matte(COLOURS.red), walker, 0, 0.2, 0);
      mesh(new THREE.SphereGeometry(0.13, 16, 10), matte(COLOURS.cream), walker, 0, 0.52, 0);
      g.add(walker);
      return { height: 1.75 };
    },
    bird: function (g, main) {
      var feathers = matte(main), body = mesh(new THREE.SphereGeometry(0.55, 24, 16), feathers, g, 0, 0.95, 0);
      body.scale.set(1.35, 0.95, 0.9);
      mesh(new THREE.SphereGeometry(0.34, 24, 16), feathers, g, 0.66, 1.42, 0);
      var beak = mesh(new THREE.ConeGeometry(0.12, 0.34, 12), matte(COLOURS.mustard), g, 1.1, 1.4, 0);
      beak.rotation.z = -Math.PI / 2;
      mesh(new THREE.SphereGeometry(0.05, 8, 8), matte(0x1a1018), g, 0.8, 1.5, 0.3);
      block(0.7, 0.09, 0.34, feathers, g, -0.92, 1.05, 0).rotation.z = -0.35;
      var wing = mesh(new THREE.SphereGeometry(0.4, 20, 12), matte(COLOURS.cream), g, -0.08, 1.0, 0.45);
      wing.scale.set(1.2, 0.6, 0.25);
      wing.userData.part = 'wing';
      [-0.16, 0.16].forEach(function (z) { block(0.06, 0.48, 0.06, matte(COLOURS.wood), g, 0.05, 0.22, z); });
      return { height: 1.76 };
    },
    umbrella: function (g, main) {
      var cloth = matte(main, { side: THREE.DoubleSide });
      var top = mesh(new THREE.SphereGeometry(1.15, 8, 8, 0, Math.PI * 2, 0, Math.PI * 0.34), cloth, g, 0, 1.0, 0);
      top.scale.y = 1.25;
      top.userData.part = 'canopy';
      block(0.07, 2.2, 0.07, matte(COLOURS.wood), g, 0, 1.35, 0);
      var hook = mesh(new THREE.TorusGeometry(0.17, 0.045, 8, 20, Math.PI), matte(COLOURS.wood), g, 0.17, 0.27, 0);
      hook.rotation.z = Math.PI;
      mesh(new THREE.SphereGeometry(0.08, 12, 8), matte(COLOURS.wood), g, 0, 2.5, 0);
      return { height: 2.58 };
    },
    chair: function (g, main) {
      var wood = matte(main);
      block(1.1, 0.14, 1.0, wood, g, 0, 0.95, 0);
      [-0.45, 0.45].forEach(function (x) {
        block(0.12, 0.95, 0.12, wood, g, x, 0.47, 0.4);
        block(0.12, 2.1, 0.12, wood, g, x, 1.05, -0.4);
      });
      block(1.0, 0.5, 0.08, wood, g, 0, 1.75, -0.4);
      return { height: 2.1 };
    }
  };
  for (var piece in SOLID) MAKERS[piece] = SOLID[piece];
  var MORE = Looks.pieces({ matte: matte, mesh: mesh, block: block, disc: disc, slab: slab, colours: COLOURS });
  var acts = Looks.miniatureActs({ matte: matte, block: block, slab: slab, colours: COLOURS });
  for (var other in MORE) MAKERS[other] = MORE[other];

  // The figure: a mannequin of solid pieces on the joints of its take, of a wood lighter than the table, with a scarf of colour. It is built in metres.
  function grain(base, dark) {
    var chance = Looks.rng(31);
    return texture(256, 256, function (c, w, h) {
      c.fillStyle = base;
      c.fillRect(0, 0, w, h);
      c.strokeStyle = dark;
      for (var i = 0; i < 70; i++) {
        var x = chance() * w;
        c.lineWidth = 0.6 + chance() * 2.4;
        c.beginPath();
        c.moveTo(x, 0);
        c.bezierCurveTo(x + chance() * 12 - 6, h * 0.3, x + chance() * 12 - 6, h * 0.7, x + chance() * 8 - 4, h);
        c.stroke();
      }
    });
  }
  // at night the figure went grey in the dark of a room: it gets a light of its own, its colours shining a little, and nothing else changes —
  // nor what it holds or sits on, which is drawn with it
  function glow(node) {
    if (node.userData.held) return;
    if (node.isMesh) {
      var mat = node.material;
      if (mat.map) {
        mat.emissiveMap = mat.map;
        mat.emissive.setHex(0x5c4a3a);
      } else mat.emissive.add(mat.color.clone().multiplyScalar(0.22));
    }
    node.children.forEach(glow);
  }

  // halo is the picture of the light round a lamp: warm in the middle and gone at the edge
  var haloMap = null;
  function halo() {
    if (haloMap) return haloMap;
    var canvas = document.createElement('canvas');
    canvas.width = canvas.height = 128;
    var c = canvas.getContext('2d'), fade = c.createRadialGradient(64, 64, 0, 64, 64, 64);
    [[0, 0.9], [0.3, 0.5], [0.65, 0.14], [1, 0]].forEach(function (s) { fade.addColorStop(s[0], 'rgba(255,190,90,' + s[1] + ')'); });
    c.fillStyle = fade;
    c.fillRect(0, 0, 128, 128);
    return haloMap = new THREE.CanvasTexture(canvas);
  }

  MAKERS.figure = function (g, main, n, o) {
    var fig = Looks.figure.make(o || {}), rest = Looks.figure.offsets;
    var wood = matte(0xffffff, { map: grain('rgb(240,208,162)', 'rgba(150,96,52,0.3)'), emissive: 0x1c130a });
    var joint = matte(0xffffff, { map: grain('rgb(178,122,80)', 'rgba(90,52,28,0.4)') });
    var cloth = matte(main, { emissive: 0x1a0c08 });
    var all = new THREE.Group();
    g.add(all);
    var bones = [];
    for (var j = 0; j < 30; j++) { bones.push(new THREE.Group()); all.add(bones[j]); }
    var v = function (a) { return new THREE.Vector3(a[0], a[1], a[2]); };
    var ball = function (bone, r, at, material, sx, sy, sz) {
      var m = mesh(new THREE.SphereGeometry(r, 28, 20), material || joint, bones[bone]);
      if (at) m.position.copy(v(at));
      m.scale.set(sx || 1, sy || 1, sz || 1);
      return m;
    };
    // spindle is a turned limb from the joint of the bone towards one of its children, with room for the balls at both ends
    var spindle = function (bone, child, top, bottom, from, to) {
      var d = v(rest[child]), long = d.length(), a = long * from, b = long * to, pts = [new THREE.Vector2(0.001, a)];
      for (var i = 0; i <= 14; i++) {
        var u = i / 14, r = top + (bottom - top) * u + Math.sin(Math.PI * Math.pow(u, 0.75)) * top * 0.16;
        if (i === 0 || i === 14) r *= 0.78;
        pts.push(new THREE.Vector2(r, a + (b - a) * u));
      }
      pts.push(new THREE.Vector2(0.001, b));
      var m = mesh(new THREE.LatheGeometry(pts, 28), wood, bones[bone]);
      m.quaternion.setFromUnitVectors(new THREE.Vector3(0, 1, 0), d.clone().normalize());
    };
    // the head: an egg with no face, a little large so that it is read from afar
    ball(6, 0.115, [0, 0.105, 0.012], wood, 0.92, 1.18, 0.98);
    spindle(4, 5, 0.036, 0.034, 0, 1.3);
    ball(3, 0.108, [0, 0.13, 0.004], wood, 1.66, 1.45, 1.12);
    ball(2, 0.078, [0, 0.01, 0], joint, 1.1, 1, 1);
    ball(0, 0.106, [0, -0.012, 0.004], wood, 1.48, 0.96, 1.08);
    [[11, 12, 13], [17, 18, 19]].forEach(function (a) {
      ball(a[0], 0.06);
      spindle(a[0], a[1], 0.048, 0.035, 0.14, 0.92);
      ball(a[1], 0.039);
      spindle(a[1], a[2], 0.039, 0.027, 0.07, 0.93);
      ball(a[2], 0.029);
    });
    [[13, 14, 15], [19, 20, 21]].forEach(function (h) {
      var side = rest[h[2]][0] > 0 ? 1 : -1;
      ball(h[0], 0.056, [side * 0.085, -0.004, 0], wood, 1.55, 0.48, 0.88);
      ball(h[0], 0.022, [side * 0.055, -0.016, 0.046], wood, 1.7, 0.85, 0.9);
    });
    [[22, 23, 24, 25], [26, 27, 28, 29]].forEach(function (l) {
      ball(l[0], 0.07);
      spindle(l[0], l[1], 0.074, 0.048, 0.11, 0.93);
      ball(l[1], 0.051);
      spindle(l[1], l[2], 0.052, 0.032, 0.07, 0.93);
      ball(l[2], 0.036);
      block(0.096, 0.04, 0.165, wood, bones[l[2]], 0, -0.032, 0.042);
      ball(l[2], 0.048, [0, -0.02, -0.004], wood, 1, 0.75, 1.1);
      block(0.096, 0.032, 0.064, wood, bones[l[3]], 0, 0.012, 0.028);
      var round = mesh(new THREE.CylinderGeometry(0.048, 0.048, 0.032, 24, 1, false, -Math.PI / 2, Math.PI), wood, bones[l[3]], 0, 0.012, 0.058);
      round.scale.z = 0.7;
    });
    // the scarf: round the neck, its two ends hanging over the chest
    var turn = mesh(new THREE.TorusGeometry(0.066, 0.034, 14, 36), cloth, bones[4], 0, 0.012, 0.004);
    turn.rotation.x = Math.PI / 2;
    var ends = [[0.045, 0.27, 0.16], [0.092, 0.2, 0.5]].map(function (e) {
      var pivot = new THREE.Group();
      pivot.position.set(e[0], 0.25, 0.138);
      bones[3].add(pivot);
      block(0.062, e[1], 0.022, cloth, pivot, 0, -e[1] / 2, 0);
      pivot.userData.lean = e[2];
      return pivot;
    });
    // what it holds and what it sits on are pieces of the kit, at the size of the figure
    var held = {};
    fig.at(0).held.forEach(function (h) {
      var box = new THREE.Group();
      MAKERS[h.name](box, COLOURS[NATURAL[h.name] || 'sage'], 1);
      // the drum is played with the hands: no sticks lie on the skin; and nothing stands on the table it writes at, between it and who looks
      box.children.filter(function (c) { return c.userData.part === 'stick' || c.userData.part === 'vase'; }).forEach(function (c) { box.remove(c); });
      if (h.name === 'guitar') {
        var up = box.children[0];
        up.position.set(0, 0, 0);
        up.rotation.z = h.roll;
      }
      box.userData.held = true;
      all.add(box);
      held[h.name] = box;
    });
    g.userData.play = function (t) {
      var pose = fig.at(t);
      for (var j = 0; j < 30; j++) {
        bones[j].position.set(pose.P[j][0], pose.P[j][1], pose.P[j][2]);
        bones[j].quaternion.set(pose.Q[j][0], pose.Q[j][1], pose.Q[j][2], pose.Q[j][3]);
      }
      pose.held.forEach(function (h) {
        var box = held[h.name];
        box.position.set(h.at[0], h.at[1], h.at[2]);
        box.quaternion.set(h.q[0], h.q[1], h.q[2], h.q[3]);
        box.scale.setScalar(h.scale);
      });
      ends.forEach(function (e, i) { e.rotation.set(-0.06 - 0.05 * Math.sin(3 * t + i), 0, e.userData.lean * 0.3 + 0.05 * Math.sin(2.2 * t + 2 * i)); });
    };
    g.userData.play(0);
    return { height: Looks.figure.TALL, fig: fig };
  };

  var PAINTS = ['terracotta', 'sage', 'mustard', 'indigo', 'red', 'cream'];
  var NATURAL = { figure: 'terracotta', drum: 'red', house: 'cream', frame: 'cream', page: 'cream', clock: 'cream', leaf: 'sage', note: 'indigo', guitar: 'mustard', sun: 'mustard', tree: 'sage',
    building: 'cream', car: 'red', train: 'indigo', boat: 'terracotta', heart: 'red', moon: 'cream', star: 'mustard', door: 'wood', bridge: 'terracotta', bird: 'indigo', umbrella: 'red', chair: 'sage',
    flower: 'terracotta', rose: 'red', candle: 'cream', streetlamp: 'indigo', window: 'terracotta', bed: 'indigo', table: 'wood', glass: 'red', bottle: 'sage', cup: 'terracotta', letter: 'cream', book: 'indigo',
    key: 'mustard', lock: 'red', phone: 'red', radio: 'sage', microphone: 'cream', piano: 'wood', drum: 'red', suitcase: 'terracotta', plane: 'red', bicycle: 'indigo', rowboat: 'red', anchor: 'indigo',
    ladder: 'wood', fence: 'cream', crown: 'mustard', ring: 'mustard', balloon: 'red', butterfly: 'terracotta',
    record: 'red', banknote: 'sage', coins: 'mustard', coat: 'indigo', mirror: 'wood', lantern: 'red', shoes: 'terracotta', globe: 'indigo' };

  var scenes = [];
  var METRE = 4 / Looks.figure.TALL; // the units of the table a metre takes beside a figure (the main piece is 4 tall)

  var APART = 60; // units between a scene and the next

  // where the pieces that only keep a lone one company stand: far enough to be out of focus
  var BEHIND = [{ x: -1.6, z: -2.4, h: 0.55 }, { x: 1.7, z: -2.8, h: 0.6 }, { x: 0.3, z: -3.4, h: 0.5 }];

  var buildSet = null;

  function makeScene(scene, random) {
    var area = { x: APART * scene.index, z: 0, k: 1 };
    var layout = null, built = null, lastView = null; // the set the scene stands in, when it has one
    var root = new THREE.Group();
    root.position.set(area.x, area.y || 0, area.z);
    root.scale.setScalar(area.k);
    world.add(root);
    var bigCards = [], written = [];
    // the letter of this scene: the kit's own, or what the plan says
    var type = scene.type || {};
    var FACE = type.pack ? "'L-" + type.pack + "'" : FONT, BOLD = type.pack ? type.weight : 700;
    var fontOf = function (size) { return BOLD + ' ' + size + 'px ' + FACE; };
    var above = Looks.letter && type.place === 'above', veil = Looks.letter && (TALL || type.place === 'over'), behindBig = TALL || type.big === 'behind'; // a vertical picture has no room beside the figure for it
    var enter = type.enter || 'word';
    var items = [], byId = {}, words = [], holds = [], small = [], clockHand = null, pending = [], lines = [], join = null;
    var asked = null, chosen = null, staged = null, mainTall = 0, mainAt = new THREE.Vector3(), hero = null, apartBy = 0;

    function colour(name, fallback) { return COLOURS[Looks.pick('colour', name, COLOURS, fallback)]; }
    function when(o) { return num(o['in'], 0); }
    function beat(t) { return Looks.pulse(scene, t); }
    // ground turns [x, depth] and a height into the units of the scene
    function ground(p, up) { return new THREE.Vector3((p[0] - 0.5) * UW, (up || 0) * UH, (p[1] - 0.5) * UH); }
    function toWorld(v) { return new THREE.Vector3(area.x + v.x * area.k, (area.y || 0) + v.y * area.k, area.z + v.z * area.k); }
    function thing(o, place) {
      var g = new THREE.Group();
      g.position.copy(place);
      root.add(g);
      var it = { g: g, at: place.clone(), moves: [], breathe: 0, lead: 0, begins: num(o['in'], 0) };
      if (o.id !== undefined) byId[o.id] = it;
      items.push(it);
      return it;
    }
    function place(it, t) {
      var p = it.path ? it.path(t) : it.at.clone(), size = 1;
      it.moves.forEach(function (m) {
        if (t < m['in']) return;
        var e = ease.inOut((t - m['in']) / m.over);
        p.lerp(m.to, e);
        size += (m.scale - size) * e;
      });
      it.g.position.copy(p);
      it.size = size * (1 + it.breathe * 0.03 * beat(t));
    }
    // a piece rises into being: it grows from the table with a little overshoot
    function grown(p) {
      if (p <= 0) return 0.0001;
      if (p >= 1) return 1;
      return 1 + 2.2 * Math.pow(p - 1, 3) + 1.2 * Math.pow(p - 1, 2);
    }
    function measure(text, size) { ctx.font = fontOf(size); return ctx.measureText(text).width; }

    // card stands a word in the world: a few layers of the same letters make it solid
    function card(text, height, fill, parent, layer, shaded) {
      ctx.font = fontOf(160);
      var light = luminance(fill) > 0.5, edge = light ? '#241820' : css(COLOURS.cream), back = fill === css(COLOURS.red) ? '#5a2018' : darker(fill);
      var measured = ctx.measureText(text), wide = Math.ceil(measured.width) + 40;
      // how far over its baseline it goes, edge and all, in heights of the card: some faces stand much taller than others
      var up = Math.max(1.1, (measured.actualBoundingBoxAscent + 9) / 116);
      var paint = function (front) {
        return texture(wide, 220, function (c) {
          c.font = fontOf(160);
          c.textBaseline = 'alphabetic';
          c.lineJoin = 'round';
          if (front) {
            c.strokeStyle = edge;
            c.lineWidth = 18;
            c.strokeText(text, 20, 168);
          }
          c.fillStyle = front ? fill : back;
          c.fillText(text, 20, 168);
        });
      };
      var group = new THREE.Group(), h = height * 220 / 116, w = h * wide / 220;
      var front = paint(true), under = paint(false), made = [];
      for (var i = 0; i < 6; i++) {
        var m = new THREE.Mesh(new THREE.PlaneGeometry(w, h), new THREE.MeshBasicMaterial({ map: i === 5 ? front : under, transparent: true, alphaTest: 0.04 }));
        m.position.set(0, h * (168 / 220 - 0.5), (i - 5) * height * 0.03);
        m.layers.set(layer || 1); // the words have a pass of their own, after everything
        m.userData.letter = true;
        group.add(m);
        made.push(m);
      }
      var shade = null;
      if (shaded) { // what is mounted on a wall casts its shade on it, a little down and to the side
        var ink = texture(wide, 220, function (c) {
          c.font = fontOf(160);
          c.textBaseline = 'alphabetic';
          c.lineJoin = 'round';
          c.filter = 'blur(5px)';
          c.lineWidth = 18;
          c.strokeStyle = c.fillStyle = 'rgba(30,16,14,0.55)';
          c.strokeText(text, 20, 168);
          c.fillText(text, 20, 168);
        });
        shade = new THREE.Mesh(new THREE.PlaneGeometry(w, h), new THREE.MeshBasicMaterial({ map: ink, transparent: true, depthWrite: false }));
        shade.position.set(height * 0.09, h * (168 / 220 - 0.5) - height * 0.11, -height * 0.2);
        shade.layers.set(1);
        shade.userData.letter = true;
        group.add(shade);
      }
      parent.add(group);
      var ink = null;
      if (TALL) { // the box of its ink, edge and all, from the start of its baseline and up, in the units of the card
        ctx.font = fontOf(160);
        var seen = Looks.inked(ctx, text), u = height / 116, rim = 9, x = 20 - wide / 2 + seen.x - rim, over = -seen.y + rim;
        ink = { x0: x * u, x1: (x + seen.w + 2 * rim) * u, y0: (over - seen.h - 2 * rim) * u, y1: over * u,
          letters: seen.letters.map(function (l) { return [(x + rim + l[0] * seen.w) * u, (over - rim - l[3] * seen.h) * u, (x + rim + l[2] * seen.w) * u, (over - rim - l[1] * seen.h) * u]; }) };
      }
      return { group: group, up: up, ink: ink, width: height * (wide - 40) / 116, opacity: function (k) {
        made.forEach(function (x) { x.material.opacity = k; x.visible = k > 0.001; });
        if (shade) { shade.material.opacity = k; shade.visible = k > 0.001; }
      } };
    }

    var planned = [];

    // points is some of the corners of a piece, as large as it was made.
    function points(g) {
      var out = [], v = new THREE.Vector3();
      g.position.set(0, 0, 0);
      g.rotation.set(0, 0, 0);
      g.scale.setScalar(1);
      g.updateMatrixWorld(true);
      var back = new THREE.Matrix4().copy(g.matrixWorld).invert();
      g.traverse(function (node) {
        if (!node.isMesh) return;
        var at = node.geometry.attributes.position, step = Math.max(1, Math.floor(at.count / 80));
        for (var i = 0; i < at.count; i += step) out.push(v.fromBufferAttribute(at, i).applyMatrix4(node.matrixWorld).applyMatrix4(back).clone());
      });
      return out;
    }

    var MAIN = 4; // the height of the main piece, in units of the table
    var SEAT = TALL ? 0.46 : 0.6; // where on the picture the middle of the main piece falls
    // a vertical picture of the bare table shows more of it than a wide one, and what is behind the line of the song is half of it: the camera looks
    // down more, so that the table does not end in an empty wall over the figure, and it has more light and less shade behind the line
    var bare = TALL && (!scene.set || scene.set === 'table');
    var DOWN = 19, NEARER = 0.94, LIGHT = 1.14, SHADE = 0.4; // the least tilt, in degrees; the distance of the camera (looking down shortens
    // the figure: nearer, it is as tall as it was), the light and the shade behind the line, times what they are elsewhere

    var PAINTED = function (name) { return COLOURS[NATURAL[name] || 'sage']; };

    // ---- nothing stands between who looks and the figure
    var covers = [], ray = new THREE.Raycaster();
    // the points of the figure that are looked for: the joints (the head also over its middle), and the middle of the chest
    var BODY = [[6, 0.17], [6, 0], [4, 0], [3, 0], [2, 0], [0, 0], [11, 0], [17, 0], [12, 0], [18, 0], [13, 0], [19, 0], [22, 0], [26, 0], [23, 0], [27, 0], [24, 0], [28, 0]];
    // between is which of the things that may cover do cover a figure at t, with the camera as it is.
    function between(t, list) {
      var out = [], eye = camera.position, to = new THREE.Vector3();
      items.forEach(function (it) {
        if (it.name !== 'figure' || !it.made || !it.made.fig || !it.g.visible) return;
        var pose = it.made.fig.at(t + it.lead);
        it.body.updateWorldMatrix(true, true);
        BODY.forEach(function (p) {
          to.set(pose.P[p[0]][0], pose.P[p[0]][1] + p[1], pose.P[p[0]][2]);
          it.body.localToWorld(to);
          var far = to.distanceTo(eye);
          ray.set(eye, to.clone().sub(eye).normalize());
          ray.far = far - 0.12 * METRE * area.k;
          list.forEach(function (c) {
            if (out.indexOf(c) < 0 && !c.gone && ray.intersectObjects(c.parts, true).some(function (hit) { return hit.object.visible; })) out.push(c);
          });
        });
      });
      return out;
    }
    // at sets the scene and the camera as they are at t
    function at(t) {
      items.forEach(function (it) { if (it.draw) it.draw(t + it.lead); });
      current = look(pose(t));
      world.updateMatrixWorld(true);
    }
    // behind says whether a thing of the set stands between who looks and a thing of the scene, as the scene is set at this moment
    function behind(c) {
      var box = new THREE.Box3().setFromObject(c.parts[0]), mid = box.getCenter(new THREE.Vector3()), size = box.getSize(new THREE.Vector3());
      var furniture = covers.filter(function (x) { return !x.piece && !x.gone; }).reduce(function (all, x) { return all.concat(x.parts); }, []), eye = camera.position;
      // and what the figure sits at or plays, which is drawn with it
      items.forEach(function (it) { if (it.name === 'figure' && it.made && it.g.visible) furniture.push(it.g); });
      return [[0, 0], [-0.3, 0], [0.3, 0], [0, -0.3], [0, 0.3]].some(function (d) {
        var to = mid.clone().add(new THREE.Vector3(d[0] * size.x, d[1] * size.y, 0));
        var far = to.distanceTo(eye);
        ray.set(eye, to.sub(eye).normalize());
        ray.far = far - size.z / 2;
        return ray.intersectObjects(furniture, true).some(function (hit) { return hit.object.visible; });
      });
    }
    // uncover moves what would pass between the camera and the figure at some moment of the scene, or takes it away when there is nowhere for
    // it: the set's own things to a side or farther back, the scene's to where they are still seen, never behind a thing of the set.
    function uncover() {
      var U = METRE, f = layout.focus, times = [];
      for (var t = 0; t < scene.duration; t += 0.25) times.push(t);
      times.push(Math.max(0, scene.duration - 0.02));
      var covering = function (c) { return times.some(function (t) { at(t); return between(t, [c]).length > 0; }); };
      var found = [], walk = Looks.sets.travel(layout);
      times.forEach(function (t) { at(t); between(t, covers).forEach(function (c) { if (found.indexOf(c) < 0) found.push(c); }); });
      var lost = function (c) { return times.some(function (t) { at(t); return behind(c); }); };
      // where a figure that walks passes, a thing near it would be left between its legs
      var passed = function (c) { var p = c.spot(); return !!walk && p.z > f.z - 1.2 && p.x > walk.from - 0.5 && p.x < walk.to + 0.5; };
      covers.forEach(function (c) { if (c.piece && found.indexOf(c) < 0 && (lost(c) || passed(c))) found.push(c); });
      var seen = function (c) { // a thing of the scene stays in the picture at its word and halfway through
        return [c.said, scene.duration / 2].every(function (t) {
          at(clamp(t, 0, Math.max(0, scene.duration - 0.05)));
          var p = new THREE.Box3().setFromObject(c.parts[0]).getCenter(new THREE.Vector3()).project(camera);
          return Math.abs(p.x) < 0.8 && Math.abs(p.y) < 0.9;
        });
      };
      found.forEach(function (c) {
        var from = c.spot(), side = from.x < f.x ? -1 : 1;
        var aside = [];
        [0, 0.7, 1.3].forEach(function (forward) {
          [0.4, 0.8, 1.2, 1.6, 2].forEach(function (way) { aside.push([from.x + side * way, from.z + forward], [from.x - side * way, from.z + forward]); });
        });
        var tries = c.piece ? aside.concat([[f.x + side * 1.5, f.z - 1.3], [f.x - side * 1.5, f.z - 1.3], [f.x + side * 2.3, f.z - 0.9], [f.x - side * 2.3, f.z - 0.9], [f.x + side * 1.1, f.z - 2.1], [f.x - side * 1.1, f.z - 2.1]])
          : [[from.x + side * 1.1, from.z], [from.x, from.z - 1.2], [from.x + side * 1.1, from.z - 1.2], [from.x + side * 2.2, from.z - 0.8]];
        var place = function (fits) { return tries.some(function (p) { c.move(p[0], Math.max(-2.6, p[1])); return fits(); }); };
        var placed = place(function () { return !covering(c) && (!c.piece || seen(c) && !passed(c) && !lost(c)); })
          || c.piece && place(function () { return !covering(c) && seen(c) && !lost(c); }) // near a walk, rather than hidden
          || c.piece && place(function () { return !covering(c) && !lost(c); });
        if (placed) return;
        c.move(from.x, from.z);
        if (covering(c)) c.hide();
      });
      items.forEach(function (it) { if (it.draw) it.draw(0); });
    }
    // shift moves the parts of a thing that covers so that it is at (x, z) metres of the set
    function movable(parts, start, extra) {
      var now = { x: start.x, z: start.z };
      return { parts: parts, spot: function () { return { x: now.x, z: now.z }; }, move: function (x, z) {
        var dx = (x - now.x) * METRE, dz = (z - now.z) * METRE;
        now.x = x;
        now.z = z;
        extra(dx, dz);
      } };
    }

    var dusk = 0; // how much of the light of the scene is gone now, for a lamp to be noticed
    // acting is whether some piece of the scene does something: then no light comes and goes on its own
    function acting() { return planned.some(function (p) { return p.o.act && p.name !== 'figure'; }); }

    // arrangeSet lays the scene out in its set: the set's own pieces, the scene's where sets.js says, each at its size, and the figure using what
    // there is to use.
    function arrangeSet(previous) {
      var names = planned.map(function (p) { return { name: p.name, id: p.o.id, role: p.o.role }; });
      chosen = Looks.shots.direct(scene.index, asked, names, previous);
      var lead = chosen.index >= 0 ? planned[chosen.index] : null;
      var accent = pending.length ? pending[0].o.accent : undefined;
      var word = Looks.shots.wordOf(scene, asked, accent, lead ? lead.it.begins : 0);
      layout = Looks.sets.stage({ round: true, set: scene.set, light: scene.light, shot: chosen.shot, main: chosen.main, run: scene.run, duration: scene.duration, word: word,
        from: scene.before === scene.set && previous ? previous.view : null, above: above, free: !Looks.letter,
        big: behindBig && pending.some(function (p) { return p.big && p.big.size > 0; }),
        pieces: planned.map(function (p) { return { name: p.name, role: p.o.role, o: p.o }; }) });
      if (!buildSet) {
        buildSet = Looks.miniatureSets({ U: METRE, mesh: mesh, matte: matte, block: block, texture: texture,
          make: function (name, body, tint) { return MAKERS[name](body, tint || PAINTED(name), name.length, {}); } });
      }
      built = buildSet(layout, root);
      mainTall = MAIN;
      mainAt = toWorld(new THREE.Vector3());
      var U = METRE, fig = null;
      covers = [];
      built.fixtures.forEach(function (x) {
        if (x.f.used) return;
        var parts = x.halo ? [x.holder, x.halo] : [x.holder];
        var c = movable(parts, x.f, function (dx, dz) { parts.forEach(function (part) { part.position.x += dx; part.position.z += dz; }); });
        c.name = x.f.p;
        c.hide = function () {
          c.gone = true;
          parts.forEach(function (part) { part.visible = false; });
          built.fixtures.splice(built.fixtures.indexOf(x), 1);
        };
        covers.push(c);
      });
      planned.forEach(function (p, i) {
        var it = p.it, o = p.o, spot = layout.places[i] || { hidden: true };
        it.role = p === lead ? 'main' : spot.table || spot.air ? 'small' : 'side';
        var said = p.said = it.begins;
        it.begins = 0;
        built.standing.add(it.g);
        if (p.name === 'figure' && !spot.hidden) {
          var told = spot.o || layout.figure.o;
          it.made = MAKERS.figure(it.body, it.colour, i, told);
          if (layout.light === 'night') glow(it.body);
          if (!told.anchor && !told.lie) it.made.fig.move(spot.x, spot.z);
          if (!fig) fig = it.made.fig;
          it.draw = function (t) {
            it.g.visible = true;
            it.g.position.set(0, 0, 0);
            it.g.rotation.set(0, 0, 0);
            it.g.scale.setScalar(METRE); // the figure is built in metres
            it.body.scale.setScalar(1);
            it.body.userData.play(t);
          };
          return;
        }
        if (spot.hidden) { // used by the figure, or the set has it already
          it.role = null;
          it.draw = function () { it.g.visible = false; };
          built.fixtures.forEach(function (x) {
            if (x.f.lit && x.f.p === p.name) {
              var gesture = Looks.life[p.name], before = it.draw;
              it.draw = function (t) {
                before(t);
                if (gesture) gesture(x.body, t, { beat: beat(t), bar: bar(t), duration: scene.duration, still: acting() });
                // in a vertical picture with no figure the thing the scene is about goes by less far, so that it stays whole
                if (TALL && layout.main && !layout.figure) x.body.position.x *= 0.2;
              };
            }
          });
          return;
        }
        // no sticks nor stands: what flies is in the air and what is small on a table
        var posts = [];
        it.body.traverse(function (n) { if (n.userData.part === 'post') posts.push(n); });
        posts.forEach(function (n) { n.parent.remove(n); });
        var list = points(it.g), size = new THREE.Box3().setFromPoints(list);
        var s = spot.m * U / Math.max(0.1, size.max.y - size.min.y);
        s = Math.min(s, spot.m * U * 1.7 / Math.max(0.1, size.max.x - size.min.x, (size.max.z - size.min.z) * 1.2));
        p.metres = (size.max.y - size.min.y) * s / U;
        var at = new THREE.Vector3(spot.x * U, spot.y * U, spot.z * U);
        var table = null;
        if (spot.table) { // a low table of the room, with its legs
          var wood = matte(COLOURS.wood), wide = 0.62 * U;
          table = new THREE.Group();
          built.standing.add(table);
          block(wide, 0.05 * U, 0.46 * U, wood, table, at.x, at.y - 0.025 * U, at.z);
          [[-1, -1], [1, -1], [-1, 1], [1, 1]].forEach(function (c) { block(0.05 * U, at.y - 0.05 * U, 0.05 * U, wood, table, at.x + c[0] * 0.27 * U, (at.y - 0.05 * U) / 2, at.z + c[1] * 0.19 * U); });
        }
        var thingThere = movable(table ? [it.g, table] : [it.g], spot, function (dx, dz) {
          at.x += dx;
          at.z += dz;
          if (table) { table.position.x += dx; table.position.z += dz; }
        });
        thingThere.name = p.name;
        thingThere.piece = true;
        thingThere.said = said;
        thingThere.hide = function () {
          thingThere.gone = true;
          if (table) table.visible = false;
          it.role = null;
          it.draw = function () { it.g.visible = false; };
          it.g.visible = false;
        };
        covers.push(thingThere);
        p.rig = { at: at, wide: (size.max.x - size.min.x) * s, tall: spot.m * U };
        built.shine(it.g);
        var turn = (clamp(num(o.turn, 0), -20, 20) + (spot.yaw || 0)) * Math.PI / 180, body = it.body, gesture = Looks.life[p.name];
        it.draw = function (t) {
          var jump = Looks.hop(t, said);
          it.g.visible = true;
          it.g.rotation.set(0, turn, 0);
          it.g.position.set(at.x, at.y - size.min.y * s + 0.2 * U * jump, at.z);
          it.g.scale.setScalar(s * (1 + 0.14 * jump));
          if (gesture) gesture(body, t, { beat: beat(t), bar: bar(t), duration: scene.duration, still: acting() });
        };
      });
      items.forEach(function (it) { if (it.draw) it.draw(0); });
      var follow = fig ? function (t) { return fig.follow(t); } : null;
      lastView = function (t) { return Looks.sets.camera(layout, t, follow); };
      join = null;
      if (fig) {
        var self = items.filter(function (it) { return it.name === 'figure' && it.made; });
        frame({ veil: veil }); // the picture is measured as the scene is drawn
        Looks.sets.fit(layout, scene.duration, fig, function (t) {
          at(t);
          var worst = 0, v = new THREE.Vector3();
          self.forEach(function (it) {
            var pose = it.made.fig.at(t + it.lead);
            it.body.updateWorldMatrix(true, true);
            FIGURE_POINTS.forEach(function (p) {
              v.set(pose.P[p[0]][0], pose.P[p[0]][1] + p[1], pose.P[p[0]][2]);
              it.body.localToWorld(v).project(camera);
              worst = Math.max(worst, Looks.sets.beyondOf((v.x + 1) / 2, (1 - v.y) / 2, 1, 1));
            });
          });
          return worst;
        });
        uncover();
      }
      built.reflect();
      actOn(); // after the pieces have their places: what a piece does is told from where it stands
      chosen.view = lastView(scene.duration);
      chosen.kept = planned.map(function (p) { return p.name; });
      if (behindBig) { // what the large word stands behind: the figure, else the main piece
        var cast = items.filter(function (it) { return it.name === 'figure'; });
        if (!cast.length) cast = items.filter(function (it) { return it.role === 'main'; });
        cast.forEach(function (it) { it.g.traverse(function (node) { if (node.isMesh && !node.userData.letter) node.layers.enable(3); }); });
      }
      // one set goes on into the next scene; another one comes through a window
      join = scene.after && scene.after !== scene.set ? { kind: 'window', 'in': scene.duration - 0.7 } : null;
      return chosen;
    }

    // arrange gives the scene its shot: the pieces take their places and sizes around the main one, which is there from the start.
    // actOn makes each piece the plan gives an act do it: the one the scene brings or, when the set has it already, the set's own.
    function actOn() {
      var U = METRE, figure = { x: 0, z: 0 };
      planned.forEach(function (p, i) {
        var spot = layout.places[i];
        if (p.name === 'figure' && spot && !spot.hidden) figure = { x: (spot.x || 0) * U, z: (spot.z || 0) * U };
      });
      // kindle gives a piece whose light does something what that takes by day too: its panes and bulbs can shine, it lights what is beside it
      // and there is a halo round it. own is the set's own, with its light when it has one.
      function kindle(body, own) {
        var lit = [], has = !!(own && own.glow), box = new THREE.Box3(), size = new THREE.Vector3();
        body.traverse(function (m) {
          if (m.isPointLight) has = true;
          if (!m.isMesh) return;
          var part = m.userData.part || m.parent.userData.part;
          if (part !== 'window' && part !== 'lamp' && part !== 'ball' && part !== 'flame' && part !== 'lantern') return;
          if (part !== 'flame' && m.material.emissive) {
            m.material = m.material.clone();
            m.material.color.setHex(0xffdc8a);
            m.material.emissive = new THREE.Color(0xffa933);
          }
          lit.push(m);
        });
        world.updateMatrixWorld(true);
        (lit.length ? lit : [body]).forEach(function (m) { box.expandByObject(m); });
        var centre = body.worldToLocal(box.getCenter(new THREE.Vector3())), metre = METRE * area.k;
        box.getSize(size);
        var worn = body.getWorldScale(new THREE.Vector3()).x || 1;
        if (!has) {
          var light = new THREE.PointLight(0xffb45a, 1.3, 4.5 * metre, 1.6);
          light.position.copy(centre);
          light.position.z += 0.45 * metre / worn;
          body.add(light);
        }
        var shine = new THREE.Sprite(new THREE.SpriteMaterial({ map: halo(), transparent: true, depthWrite: false, blending: THREE.AdditiveBlending, opacity: 0 }));
        shine.position.copy(centre);
        shine.position.z += 0.25 * metre / worn;
        shine.scale.setScalar(Math.max(1.5 * metre, 2 * Math.max(size.x, size.y)) / worn);
        shine.raycast = function () {}; // it is not something that stands in the way
        body.add(shine);
        return shine;
      }
      planned.forEach(function (p) {
        if (!p.o.act || p.name === 'figure') return;
        var it = p.it, act = String(p.o.act), said = p.said, before = it.draw, rig = p.rig;
        // the set's own: the one the scene is about, when there are two. A piece the figure holds is drawn with it, and does what using it does.
        var same = built.fixtures.filter(function (x) { return x.f.p === p.name && x.body; });
        var own = rig ? null : same.filter(function (x) { return x.f.lit; })[0] || same[0];
        if (!rig && !own) return;
        var node = rig ? it.g : own.body, body = rig ? it.body : own.body, base = null;
        if (own) {
          var made = new THREE.Box3().setFromPoints(points(own.body.clone())), worn = own.holder.scale.x || 1;
          rig = { at: new THREE.Vector3(own.f.x * U, 0, own.f.z * U), wide: made.max.x - made.min.x, tall: made.max.y - made.min.y, unit: worn };
          base = { p: node.position.clone(), r: node.rotation.clone(), s: node.scale.clone() };
        }
        var shine = Looks.acted(p.name, act, 0, said, { beat: 0, beats: scene.allBeats, duration: scene.duration }).light !== null ? kindle(body, own) : null;
        it.draw = function (t) {
          if (base) {
            node.position.copy(base.p);
            node.rotation.copy(base.r);
            node.scale.copy(base.s);
            node.visible = true;
          }
          before(t);
          var a = Looks.acted(p.name, act, t, said, { beat: beat(t), beats: scene.allBeats, duration: scene.duration, used: !!(own && own.f.used) });
          var unit = rig.unit || 1, side = rig.at.x - figure.x < 0 ? -1 : 1, central = Math.abs(rig.at.x - figure.x) < 1.6 * U;
          if (a.across !== null || a.drive) body.position.set(0, body.position.y, 0); // it does not also roll about on its own
          acts.change(a, body, beat(t));
          if (shine) {
            shine.material.opacity = a.light * (0.6 + 0.15 * beat(t)) * (0.5 + 0.5 * Looks.dims(scene.light));
            dusk = Math.max(dusk, a.dusk * Looks.dims(scene.light));
          }
          var deep = Math.max(1, -rig.at.z / (3 * U)); // what is far back goes farther, or it would hardly be seen to move
          acts.carry(a, node, { w: rig.wide, h: rig.tall, dir: side, far: 12 * U / unit, up: own ? own.f.y * U / unit : 0, from: central ? side * 1.6 * U * deep / unit : 0, by: (central ? -3.2 * side * U * deep : -2 * rig.at.x) / unit });
          if (a.across !== null) node.position.z = Math.min(node.position.z, (figure.z - 0.9 * U - (own ? own.holder.position.z : 0)) / unit); // it passes behind
          if (own && own.halo) own.halo.visible = a.light === null || a.light > 0.5;
          if (own && own.glow) own.glow.intensity = own.glow.userData.full * (a.light === null ? 1 : a.light);
        };
      });
    }

    function arrange(previous, next) {
      if (scene.set) return arrangeSet(previous);
      chosen = Looks.shots.direct(scene.index, asked, planned.map(function (p) { return { name: p.name, id: p.o.id, role: p.o.role }; }), previous);
      var lead = chosen.index >= 0 ? planned[chosen.index] : null;
      var accent = pending.length ? pending[0].o.accent : undefined;
      var word = Looks.shots.wordOf(scene, asked, accent, lead ? lead.it.begins : 0);
      var others = planned.filter(function (p) { return p !== lead; });
      staged = Looks.shots.stage(chosen.shot, others.length, word, scene.duration, chosen.apart);
      mainTall = MAIN;
      mainAt = toWorld(new THREE.Vector3());
      var behind = Looks.company(planned, previous, next).map(function (name) { verbs.shape({ name: name }); var p = planned.pop(); p.behind = true; return p; });
      chosen.kept = planned.concat(behind).map(function (p) { return p.name; });
      hero = lead && lead.name === 'figure' ? lead : null;
      var side = 0;
      (lead ? [lead].concat(others) : others).concat(behind).forEach(function (p) {
        var it = p.it, o = p.o, main = p === lead, spot = main ? { x: 0, z: 0, h: 1 } : p.behind ? BEHIND[behind.indexOf(p)] : staged.places[others.indexOf(p)];
        var list = points(it.g), box = new THREE.Box3().setFromPoints(list);
        var s = spot.h * MAIN / Math.max(0.1, box.max.y - box.min.y);
        // the main one is never much wider or deeper than the height the shot counts with: what is wide is made lower
        s = Math.min(s, spot.h * MAIN * (main ? 1.3 : 1.8) / Math.max(0.1, box.max.x - box.min.x, (box.max.z - box.min.z) * 1.3));
        it.role = main ? 'main' : p.behind ? 'back' : spot.h > 0.45 ? 'side' : 'small';
        it.at = new THREE.Vector3(spot.x * MAIN, 0, spot.z * MAIN);
        var path = spot.path;
        if (hero) { // beside a figure everything has its real size, and what is large stands out of its way
          path = null;
          if (p.name === 'figure') {
            s = METRE;
            if (!main) {
              var hugs = p.it.made.fig.does === 'hug', near = hugs ? Looks.figure.HUG.gap : 1;
              apartBy = near * METRE * (side++ ? -1 : 1);
              it.at.set(apartBy, 0, 0);
              it.role = 'side';
              if (hugs) {
                it.at.z = (apartBy > 0 ? -1 : 1) * Looks.figure.HUG.side * METRE;
                hero.it.made.fig.hug(apartBy > 0 ? 'first' : 'second');
                p.it.made.fig.hug(apartBy > 0 ? 'second' : 'first');
              }
            }
          } else {
            var metres = Looks.figure.tallness(p.name);
            s = metres * METRE / Math.max(0.1, box.max.y - box.min.y);
            s = Math.min(s, 9 / Math.max(0.1, box.max.x - box.min.x));
            var half = (box.max.x - box.min.x) * s / 2, deep = (box.max.z - box.min.z) * s / 2;
            var way = it.at.x < 0 ? -1 : 1;
            it.at.x = way * Math.max(Math.abs(it.at.x), half + 2.2);
            // behind where the figure comes from, so that it does not walk out of a wall
            var from = hero.it.made.fig.follow(0)[1] * METRE;
            if (metres > 1.2) it.at.z = Math.min(it.at.z, Math.min(0, from) - deep - 2.2);
          }
        }
        if (path) it.path = function (t) { var q = path(t); return new THREE.Vector3(q[0] * MAIN, 0, q[1] * MAIN); };
        // every piece is on the table from the first moment: at its word it does its gesture
        var said = it.begins, draw = 0.1;
        it.begins = 0;
        var start = -draw, turn = clamp(num(o.turn, 0), -20, 20) * Math.PI / 180;
        var lit = o.lit === undefined ? null : num(o.lit, 0), made = it.made, body = it.body, gesture = Looks.life[p.name];
        it.draw = function (t) {
          var q = clamp((t - start) / draw, 0, 1);
          it.g.visible = q > 0;
          it.g.rotation.set(0, turn, 0);
          var jump = p.name === 'figure' ? 0 : Looks.hop(t, said); // a figure has its movement: it does not hop
          it.g.position.y += 0.6 * jump;
          it.g.scale.setScalar(s * grown(q) * it.size * (1 + 0.14 * jump));
          if (gesture) gesture(body, t, { beat: beat(t), bar: bar(t), duration: scene.duration });
          if (made.glow) made.glow.intensity = lit === null ? 0.3 : ease.inOut((t - lit) / 0.6) * (0.46 + 0.12 * beat(t));
        };
      });
      // a piece moves a little around its place, never onto another
      planned.forEach(function (p) {
        p.it.moves.forEach(function (m) {
          var dx = clamp(m.to.x - p.it.at.x, -0.008 * UW, 0.008 * UW), dz = clamp(m.to.z - p.it.at.z, -0.008 * UH, 0.008 * UH);
          m.to = p.it.at.clone().add(new THREE.Vector3(dx, 0, dz));
          m.scale = clamp(m.scale, 0.85, 1.05);
        });
      });
      return chosen;
    }

    function bar(t) { return scene.downbeats.filter(function (d) { return d <= t; }).length; }

    // slip says whether a name is another one with a letter missing, added or changed: a slip of the writer, not another thing.
    function slip(a, b) {
      if (a.length < 4 || Math.abs(a.length - b.length) > 1) return false;
      var i = 0;
      while (i < a.length && a[i] === b[i]) i++;
      return a.slice(i + (a.length >= b.length ? 1 : 0)) === b.slice(i + (b.length >= a.length ? 1 : 0));
    }

    var verbs = {
      // shape puts a solid piece on the table. role is what it is in the scene: main, side or small; the kit gives it its size and place, and `at` only
      // says which side it would rather be on.
      shape: function (o) {
        o = o || {};
        var name = String(o.name === undefined || o.name === null ? '' : o.name).toLowerCase();
        if (!MAKERS.hasOwnProperty(name)) {
          var near = Looks.alias[name] || Object.keys(MAKERS).filter(function (n) { return slip(name, n); })[0];
          if (!near || !MAKERS.hasOwnProperty(near)) { Looks.warn('there is no piece "' + o.name + '" and none near it: left out'); return; }
          Looks.warn('unknown shape "' + o.name + '": drawn as "' + near + '"');
          name = near;
        }
        var it = thing(o, new THREE.Vector3());
        var second = name === 'figure' && planned.some(function (p) { return p.name === 'figure'; });
        var main = colour(o.color, second ? 'indigo' : NATURAL[name] || PAINTS[name.length % PAINTS.length]);
        it.body = new THREE.Group();
        it.g.add(it.body);
        it.colour = main;
        it.made = scene.set && name === 'figure' ? null : MAKERS[name](it.body, main, items.length, o); // in a set the figure is made once it is placed
        it.name = name;
        it.ahead = true;
        planned.push({ it: it, o: o, name: name });
      },

      // line lays a cord on the table from one place to another.
      line: function (o) {
        o = o || {};
        var a = ground(Looks.at('a line', o.from, [0.2, 0.5], 0, 0), 0.01), b = ground(Looks.at('a line', o.to, [0.8, 0.5], 0, 0), 0.01);
        var it = thing(o, new THREE.Vector3()), m = matte(colour(o.color, 'red'));
        var cord = block(1, 0.06, 0.06, m, it.g), start = when(o), draw = Math.max(0.05, num(o.draw, 0.8));
        var d = b.clone().sub(a);
        it.ahead = true;
        it.draw = function (t) {
          var p = ease.inOut((t - start) / draw);
          it.g.visible = p > 0;
          cord.scale.x = Math.max(0.001, d.length() * p);
          cord.position.copy(a.clone().addScaledVector(d, p / 2));
          cord.rotation.y = -Math.atan2(d.z, d.x);
        };
      },

      // dot is a small bead that answers the beat.
      dot: function (o) {
        o = o || {};
        var it = thing(o, ground(Looks.at('a dot', o.at, [0.5, 0.5], 0, 0), num(o.up, 0.02)));
        var r = o.size === 'large' ? 0.2 : 0.1;
        it.beads = [mesh(new THREE.SphereGeometry(r, 20, 14), matte(colour(o.color, 'red'), { emissive: 0x501008 }), it.g)];
        var start = when(o);
        it.draw = function (t) {
          var p = clamp((t - start) / 0.3, 0, 1);
          it.g.visible = p > 0;
          it.g.scale.setScalar(grown(p) * (1 + 0.55 * beat(t)));
        };
      },

      // rays are small beads of light that burst from a point, facing the camera.
      rays: function (o) {
        o = o || {};
        var it = thing(o, ground(Looks.at('rays', o.at, [0.5, 0.5], 0, 0), num(o.up, 0.1)));
        var count = Math.round(clamp(num(o.count, 14), 3, 48)), inner = clamp(num(o.from, 0.08), 0, 0.8) * UH, outer = clamp(num(o.to, 0.14), 0, 0.9) * UH;
        var beads = [], m = new THREE.MeshBasicMaterial({ color: colour(o.color, 'mustard') });
        for (var i = 0; i < count; i++) {
          var a = (i + 0.5) / count * 2 * Math.PI;
          var bead = mesh(new THREE.SphereGeometry(0.09, 10, 8), m, it.g);
          bead.castShadow = false;
          beads.push({ node: bead, a: a, r: inner + (outer - inner) * (i % 2 ? 1 : 0.6) });
        }
        var start = when(o), flat = !!o.flat;
        it.beads = beads.map(function (b) { return b.node; });
        it.draw = function (t) {
          var p = ease.out((t - start) / 0.45);
          it.g.visible = p > 0;
          beads.forEach(function (b) {
            var r = inner * 0.6 + (b.r - inner * 0.6) * p;
            b.node.position.set(Math.cos(b.a) * r, flat ? 0 : Math.sin(b.a) * r, flat ? Math.sin(b.a) * r : 0);
            b.node.scale.setScalar(1 + 0.5 * beat(t));
          });
        };
      },

      // wave is the string: a cord from one place to another at a height, still until it is plucked.
      wave: function (o) {
        o = o || {};
        var a = ground(Looks.at('a wave', o.from, [0.2, 0.5], 0, 0), num(o.up, 0.04)), b = ground(Looks.at('a wave', o.to, [0.8, 0.5], 0, 0), num(o.up, 0.04));
        var height = clamp(num(o.height, 0.08), 0, 0.3) * UH, cycles = clamp(num(o.cycles, 4), 0.5, 20), still = clamp(num(o.start, 0), 0, 0.9);
        var it = thing(o, new THREE.Vector3()), m = matte(colour(o.color, 'red'), { emissive: 0x40100a });
        var start = when(o), draw = Math.max(0.05, num(o.draw, 1.2)), pluck = num(o.pluck, start);
        it.offset = function (p, t) {
          if (p <= still || t <= pluck) return 0;
          var q = (p - still) / (1 - still);
          var swing = height * (0.55 + 0.6 * beat(t)) * ease.out((t - pluck) / 0.35);
          return Math.sin(q * cycles * 2 * Math.PI - (t - pluck) * 9) * swing * Math.pow(Math.sin(Math.PI * q), 0.7);
        };
        it.a = a;
        it.b = b;
        var tube = null;
        it.ahead = true;
        it.draw = function (t) {
          var head = o.there ? (t >= start - 1e-6 ? 1 : 0) : ease.inOut((t - start) / draw);
          it.g.visible = head > 0.001;
          if (tube) { it.g.remove(tube); tube.geometry.dispose(); tube = null; }
          if (head <= 0.001) return;
          var pts = [];
          for (var i = 0; i <= 90; i++) {
            var p = head * i / 90, v = a.clone().lerp(b, p);
            v.y += it.offset(p, t);
            pts.push(v);
          }
          tube = mesh(new THREE.TubeGeometry(new THREE.CatmullRomCurve3(pts), 180, 0.05, 8, false), m, it.g);
        };
      },

      move: function (o) {
        o = o || {};
        var it = byId[o.id];
        if (!it) { Looks.warn('move: there is no thing "' + o.id + '"'); return; }
        var to = o.to ? ground(Looks.at('a move of "' + o.id + '"', o.to, [0.5, 0.5], 0.02, 0.02), num(o.up, it.at.y / UH)) : it.at.clone();
        if (!o.to && typeof o.up === 'number') to.y = o.up * UH;
        it.moves.push({ to: to, scale: clamp(num(o.scale, 1), 0.05, 8), 'in': when(o), over: Math.max(0.05, num(o.over, 1)) });
      },

      // hands puts the hands on the clock with the given id: they turn fast, slow down and are still from `stop` on.
      hands: function (o) {
        o = o || {};
        var it = byId[o.id];
        if (!it || !it.made || !it.made.radius) {
          var found = items.filter(function (x) { return x.made && x.made.radius; })[0];
          if (!found) { Looks.warn('hands: there is no clock'); return; }
          it = found;
        }
        var c = it.made.centre, r = it.made.radius;
        var hand = function (len, wide, colourOf, z) {
          var pivot = new THREE.Group();
          pivot.position.set(c.x, c.y, c.z + z);
          block(wide, len, 0.035, matte(colourOf), pivot, 0, len / 2, 0);
          it.body.add(pivot);
          return pivot;
        };
        it.body.traverse(function (n) { if (n.userData.part === 'hand') n.visible = false; });
        var short = hand(r * 0.5, 0.075, COLOURS.indigo, 0.0), long = hand(r * 0.8, 0.045, COLOURS.red, 0.05);
        mesh(new THREE.SphereGeometry(0.075, 16, 12), matte(COLOURS.wood), it.g, c.x, c.y, c.z + 0.08);
        var start = when(o), stop = Math.max(start + 0.2, num(o.stop, scene.duration));
        var angle = function (t) {
          var span = stop - start, p = clamp((t - start) / span, 0, 1);
          return 420 * span * (p - p * p / 2) * Math.PI / 180;
        };
        clockHand = {
          node: long,
          ends: function (t) {
            var an = angle(t), s = it.g.scale.x;
            var at = function (x, y, z) { return toWorld(new THREE.Vector3(x, y, z).multiplyScalar(s).add(it.g.position)); };
            return [at(c.x, c.y, c.z + 0.1), at(c.x + Math.sin(an) * r * 0.8, c.y + Math.cos(an) * r * 0.8, c.z + 0.1)];
          }
        };
        var before = it.draw;
        it.draw = function (t) {
          before(t);
          long.rotation.z = -angle(t);
          short.rotation.z = -(angle(t) / 12 + 0.7);
        };
      },

      beat: function (o) {
        o = o || {};
        var it = byId[o.id];
        if (!it) { Looks.warn('beat: there is no thing "' + o.id + '"'); return; }
        it.breathe = 1;
      },

      // shot says how the scene is seen: the kit puts the places of the pieces, their sizes and the camera.
      shot: function (o) { asked = typeof o === 'string' ? { name: o } : o || {}; },

      camera: function () { Looks.warn('camera: the camera is the one of the shot; the call was left out'); },

      // portal: from `in` the camera leans towards the window of a house and the next scene grows out of it.
      portal: function (o) {
        o = o || {};
        if (scene.set) return; // in a set the join is the place's: a window when it changes
        if (Looks.given) { Looks.warn('portal: the joins are given; the call was left out'); return; }
        var it = byId[o.id], at = clamp(num(o['in'], scene.duration - 1.5), 0, scene.duration - 0.4);
        at = Math.max(at, scene.duration - 0.8); // later than that it would cover the word of the line as it is sung
        if (!it || !it.made || !it.made.pane) {
          Looks.warn('portal: "' + o.id + '" is not a thing with a window (a house); a window opened on the next scene instead');
          join = { kind: 'window', 'in': at };
          return;
        }
        join = { kind: 'portal', 'in': at, house: it };
      },

      // stretch: from `in` the long hand of the clock leaves it and goes to where the next scene has its string.
      stretch: function (o) {
        o = o || {};
        if (scene.set) return; // in a set the join is the place's: a window when it changes
        if (Looks.given) { Looks.warn('stretch: the joins are given; the call was left out'); return; }
        var at = clamp(num(o['in'], scene.duration - 1.2), 0, scene.duration - 0.3);
        if (!clockHand) {
          Looks.warn('stretch: the scene has no hands to stretch; a window opened on the next scene instead');
          join = { kind: 'window', 'in': at };
          return;
        }
        var to = Array.isArray(o.to) && o.to.length === 2 ? o.to : [[0.04, 0.66], [0.96, 0.66]];
        join = { kind: 'stretch', 'in': at, to: to.map(function (p) { var q = Looks.at('the end of a stretch', p, [0.5, 0.5], 0, 0); return [q[0] * W, q[1] * H]; }) };
      },

      words: function (line, o) {
        o = o || {};
        var set = Looks.typeset(line, o, measure, W, FULL, holds), big = new Map();
        if (!line || !line.words) return;
        if (!Looks.letter || (Looks.bare && !Looks.bareWord)) { pending.push({ line: line, o: { accent: o.accent }, big: big }); return; }
        var ink = type.accent || css(COLOURS.red);
        set.big.forEach(function (b) {
          var alpha = Looks.arrival(b.w), at = [0.5, 0.2], up = 0.3, cutAt = 1e9;
          var it = thing({}, ground(at, up)), height = Math.min(b.part, 0.18) * UH * 0.8;
          bigCards.forEach(function (other) { other.cutAt(b.w.start - 0.3); });
          var parts = [];
          if (b.how === 'ride') {
            var x = 0;
            Array.from(b.text).forEach(function (ch) { var c = card(ch, height, ink, it.g, behindBig ? 2 : 1); parts.push({ c: c, x: x + c.width / 2 }); x += c.width + height * 0.05; });
            parts.forEach(function (p) { p.x -= x / 2; });
          } else parts.push({ c: card(b.text, height, ink, it.g, behindBig ? 2 : 1), x: 0 });
          var tight = null;
          if (TALL) { // the ink of the whole word, its letters as parts of that box, from the top
            var x0 = 1e9, x1 = -1e9, y0 = 1e9, y1 = -1e9, each = [];
            parts.forEach(function (p) {
              var k = p.c.ink;
              x0 = Math.min(x0, p.x + k.x0); x1 = Math.max(x1, p.x + k.x1); y0 = Math.min(y0, k.y0); y1 = Math.max(y1, k.y1);
              k.letters.forEach(function (l) { each.push([p.x + l[0], l[1], p.x + l[2], l[3]]); });
            });
            tight = { x0: x0, x1: x1, y0: y0, y1: y1, letters: each.map(function (l) { return [(l[0] - x0) / (x1 - x0), (y1 - l[3]) / (y1 - y0), (l[2] - x0) / (x1 - x0), (y1 - l[1]) / (y1 - y0)]; }) };
          }
          bigCards.push({ ink: tight, it: it, letters: Looks.lettersOf(b.text, function (t) { return measure(t, 160); }), word: b.w, start: b.w.start, until: b.out, parts: parts, height: height, tall: 0.21 * FULL * Math.min(b.part, 0.18) / 0.18 * (behindBig ? 1.9 : 1), cutAt: function (at) { cutAt = Math.min(cutAt, at); } });
          it.draw = function (t) {
            var k = alpha(t) * (1 - clamp((t - Math.min(b.out, cutAt)) / 0.35, 0, 1));
            it.g.visible = k > 0.001;
            var wave = byId[b.on];
            parts.forEach(function (p) {
              p.c.opacity(k);
              var y = 0;
              if (wave) y = wave.offset(clamp((it.at.x + p.x - wave.a.x) / (wave.b.x - wave.a.x), 0, 1), t);
              p.c.group.position.set(p.x, y, 0);
            });
            if (b.how === 'stop') {
              var left = 1 - clamp((t - b.w.start) / (b.until - b.w.start), 0, 1), q = left * left;
              it.g.position.x = it.at.x - q * height * 2;
              it.g.rotation.z = q * 0.3;
              it.g.scale.setScalar(1);
            } else it.g.scale.setScalar(1 + 0.25 * (1 - ease.out((t - b.w.start) / 0.3)));
          };
          big.set(b.w, { text: b.w.text, start: b.w.start, alpha: alpha, key: true, size: b.part });
        });
        pending.push({ line: line, o: o, big: big });
      }
    };

    if (Looks.given) {
      if (scene.index === 0) join = { kind: 'window', 'in': scene.duration - 1.3 };
      if (scene.index === 1) join = { kind: 'thread', 'in': scene.duration - 1.2 };
      if (scene.index === 2) verbs.wave({ id: 'string', from: [0.04, 0.66], to: [0.96, 0.66], up: 0.055, 'in': 0, there: true, height: 0.06, pluck: scene.lines[0].words[0].start });
    }

    // writeLine puts the small line where it was found room for it.
    function writeLine(p, spot) {
      var opts = { keep: true, spot: spot };
      for (var key in p.o) opts[key] = p.o[key];
      var set = Looks.typeset(p.line, opts, measure, W, FULL, []), placed = new Map();
      set.small.forEach(function (s) {
        var alpha = Looks.arrival(s.w);
        small.push({ s: s, size: set.size, first: p.line.words[0].start, leaves: spot.leaves });
        placed.set(s.w, { text: s.w.text, start: s.w.start, alpha: alpha, key: s.hot && !s.dim, size: set.size / H, dim: s.dim });
      });
      p.line.words.forEach(function (w) {
        if (p.big.has(w)) words.push(p.big.get(w));
        else if (placed.has(w)) words.push(placed.get(w));
      });
    }

    // inBand puts a line in the band under the picture, or over it: one row if it fits at its size, else smaller, two rows if it does not.
    function inBand(p) {
      // the band is not part of the picture: the line stays until the scene ends
      var start = Math.max(0, p.line.words[0].start - 0.03), end = scene.duration, max = 0.94 * W;
      if (TALL) {
        var up = Looks.upright(p.line, type, measure, W, FULL, above, 8);
        up.leaves = Looks.stays(p.line, null, scene.duration);
        writeLine(p, up);
        lines.push({ text: p.line.words.map(function (w) { return w.text; }).join(' '), box: up.box, cleared: false, from: start, to: end });
        return;
      }
      var size = { small: 32, large: 50 }[type.size] || 40, least = { small: 26, large: 40 }[type.size] || 32;
      var whole = p.line.words.map(function (w) { return w.text; }).join(' ');
      while (size > least && measure(whole, size) > 0.92 * W) size -= 2;
      if (Looks.rowsOf(p.line.words, size, max, measure) > 1) size = Math.min(size, 40);
      while (size > 20 && Looks.rowsOf(p.line.words, size, max, measure) * size * 1.25 > 104) size -= 2;
      var box = above ? [0, -BAND, W, 0] : [0, LAYOUT, W, FULL];
      var spot = { cx: W / 2, cy: above ? -BAND / 2 : LAYOUT + BAND / 2, size: size, max: max, free: above, cleared: false, box: box, leaves: Looks.stays(p.line, null, scene.duration) };
      writeLine(p, spot);
      lines.push({ text: p.line.words.map(function (w) { return w.text; }).join(' '), box: box, cleared: false, from: start, to: end });
    }

    // pose is where the camera of this scene is in the world: what it looks at, how far it is, and from how much above and from the side.
    function pose(t) {
      if (lastView) {
        var w = lastView(t), away = w.H * METRE * WIDER / (2 * Math.tan(FOV * Math.PI / 360));
        return { at: toWorld(new THREE.Vector3(w.x * METRE, w.y * METRE, w.z * METRE)), away: away * (bare ? NEARER : 1), tilt: bare ? Math.max(w.tilt, DOWN) : w.tilt, yaw: w.yaw };
      }
      var v = staged.camera(t), tilt = v.tilt * Math.PI / 180, yaw = v.yaw * Math.PI / 180;
      var much = hero ? clamp(v.tall, 0.45, 0.78) : v.tall; // a figure is neither lost nor cut
      var tall = mainTall, away = tall * WIDER / (much * 2 * Math.tan(FOV * Math.PI / 360)), seen = tall * WIDER / much; // the height the picture shows at that distance
      var at = new THREE.Vector3(mainAt.x + v.to[0] * tall, v.to[1] * tall, mainAt.z + v.to[2] * tall);
      var right = new THREE.Vector3(Math.cos(yaw), 0, -Math.sin(yaw));
      var up = new THREE.Vector3(-Math.sin(yaw) * Math.sin(tilt), Math.cos(tilt), -Math.cos(yaw) * Math.sin(tilt));
      if (hero) { // the camera goes after the figure as it walks
        var f = hero.it.made.fig.follow(t);
        at.x += (f[0] * METRE + apartBy / 2) * area.k;
        at.z += f[1] * METRE * area.k;
      }
      at.addScaledVector(right, -(v.sx - 0.5) * seen * W / LAYOUT).addScaledVector(up, (SEAT + v.dy - 0.5) * seen);
      return { at: at, away: away * (bare ? NEARER : 1), tilt: bare ? Math.max(v.tilt, DOWN) : v.tilt, yaw: v.yaw };
    }

    return {
      set: !!scene.set,
      // lit is what the set's own pieces take that the scene is about
      lit: function () {
        return (built ? built.fixtures : []).filter(function (x) { return x.f.lit; }).map(function (x) {
          var box = new THREE.Box3().setFromObject(x.holder), out = [1e9, 1e9, -1e9, -1e9], v = new THREE.Vector3();
          for (var n = 0; n < 8; n++) {
            v.set(n & 1 ? box.max.x : box.min.x, n & 2 ? box.max.y : box.min.y, n & 4 ? box.max.z : box.min.z).project(camera);
            var at = [(v.x + 1) * W / 2, (1 - v.y) * H / 2];
            out = [Math.min(out[0], at[0]), Math.min(out[1], at[1]), Math.max(out[2], at[0]), Math.max(out[3], at[1])];
          }
          return out;
        });
      },
      // heights is how tall each piece of the scene stands, in metres of its set: its own or, when the set has it already, the set's
      heights: function () {
        var out = {};
        planned.forEach(function (p) {
          if (p.name === 'figure') {
            var box = new THREE.Box3().setFromPoints(points(p.it.body.clone()));
            out.figure = box.max.y - box.min.y; // the figure is built in metres
            return;
          }
          var own = built.fixtures.filter(function (x) { return x.f.lit && x.f.p === p.name; })[0];
          out[p.name] = p.metres || own && own.metres || 0;
        });
        return out;
      },
      // covering is what stands between the camera, as it is now, and the figure
      covering: function (t) { world.updateMatrixWorld(true); return between(t, covers).map(function (c) { return c.name; }); },
      // behind is which things of the scene have a thing of the set in front of them
      behind: function () { world.updateMatrixWorld(true); return covers.filter(function (c) { return c.piece && !c.gone && behind(c); }).map(function (c) { return c.name; }); },
      // drop takes a large word off: the line keeps it as any other word
      drop: function (card) {
        card.it.draw = function () { card.it.g.visible = false; };
        card.it.g.visible = false;
        bigCards.splice(bigCards.indexOf(card), 1);
        pending.forEach(function (p) {
          if (!p.big['delete'](card.word) || p.big.size) return;
          var o = {};
          for (var key in p.o) if (key !== 'big') o[key] = p.o[key];
          p.o = o;
        });
      },
      verbs: verbs, done: arrange, names: function () { return planned.map(function (p) { return p.name; }); }, words: function () { return words; },
      // pieces is the shapes that are there, with the box each takes of the picture.
      pieces: function () {
        world.updateMatrixWorld(true);
        return items.filter(function (it) { return it.role && it.g.visible; }).map(function (it) {
          var box = [1e9, 1e9, -1e9, -1e9], v = new THREE.Vector3();
          it.g.traverse(function (node) {
            if (!node.isMesh) return;
            var at = node.geometry.attributes.position;
            for (var i = 0; i < at.count; i += Math.max(1, Math.floor(at.count / 80))) {
              v.fromBufferAttribute(at, i).applyMatrix4(node.matrixWorld).project(camera);
              var x = (v.x + 1) * W / 2, y = (1 - v.y) * H / 2;
              box = [Math.min(box[0], x), Math.min(box[1], y), Math.max(box[2], x), Math.max(box[3], y)];
            }
          });
          var far = function (x) { return camera.position.distanceTo(x.g.getWorldPosition(new THREE.Vector3())); };
          var main = items.filter(function (x) { return x.role === 'main'; })[0];
          return { name: it.name, role: it.role, front: !!main && it !== main && far(it) < far(main) - 0.5, box: box };
        });
      },
      camera: function () { var p = current; return { x: (p.at.x - area.x) / UW, y: p.at.y / UH, zoom: AWAY / p.away, yaw: p.yaw, tilt: p.tilt }; },
      duration: scene.duration, pose: pose,
      join: function () { return join; },
      built: function () { return !!staged || !!layout; },
      // env lights the picture as the set of this scene is lit
      env: function () {
        var e = built ? built.env(hemi, sun) : null;
        if (!e) {
          hemi.color.setHex(0xfff1de);
          hemi.groundColor.setHex(0x8a6a58);
          hemi.intensity = 0.66;
          sun.color.setHex(0xffdfb0);
          sun.intensity = 0.68;
        }
        hemi.intensity *= (bare ? LIGHT : 1) * (1 - 0.36 * dusk); // the dusk is while a lamp does something
        sun.intensity *= (bare ? LIGHT : 1) * (1 - 0.42 * dusk);
        lens.uniforms.dusk.value = dusk;
        sunFrom = e ? e.sun : [-0.55, 1.1, 0.7];
        behind = e ? e.sky : null;
        world.background = behind || wood;
        table.visible = !e || e.table;
      },
      // letters is where the words of its line are at t, on the picture
      letters: function (t) {
        return small.filter(function (e) { return Looks.entrance(e.s.w, t, enter, e.first).alpha > 0.2 && t < e.leaves; }).map(function (e) {
          ctx.font = fontOf(e.size);
          return [e.s.x, e.s.y - e.size * 0.8, e.s.x + ctx.measureText(e.s.w.text).width, e.s.y + e.size * 0.25];
        });
      },
      root: root, bigCards: bigCards, items: items, byId: byId, pending: pending, lines: function () { return lines; }, writeLine: writeLine, band: inBand,
      // lineFoot is under the line of a vertical picture that has it above (the line itself is written after), 0 with it below
      lineFoot: function () {
        return TALL && above ? Math.max.apply(null, pending.map(function (p) { return Looks.upright(p.line, type, measure, W, FULL, true, 8).box[3] + 16; }).concat(0)) : 0;
      },
      update: function (t) {
        dusk = 0;
        items.forEach(function (it) { it.size = 1; place(it, t + it.lead); if (it.draw) it.draw(t + it.lead); });
        if (built) built.update(t, lastView ? lastView(t) : null);
      },
      // veil: the line goes over the picture, which takes the whole frame; else it has a band beside the picture, if there is a line at all
      top: above ? BAND : 0, above: above, veil: veil, shade: bare ? SHADE : 1, solid: BAND > 0 && !veil, behind: behindBig,
      hand: function () { return clockHand; },
      small: function (t) {
        ctx.textAlign = 'left';
        small.forEach(function (e) {
          var s = e.s, how = Looks.entrance(s.w, t, enter, e.first), k = how.alpha * (1 - clamp((t - e.leaves) / 0.25, 0, 1)) * (s.dim ? 0.45 : 1);
          if (k <= 0) return;
          ctx.globalAlpha = k;
          ctx.font = fontOf(e.size);
          ctx.lineJoin = 'round';
          ctx.lineWidth = 9 * e.size / 40;
          ctx.strokeStyle = 'rgba(36,24,30,0.85)';
          ctx.fillStyle = s.hot && !s.dim ? type.accent || css(COLOURS.mustard) : type.color || css(COLOURS.cream);
          var y = s.y + how.rise;
          if (!how.letter) {
            ctx.strokeText(s.w.text, s.x, y);
            ctx.fillText(s.w.text, s.x, y);
          } else {
            var chars = Array.from(s.w.text), at = chars.map(function (c, i) { return s.x + ctx.measureText(chars.slice(0, i).join('')).width; });
            [ctx.strokeText, ctx.fillText].forEach(function (put) {
              chars.forEach(function (c, i) {
                var part = how.letter(i);
                if (part <= 0) return;
                ctx.globalAlpha = k * part;
                put.call(ctx, c, at[i], y + (enter === 'letter' ? 8 * (1 - part) : 0));
              });
            });
            if (how.typing) {
              ctx.globalAlpha = k;
              ctx.fillRect(s.x + ctx.measureText(chars.slice(0, how.typing).join('')).width + 2, y - e.size * 0.75, Math.max(2, e.size / 14), e.size * 0.92);
            }
          }
        });
        ctx.globalAlpha = 1;
      }
    };
  }

  var current = null;

  // between blends two poses: it keeps a point still while it gets closer or farther, as the camera of the page does
  function between(a, b, e) {
    var za = 1 / a.away, zb = 1 / b.away, z = za * Math.pow(zb / za, e);
    var w = Math.abs(zb - za) < 1e-9 ? 1 - e : (1 / z - 1 / zb) / (1 / za - 1 / zb);
    return { at: b.at.clone().lerp(a.at, w), away: 1 / z, tilt: a.tilt + (b.tilt - a.tilt) * e, yaw: a.yaw + (b.yaw - a.yaw) * e };
  }

  var stash = document.createElement('canvas');
  stash.width = W;
  stash.height = FULL;
  var wordsNow = document.createElement('canvas'), wordsNext = document.createElement('canvas');
  wordsNow.width = wordsNext.width = W;
  wordsNow.height = wordsNext.height = FULL;
  var startOf = function (i) { var s = 0; for (var k = 0; k < i; k++) s += scenes[k].duration; return s; };

  // arrange puts every piece of the table as it is at moment t of scene i, and the camera where it looks.
  function arrange(i, t) {
    var one = scenes[i], join = one.join();
    var now = startOf(i) + t;
    frame(one);
    scenes.forEach(function (s, k) {
      if (s.hand()) s.hand().node.visible = true; // whatever another moment left hidden
      s.update(now - startOf(k));
    });
    var view = one.pose(t);
    if (join && scenes[i + 1] && t > join['in']) {
      if (join.kind === 'portal') {
        world.updateMatrixWorld(true);
        var h = join.house, pane = h.made.pane, to = h.g.localToWorld(new THREE.Vector3(pane.x, pane.y, pane.z));
        view = between(view, { at: to, away: view.away * 0.75, tilt: view.tilt, yaw: view.yaw }, ease.inOut((t - join['in']) / (one.duration - join['in'])));
      }
      if (join.kind === 'stretch') one.hand().node.visible = false;
    }
    one.env();
    current = look(view);
    fit(one);
    clear(one);
  }

  // clear hides the beads of light that would be seen across a large word.
  function clear(one) {
    var boxes = one.bigCards.filter(function (b) { return b.it.g.visible; }).map(onScreen).filter(Boolean), v = new THREE.Vector3();
    one.items.forEach(function (it) {
      (it.beads || []).forEach(function (node) {
        it.g.updateMatrixWorld(true);
        node.getWorldPosition(v).project(camera);
        var x = (v.x + 1) * W / 2, y = (1 - v.y) * H / 2;
        node.visible = !boxes.some(function (b) { return x > b[0] - 14 && x < b[2] + 14 && y > b[1] - 14 && y < b[3] + 14; });
      });
    });
  }

  var EDGE = TALL ? (Looks.SAFE.left + 0.01) * W : 16; // the margin a large word keeps from the picture
  var BIG = TALL ? 0.22 : 0.15; // the height of the middle of the large word, a part of the picture

  // onScreen is the box a large word takes of the picture with the camera as it is.
  function onScreen(b) {
    var g = b.it.g, v = new THREE.Vector3(), out = [1e9, 1e9, -1e9, -1e9];
    g.updateMatrixWorld(true);
    if (b.ink) { // in a vertical picture what is seen of it is its ink
      for (var c = 0; c < 4; c++) {
        v.set(c & 1 ? b.ink.x1 : b.ink.x0, c & 2 ? b.ink.y1 : b.ink.y0, 0).applyMatrix4(g.matrixWorld).project(camera);
        if (v.z > 1 || v.z < -1) return null;
        var sx = (v.x + 1) * W / 2, sy = (1 - v.y) * H / 2;
        out = [Math.min(out[0], sx), Math.min(out[1], sy), Math.max(out[2], sx), Math.max(out[3], sy)];
      }
      return out;
    }
    for (var n = 0; n < b.parts.length; n++) {
      var at = b.parts[n].c.group.position, half = b.parts[n].c.width / 2;
      for (var k = 0; k < 4; k++) {
        v.set(at.x + (k & 1 ? half : -half), at.y + (k & 2 ? b.parts[n].c.up : -0.3) * b.height, 0).applyMatrix4(g.matrixWorld).project(camera);
        if (v.z > 1 || v.z < -1) return null;
        var x = (v.x + 1) * W / 2, y = (1 - v.y) * H / 2;
        out = [Math.min(out[0], x), Math.min(out[1], y), Math.max(out[2], x), Math.max(out[3], y)];
      }
    }
    return out;
  }

  // onBox is the box a thing of a scene takes of the picture, its letters apart; null when none of it is seen.
  function onBox(g) {
    var box = [1e9, 1e9, -1e9, -1e9], v = new THREE.Vector3();
    (function walk(node) {
      if (!node.visible || node.userData.letter) return;
      node.children.forEach(walk);
      if (!node.isMesh) return;
      var at = node.geometry.attributes.position;
      for (var i = 0; i < at.count; i += Math.max(1, Math.floor(at.count / 60))) {
        v.fromBufferAttribute(at, i).applyMatrix4(node.matrixWorld).project(camera);
        if (v.z > 1 || v.z < -1) continue;
        var x = (v.x + 1) * W / 2, y = (1 - v.y) * H / 2;
        box = [Math.min(box[0], x), Math.min(box[1], y), Math.max(box[2], x), Math.max(box[3], y)];
      }
    })(g);
    return box[2] > box[0] ? box : null;
  }

  // fit puts the large words of a scene in their band at the top of the picture, over the pieces and away from the small line, never taller than a quarter
  // of the frame.
  function fit(one) {
    one.bigCards.forEach(function (b) {
      var g = b.it.g;
      if (!g.visible) return;
      g.rotation.y = current.yaw * Math.PI / 180; // it faces the camera wherever it goes
      var want = b.spot || { x: W / 2, y: BIG * LAYOUT, s: 1 };
      for (var pass = 0; pass < 5; pass++) {
        var box = onScreen(b);
        if (!box) return;
        var wd = box[2] - box[0], ht = box[3] - box[1];
        var s = b.ink ? (b.spot ? b.spot.w / wd : Math.min(0.74 * W / wd, 0.12 * LAYOUT / ht)) : Math.min(b.tall * want.s / ht, (W - 2 * EDGE) / wd);
        if (b.ink ? Math.abs(s - 1) > 0.002 : s < 0.99 || (pass === 0 && s > 1.01)) { g.scale.multiplyScalar(s); continue; } // the ink of a vertical picture goes to the margins: to the pixel
        var dx = want.x - (box[0] + box[2]) / 2, dy = want.y - (box[1] + box[3]) / 2;
        if (Math.abs(dx) < 0.5 && Math.abs(dy) < 0.5) return;
        var seen = g.getWorldPosition(new THREE.Vector3()).applyMatrix4(camera.matrixWorldInverse);
        var unit = 2 * -seen.z * Math.tan(FOV * Math.PI / 360) / LAYOUT / one.root.scale.x;
        g.position.addScaledVector(new THREE.Vector3().setFromMatrixColumn(camera.matrixWorld, 0), dx * unit);
        g.position.addScaledVector(new THREE.Vector3().setFromMatrixColumn(camera.matrixWorld, 1), -dy * unit);
      }
    });
  }

  // room finds where each large word of scene i goes, looking at what the scene shows all the while the word is there.
  function room(i) {
    var one = scenes[i];
    if (!one.set) return;
    if (one.behind) { // it stands behind the figure, or behind the main piece: nothing to keep clear of
      one.bigCards.forEach(function (b) {
        arrange(i, clamp(b.start + 0.4, 0, one.duration - 0.05));
        var box = null;
        one.items.forEach(function (it) { if (it.name === 'figure' && !box) box = onBox(it.g); });
        one.items.forEach(function (it) { if (it.role === 'main' && !box) box = onBox(it.g); });
        b.spot = box ? { x: clamp((box[0] + box[2]) / 2, 0.3 * W, 0.7 * W), y: clamp(box[1] + 0.02 * (box[3] - box[1]), 0.24 * LAYOUT, 0.55 * LAYOUT), s: 1 } : { x: W / 2, y: 0.3 * LAYOUT, s: 1 };
        if (TALL) b.spot = null;
        readable(i, b);
      });
      return;
    }
    one.bigCards.slice().forEach(function (b) {
      var taken = [], wide = 0, tall = 0, from = Math.min(b.start + 0.3, one.duration - 0.1), to = Math.max(from, Math.min(one.duration - 0.1, b.until));
      for (var k = 0; k <= 6; k++) {
        arrange(i, from + (to - from) * k / 6);
        b.it.g.visible = true;
        fit(one);
        var box = onScreen(b);
        if (box) {
          wide = Math.max(wide, box[2] - box[0]);
          tall = Math.max(tall, box[3] - box[1]);
        }
        one.pieces().forEach(function (p) { taken.push(p.box); });
        one.lit().forEach(function (b) { taken.push(b); });
      }
      b.spot = Looks.bigSpot(wide, tall, taken, W, LAYOUT, BIG);
      if (!b.spot) one.drop(b);
    });
  }

  // readable moves a large word that stands behind the figure aside where the figure would hide one of its letters.
  var small = document.createElement('canvas');
  function readable(i, b) {
    var one = scenes[i], from = Math.min(b.start + 0.3, one.duration - 0.1), to = Math.max(from, Math.min(one.duration - 0.1, TALL ? one.duration : b.until)), moments = TALL ? 13 : 7;
    var seen = Looks.mask(W, FULL, moments), box = null, head = { x: 0, y: 0, n: 0 };
    for (var k = 0; k < moments; k++) {
      arrange(i, from + (to - from) * k / (moments - 1));
      b.it.g.visible = true;
      fit(one);
      if (TALL) headOf(one, from + (to - from) * k / (moments - 1), head);
      if (!box) box = onScreen(b);
      var table = world.background;
      world.background = null;
      camera.layers.set(3);
      world.overrideMaterial = white;
      renderer.setRenderTarget(null);
      renderer.clear();
      renderer.render(world, camera);
      world.overrideMaterial = null;
      camera.layers.set(0);
      world.background = table;
      small.width = seen.cols;
      small.height = seen.rows;
      var c = small.getContext('2d', { willReadFrequently: true });
      c.drawImage(renderer.domElement, 0, 0, W, H, 0, 0, W / Looks.CELL, H / Looks.CELL);
      var alpha = c.getImageData(0, 0, seen.cols, seen.rows).data;
      seen.add(function (x, y) { return alpha[(y * seen.cols + x) * 4 + 3] > 127; });
    }
    if (!box) return;
    if (!TALL) {
      b.spot = Looks.aside(b.spot, box[2] - box[0], box[3] - box[1], b.letters, [0.18, 0.79], seen, W);
      return;
    }
    var top = Looks.SAFE.top * FULL + 4;
    top = Math.max(top, one.lineFoot()); // under the line, when it is above
    var wide = box[2] - box[0], tall = box[3] - box[1];
    var at = Looks.over({ w: wide, h: tall, letters: b.ink.letters }, head.n ? { x: head.x / head.n, y: head.y / head.n } : { x: W / 2, y: 0.3 * FULL }, top, seen);
    b.spot = { x: at.x, y: at.y, w: wide * at.s };
  }

  // headOf adds to sum where the head of who stands before a large word is at t: the figure, or the top of the main piece when there is none.
  function headOf(one, t, sum) {
    var found = null, v = new THREE.Vector3();
    one.items.forEach(function (it) {
      if (it.name !== 'figure' || !it.made || !it.g.visible) return;
      var pose = it.made.fig.at(t), p = FIGURE_POINTS[0];
      it.body.updateWorldMatrix(true, true);
      v.set(pose.P[p[0]][0], pose.P[p[0]][1] + p[1], pose.P[p[0]][2]);
      it.body.localToWorld(v).project(camera);
      var at = { x: (v.x + 1) * W / 2, y: (1 - v.y) * H / 2 };
      if (!found || at.y < found.y) found = at; // of two, the taller
    });
    if (!found) {
      var main = null;
      one.items.forEach(function (it) { if (it.role === 'main' && !main) main = onBox(it.g); });
      if (main) found = { x: (main[0] + main[2]) / 2, y: main[1] + 0.025 * FULL };
    }
    if (!found) return;
    sum.x += found.x;
    sum.y += found.y;
    sum.n++;
  }

  var behindAny = false, cut = document.createElement('canvas'), white = new THREE.MeshBasicMaterial({ color: 0xffffff });
  cut.width = W;
  cut.height = FULL;
  // under lays under the words the large ones that stand behind the cast: the words, less where the figure and the pieces are
  function under(c) {
    var k = cut.getContext('2d');
    camera.layers.set(2);
    renderer.clear();
    renderer.render(world, camera);
    k.globalCompositeOperation = 'source-over';
    k.clearRect(0, 0, W, FULL);
    k.drawImage(renderer.domElement, 0, 0);
    camera.layers.set(3);
    world.overrideMaterial = white;
    renderer.clear();
    renderer.render(world, camera);
    world.overrideMaterial = null;
    k.globalCompositeOperation = 'destination-out';
    k.drawImage(renderer.domElement, 0, 0);
    c.globalCompositeOperation = 'destination-over';
    c.drawImage(cut, 0, 0);
    c.globalCompositeOperation = 'source-over';
  }

  // front draws the large words alone, as the camera sees them, into a canvas of their own.
  function front(into) {
    var table = world.background, c = into.getContext('2d');
    world.background = null;
    camera.layers.set(1);
    renderer.setRenderTarget(null);
    renderer.clear();
    renderer.render(world, camera);
    c.clearRect(0, 0, W, FULL);
    c.drawImage(renderer.domElement, 0, 0);
    if (behindAny) under(c);
    camera.layers.set(0);
    world.background = behind || wood;
  }

  function look(view) {
    // never so level that the sky shows over the table: the top of the picture looks down too
    var tilt = clamp(view.tilt, 11, 85) * Math.PI / 180, yaw = view.yaw * Math.PI / 180, flat = Math.cos(tilt) * view.away;
    camera.position.set(view.at.x + Math.sin(yaw) * flat, view.at.y + Math.sin(tilt) * view.away, view.at.z + Math.cos(yaw) * flat);
    camera.near = Math.max(0.05, view.away * 0.05);
    camera.far = view.away * 8 + 200; // the table goes to where it cannot be told from what is beyond it
    camera.lookAt(view.at);
    table.position.x = Math.round(view.at.x / 25) * 25; // the picture of the planks repeats every 25 units
    camera.updateProjectionMatrix();
    camera.updateMatrixWorld(true);
    lens.uniforms.near.value = camera.near;
    lens.uniforms.far.value = camera.far;
    lens.uniforms.focus.value = view.away;
    lightOn(view.at, clamp(view.away * 0.75, 3, 14));
    return view;
  }

  function shoot() {
    if (Looks.draft) { // without the lens, which is most of the work
      renderer.setRenderTarget(null);
      renderer.render(world, camera);
      return;
    }
    renderer.setRenderTarget(target);
    renderer.render(world, camera);
    renderer.setRenderTarget(null);
    renderer.render(lensScene, lensCamera);
  }

  // boxes is what the pieces under `from` take of the frame, in pixels, with the camera as it is. The table is not a drawing.
  function boxes(from, out) {
    world.updateMatrixWorld(true);
    var v = new THREE.Vector3();
    (function walk(node) {
      if (!node.visible) return;
      node.children.forEach(walk);
      if (!node.isMesh || node.geometry.type === 'PlaneGeometry' && node.geometry.parameters.width > 100) return;
      var pts = [];
      if (node.geometry.type === 'TubeGeometry') {
        var at = node.geometry.attributes.position;
        for (var i = 0; i < at.count; i += 5) pts.push([new THREE.Vector3().fromBufferAttribute(at, i)]);
      } else {
        if (!node.geometry.boundingBox) node.geometry.computeBoundingBox();
        var b = node.geometry.boundingBox, corners = [];
        for (var n = 0; n < 8; n++) corners.push(new THREE.Vector3(n & 1 ? b.max.x : b.min.x, n & 2 ? b.max.y : b.min.y, n & 4 ? b.max.z : b.min.z));
        pts.push(corners);
      }
      pts.forEach(function (group) {
        var x0 = 1e9, y0 = 1e9, x1 = -1e9, y1 = -1e9;
        for (var k = 0; k < group.length; k++) {
          v.copy(group[k]).applyMatrix4(node.matrixWorld).project(camera);
          if (v.z > 1 || v.z < -1) return;
          var x = (v.x + 1) * W / 2, y = (1 - v.y) * H / 2;
          x0 = Math.min(x0, x); y0 = Math.min(y0, y); x1 = Math.max(x1, x); y1 = Math.max(y1, y);
        }
        if (x1 < 0 || y1 < 0 || x0 > W || y0 >= H || (x1 - x0) * (y1 - y0) > 0.85 * W * H) return;
        out.push([x0 - 2, y0 - 2, x1 + 2, Math.min(H - 1, y1 + 2)]);
      });
    })(from);
    return out;
  }

  // ready draws ahead what a scene would begin without, then finds room for its lines.
  function ready(i) {
    var one = scenes[i];
    one.pending.forEach(function (p) {
      if (Looks.letter && !Looks.bare) one.band(p);
    });
  }

  // paneOf is where the window of a house is on the picture, or the middle of it when it cannot be seen.
  function paneOf(house) {
    var pane = house.made.pane, v = new THREE.Vector3(), box = [1e9, 1e9, -1e9, -1e9];
    for (var k = 0; k < 4; k++) {
      house.g.localToWorld(v.set(pane.x + (k & 1 ? 0.5 : -0.5) * pane.w, pane.y + (k & 2 ? 0.5 : -0.5) * pane.h, pane.z)).project(camera);
      if (v.z > 1 || v.z < -1) return { x: W / 2, y: H / 2, w: 0 };
      var x = (v.x + 1) * W / 2, y = (1 - v.y) * H / 2;
      box = [Math.min(box[0], x), Math.min(box[1], y), Math.max(box[2], x), Math.max(box[3], y)];
    }
    return { x: clamp((box[0] + box[2]) / 2, 0, W), y: clamp((box[1] + box[3]) / 2, 0, H), w: clamp(box[2] - box[0], 0, W) };
  }

  // across draws the next scene over this one, p of the way: through a window (from the middle, or from the window of a house), or along a thread.
  function across(i, t, p) {
    var one = scenes[i], next = scenes[i + 1], join = one.join(), view = current;
    var c = stash.getContext('2d');
    var from = [[W / 2, H / 2], [W / 2, H * 0.22]], pane = { x: W / 2, y: H / 2, w: 0 };
    if (join.kind === 'portal') pane = paneOf(join.house);
    if (join.kind === 'stretch') {
      from = one.hand().ends(t).map(function (q) { var v = q.clone().project(camera); return [(v.x + 1) * W / 2, (1 - v.y) * H / 2]; });
    }
    next.update(0); // the window shows the next scene as it is when it begins
    var held = current;
    frame(next);
    var tall = H; // the rows of the next scene, which is what the window shows
    next.env();
    current = look(next.pose(0));
    fit(next);
    var string = next.byId.string, to = join.to || [[0.04 * W, 0.66 * H], [0.96 * W, 0.66 * H]];
    if (string && string.a) {
      to = [string.a, string.b].map(function (q) {
        var v = q.clone().multiplyScalar(next.root.scale.x).add(next.root.position).project(camera);
        return [(v.x + 1) * W / 2, (1 - v.y) * H / 2];
      });
    }
    front(wordsNext);
    shoot();
    c.clearRect(0, 0, W, FULL);
    c.drawImage(renderer.domElement, 0, 0);
    c.drawImage(wordsNext, 0, 0);
    frame(one);
    current = held;
    one.env();
    look(view);
    shoot();
    if (join.kind === 'window' || join.kind === 'portal') {
      var w = pane.w + (W - pane.w) * p, h = w * tall / W;
      var x = pane.x + (W / 2 - pane.x) * p - w / 2, y = pane.y + (tall / 2 - pane.y) * p - h / 2;
      if (w >= 1) ctx.drawImage(stash, 0, 0, W, tall, x, y, w, h);
      if (p < 0.98) { ctx.strokeStyle = css(COLOURS.cream); ctx.lineWidth = 10; ctx.lineJoin = 'round'; ctx.strokeRect(x, y, w, h); }
      return;
    }
    ctx.globalAlpha = p;
    ctx.drawImage(stash, 0, 0);
    ctx.globalAlpha = 1;
    ctx.strokeStyle = css(COLOURS.red);
    ctx.lineWidth = 6;
    ctx.lineCap = 'round';
    ctx.beginPath();
    ctx.moveTo(from[0][0] + (to[0][0] - from[0][0]) * p, from[0][1] + (to[0][1] - from[0][1]) * p);
    ctx.lineTo(from[1][0] + (to[1][0] - from[1][0]) * p, from[1][1] + (to[1][1] - from[1][1]) * p);
    ctx.stroke();
  }

  // band paints the strip beside a picture of LAYOUT rows, shift rows from where this picture begins.
  function band(alpha, shift) {
    if (!BAND) return;
    ctx.globalAlpha = alpha;
    ctx.fillStyle = '#241820';
    ctx.fillRect(0, LAYOUT + shift, W, BAND);
    ctx.fillRect(0, -BAND + shift, W, BAND);
    ctx.globalAlpha = 1;
  }

  var FIGURE_POINTS = [[6, 0.17], [0, 0], [13, 0], [19, 0], [24, 0], [28, 0]]; // the joints and how far over each to look

  return {
    figure: function (i, t) {
      arrange(i, t);
      var one = scenes[i], out = [], v = new THREE.Vector3();
      one.items.forEach(function (it) {
        if (out.length || it.name !== 'figure' || !it.made || !it.g.visible) return;
        var pose = it.made.fig.at(t);
        it.body.updateWorldMatrix(true, true);
        FIGURE_POINTS.forEach(function (p) {
          v.set(pose.P[p[0]][0], pose.P[p[0]][1] + p[1], pose.P[p[0]][2]);
          it.body.localToWorld(v).project(camera);
          out.push([(v.x + 1) * W / 2, (1 - v.y) * H / 2]);
        });
      });
      return out;
    },
    covering: function (i, t) {
      arrange(i, t);
      return scenes[i].covering(t);
    },
    letters: function (i, t) {
      arrange(i, t);
      return scenes[i].letters(t).map(function (b) { return [b[0], b[1] + scenes[i].top, b[2], b[3] + scenes[i].top]; });
    },
    pieces: function (i, t) {
      arrange(i, t);
      var one = scenes[i];
      return { width: W, height: FULL, pieces: one.pieces(), captions: one.lines().filter(function (l) { return t >= l.from && t <= l.to; }).map(function (l) { return l.box; }) };
    },
    scene: function (scene, random) {
      var one = makeScene(scene, random);
      behindAny = behindAny || one.behind;
      scenes.push(one);
      return one;
    },
    prepare: function () {
      scenes.forEach(function (s, i) { if (s.built()) room(i); });
      scenes.forEach(function (s, i) { ready(i); });
      // the first picture a page draws is not quite like the ones after it: this one is thrown away
      // (the page of one scene builds only that one and the next)
      for (var first = 0; first < scenes.length; first++) if (scenes[first].built()) { this.draw(first, Math.min(1, scenes[first].duration / 2)); break; }
    },
    heights: function (i) { return scenes[i].heights(); },
    ink: function (i, t) {
      arrange(i, t);
      var out = boxes(world, []), one = scenes[i], join = one.join();
      if (join && scenes[i + 1] && t > join['in'] + (one.duration - join['in']) / 2) {
        scenes[i + 1].update(0);
        frame(scenes[i + 1]);
        look(scenes[i + 1].pose(0));
        out = boxes(scenes[i + 1].root, []);
      }
      return Looks.coverage(out, W, H);
    },
    bigs: function (i, t) {
      arrange(i, t);
      return { width: W, height: H, boxes: scenes[i].bigCards.filter(function (b) { return b.it.g.visible; }).map(onScreen).filter(Boolean) };
    },
    overlap: function (i, t) {
      arrange(i, t);
      var n = 0, taken = boxes(world, []);
      scenes[i].lines().forEach(function (l) {
        if (l.cleared || t < l.from || t > l.to - 0.15) return;
        taken.forEach(function (b) { if (b[0] < l.box[2] && b[2] > l.box[0] && b[1] < l.box[3] && b[3] > l.box[1]) n++; });
      });
      return n;
    },
    draw: function (i, t) {
      var one = scenes[i];
      arrange(i, t);
      var join = one.join();
      var p = join && scenes[i + 1] && t > join['in'] ? ease.inOut((t - join['in']) / (one.duration - join['in'])) : 0;
      // where the picture begins: under the band of a line that goes over it, sliding there as one scene goes into the next
      var y0 = Math.round(one.top + (p > 0 ? (scenes[i + 1].top - one.top) * p : 0));
      renderer.domElement.style.transform = y0 ? 'translateY(' + y0 + 'px)' : '';
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.clearRect(0, 0, W, FULL);
      ctx.setTransform(1, 0, 0, 1, 0, y0);
      var next = p > 0 ? scenes[i + 1] : null;
      // veil is how much of a line over the picture there is now, and band how much of a band beside it
      var veil = (one.veil ? 1 : 0) * (1 - p) + (next && next.veil ? p : 0);
      var mixed = next && !next.veil !== !one.veil;
      front(wordsNow);
      // going between a band and a picture that takes the whole frame, the band goes under the window that opens, not over it
      if (mixed) band(one.veil ? p : 1, one.veil ? next.top - y0 : 0);
      if (p > 0) across(i, t, p);
      else shoot();
      ctx.globalAlpha = 1 - p; // the words of the scene that leaves stay over what comes, and go with their scene
      ctx.drawImage(wordsNow, 0, 0);
      ctx.globalAlpha = 1;
      if (!mixed && !one.veil) band(1, 0);
      if (veil > 0) {
        var deep = 200;
        if (TALL) { // behind the line and nowhere else: it comes and goes round it
          var from = Math.round((one.above ? 0.08 : 0.54) * FULL), high = Math.round((one.above ? 0.34 : 0.42) * FULL);
          var round = ctx.createLinearGradient(0, from - y0, 0, from + high - y0);
          var deepness = veil * (one.shade * (1 - p) + (next && next.veil ? next.shade : one.shade) * p);
          [[0, 0], [0.25, 0.68], [0.65, 0.68], [1, 0]].forEach(function (s) { round.addColorStop(s[0], 'rgba(36,24,32,' + (s[1] * deepness).toFixed(3) + ')'); });
          ctx.fillStyle = round;
          ctx.fillRect(0, from - y0, W, high);
        } else {
          var soft = ctx.createLinearGradient(0, FULL - deep - y0, 0, FULL - y0);
          soft.addColorStop(0, 'rgba(36,24,32,0)');
          soft.addColorStop(0.55, 'rgba(36,24,32,' + (0.55 * veil).toFixed(3) + ')');
          soft.addColorStop(1, 'rgba(36,24,32,' + (0.82 * veil).toFixed(3) + ')');
          ctx.fillStyle = soft;
          ctx.fillRect(0, FULL - deep - y0, W, deep);
        }
      }
      one.small(t);
      ctx.setTransform(1, 0, 0, 1, 0, 0);
    }
  };
});
