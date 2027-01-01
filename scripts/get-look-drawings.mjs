#!/usr/bin/env node
// Makes internal/music/musicmotion/looks/drawings.json: the drawings the looks draw by name, from the outline set of Tabler Icons (MIT), pinned by version and
// checksum. Categories that are interface and not things, trademarks, the variants of a drawing (-off, -plus…) and the interface drawings filed among things are left out. Every path is written with
// absolute M, L, C and Z only, so that both looks can scale it without an SVG parser. Run it again and the file has the same bytes.
//
//   node scripts/get-look-drawings.mjs [package.tgz]
import { createHash } from 'node:crypto';
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gunzipSync } from 'node:zlib';

const VERSION = '3.61.0';
const URL_ = `https://registry.npmjs.org/@tabler/icons/-/icons-${VERSION}.tgz`;
const SHA256 = '8967b6880cc6779a91a66ae423bebda96ec6ce4571c6391e2384a72b3d2ed4be';
const out = join(dirname(fileURLToPath(import.meta.url)), '..', 'internal', 'music', 'musicmotion', 'looks');

const CATEGORIES = new Set(['Brand', 'Text', 'Letters', 'Numbers', 'Arrows', 'Development', 'Badges', 'Database', 'Currencies', 'Charts', 'Version control', 'Logic', 'Math', 'Extensions']);
// The Design category is the tools of a drawing program with some things among them: only the things are kept.
const DESIGN_THINGS = new Set(('barrel barrier-block binoculars blade bolt bomb boom box briefcase briefcase-2 brush brush-paint bucket bulb candle cards chair-director chisel christmas-ball coffin ' +
  'confetti cookie-man crown droplet frame grain guitar-pick hammer key ladle lamp lamp-2 laurel-wreath magnet mickey moustache needle needle-thread paint palette pencil ruler scissors ' +
  'shovel sparkle sparkles-2 sticker sticker-smile tools transform trident wheel yarn mask').split(' '));
// What is interface wherever else it is filed.
const INTERFACE = /^(adjustments|alert|app-window|window-m|exclamation|help|info|layout|loader|pointer|progress|scan|sort|square-f|stack-|toggle|tab|text-|time-duration|viewport|view-360|input-|menu|logout|select|grid-|list-|dots|checks?|checkbox|filter|settings|password|hours|user-|users-|music-discount|premium|free-rights|creative-commons|no-|zoom|transfer|x|xd)(-|$)|-(inactive|bitcoin|discount|spark|ai)$/;
const VARIANT = /-(off|plus|minus|x|cog|check|bolt|cancel|code|dollar|down|up|edit|exclamation|pause|pin|question|search|share)$/;

async function packageBytes() {
  const bytes = process.argv[2] ? readFileSync(process.argv[2]) : Buffer.from(await (await fetch(URL_)).arrayBuffer());
  const sum = createHash('sha256').update(bytes).digest('hex');
  if (sum !== SHA256) throw new Error(`the package is not the pinned one: ${sum}`);
  return bytes;
}

// files reads the entries of a tar: enough for an npm package.
function files(tgz) {
  const tar = gunzipSync(tgz), found = new Map();
  for (let at = 0; at + 512 <= tar.length;) {
    const name = tar.toString('utf8', at, at + 100).replace(/\0.*$/, '');
    if (!name) break;
    const size = parseInt(tar.toString('utf8', at + 124, at + 136).replace(/\0.*$/, '').trim() || '0', 8);
    found.set(name, tar.subarray(at + 512, at + 512 + size));
    at += 512 + Math.ceil(size / 512) * 512;
  }
  return found;
}

const n = (v) => String(Math.round(v * 100) / 100);

// arc gives the cubic curves of an elliptic arc (the endpoint form of SVG).
function arc(x1, y1, rx, ry, turn, large, sweep, x2, y2) {
  if (!rx || !ry || (x1 === x2 && y1 === y2)) return [[x1, y1, x2, y2, x2, y2]];
  const phi = (turn * Math.PI) / 180, cos = Math.cos(phi), sin = Math.sin(phi);
  const dx = (x1 - x2) / 2, dy = (y1 - y2) / 2, xp = cos * dx + sin * dy, yp = -sin * dx + cos * dy;
  rx = Math.abs(rx);
  ry = Math.abs(ry);
  const over = (xp * xp) / (rx * rx) + (yp * yp) / (ry * ry);
  if (over > 1) {
    rx *= Math.sqrt(over);
    ry *= Math.sqrt(over);
  }
  const top = rx * rx * ry * ry - rx * rx * yp * yp - ry * ry * xp * xp;
  const k = (large === sweep ? -1 : 1) * Math.sqrt(Math.max(0, top) / (rx * rx * yp * yp + ry * ry * xp * xp));
  const cxp = (k * rx * yp) / ry, cyp = (-k * ry * xp) / rx;
  const cx = cos * cxp - sin * cyp + (x1 + x2) / 2, cy = sin * cxp + cos * cyp + (y1 + y2) / 2;
  const angle = (ux, uy, vx, vy) => Math.atan2(ux * vy - uy * vx, ux * vx + uy * vy);
  const from = angle(1, 0, (xp - cxp) / rx, (yp - cyp) / ry);
  let by = angle((xp - cxp) / rx, (yp - cyp) / ry, (-xp - cxp) / rx, (-yp - cyp) / ry);
  if (!sweep && by > 0) by -= 2 * Math.PI;
  if (sweep && by < 0) by += 2 * Math.PI;
  const parts = Math.max(1, Math.ceil(Math.abs(by) / (Math.PI / 2) - 1e-6)), step = by / parts, h = (4 / 3) * Math.tan(step / 4);
  const point = (a) => [cx + rx * Math.cos(a) * cos - ry * Math.sin(a) * sin, cy + rx * Math.cos(a) * sin + ry * Math.sin(a) * cos];
  const slope = (a) => [-rx * Math.sin(a) * cos - ry * Math.cos(a) * sin, -rx * Math.sin(a) * sin + ry * Math.cos(a) * cos];
  const curves = [];
  for (let i = 0; i < parts; i++) {
    const a = from + i * step, b = a + step, p = point(a), q = i === parts - 1 ? [x2, y2] : point(b), d = slope(a), e = slope(b);
    curves.push([p[0] + h * d[0], p[1] + h * d[1], q[0] - h * e[0], q[1] - h * e[1], q[0], q[1]]);
  }
  return curves;
}

// absolute rewrites the data of a path with M, L, C and Z.
function absolute(d) {
  const tokens = d.match(/[a-zA-Z]|[-+]?(?:\d*\.\d+|\d+\.?)(?:[eE][-+]?\d+)?/g) || [];
  let i = 0, command = '', x = 0, y = 0, startX = 0, startY = 0, control = null, out = '';
  const next = () => Number(tokens[i++]);
  // the two flags of an arc may be written with nothing between them and what follows
  const flag = () => {
    const t = tokens[i];
    if (t.length > 1 && (t[0] === '0' || t[0] === '1') && t[1] !== '.') {
      tokens[i] = t.slice(1);
      return Number(t[0]);
    }
    i++;
    return Number(t);
  };
  const curve = (c) => {
    out += 'C' + c.map(n).join(' ');
    x = c[4];
    y = c[5];
  };
  while (i < tokens.length) {
    if (/[a-zA-Z]/.test(tokens[i])) command = tokens[i++];
    const rel = command === command.toLowerCase(), bx = rel ? x : 0, by = rel ? y : 0, op = command.toUpperCase();
    let kept = null;
    if (op === 'M' || op === 'L') {
      x = bx + next();
      y = by + next();
      out += op + n(x) + ' ' + n(y);
      if (op === 'M') {
        startX = x;
        startY = y;
        command = rel ? 'l' : 'L';
      }
    } else if (op === 'H' || op === 'V') {
      if (op === 'H') x = bx + next();
      else y = by + next();
      out += 'L' + n(x) + ' ' + n(y);
    } else if (op === 'C' || op === 'S') {
      const one = op === 'C' ? [bx + next(), by + next()] : control && control.of === 'C' ? [2 * x - control.x, 2 * y - control.y] : [x, y];
      const two = [bx + next(), by + next()], end = [bx + next(), by + next()];
      curve([...one, ...two, ...end]);
      kept = { of: 'C', x: two[0], y: two[1] };
    } else if (op === 'Q' || op === 'T') {
      const q = op === 'Q' ? [bx + next(), by + next()] : control && control.of === 'Q' ? [2 * x - control.x, 2 * y - control.y] : [x, y];
      const end = [bx + next(), by + next()];
      curve([x + (2 / 3) * (q[0] - x), y + (2 / 3) * (q[1] - y), end[0] + (2 / 3) * (q[0] - end[0]), end[1] + (2 / 3) * (q[1] - end[1]), ...end]);
      kept = { of: 'Q', x: q[0], y: q[1] };
    } else if (op === 'A') {
      const rx = next(), ry = next(), turn = next(), large = flag(), sweep = flag(), ex = bx + next(), ey = by + next();
      arc(x, y, rx, ry, turn, large, sweep, ex, ey).forEach(curve);
    } else if (op === 'Z') {
      out += 'Z';
      x = startX;
      y = startY;
    } else throw new Error(`a path command this script does not know: ${command}`);
    control = kept;
  }
  return out;
}

const tar = files(await packageBytes());
const meta = JSON.parse(tar.get('package/icons.json'));
const nodes = JSON.parse(tar.get('package/tabler-nodes-outline.json'));
const lines = [];
for (const name of Object.keys(meta).sort()) {
  const icon = meta[name];
  if (CATEGORIES.has(icon.category) || (icon.category === 'Design' && !DESIGN_THINGS.has(name)) || INTERFACE.test(name) || VARIANT.test(name) || !nodes[name]) continue;
  const paths = nodes[name].map(([tag, attrs]) => {
    if (tag !== 'path') throw new Error(`${name}: a <${tag}>, not a path`);
    return absolute(attrs.d);
  }).filter((d) => d !== 'M0 0L24 0L24 24L0 24Z');
  const tags = icon.tags.map(String).map((t) => t.toLowerCase());
  lines.push(`${JSON.stringify(name)}:{"t":${JSON.stringify(tags)},"p":${JSON.stringify(paths)}}`);
}
writeFileSync(join(out, 'drawings.json'), `{"set":"Tabler Icons ${VERSION}, outline","drawings":{\n${lines.join(',\n')}\n}}\n`);
writeFileSync(join(out, 'drawings.LICENSE.txt'), tar.get('package/LICENSE'));
console.log(`${lines.length} drawings`);
