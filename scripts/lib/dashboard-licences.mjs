// The licence file of a built dashboard: what Angular extracts from the packages it bundles (dist/<app>/3rdpartylicenses.txt, which is left beside the
// site and not inside it), completed with what it leaves out. It FAILS when a package or a font of the site is left without a licence text.
//
//   node dashboard-licences.mjs <checkout> <built site> <angular 3rdpartylicenses.txt>     writes <built site>/3rdpartylicenses.txt
import { existsSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const [checkout, site, angular] = process.argv.slice(2);
const fail = (why) => {
  console.error(`dashboard-licences: ${why}`);
  process.exit(1);
};
if (!checkout || !site || !angular) fail('usage: dashboard-licences.mjs <checkout> <built site> <angular 3rdpartylicenses.txt>');
if (!existsSync(angular)) fail(`${angular} is not there: the build did not extract the licences (extractLicenses)`);

const RULE = '-'.repeat(80);
const MIT = (holder) => `The MIT License

Copyright (c) ${holder}

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
`;

const text = readFileSync(angular, 'utf8');
const names = [...text.matchAll(/^Package: (.+)$/gm)].map((m) => m[1].trim());
if (names.length === 0) fail(`${angular} names no package`);

let extra = '';
const blocks = text.split(/^-{20,}$/m);
for (const block of blocks) {
  const name = /^Package: (.+)$/m.exec(block)?.[1].trim();
  if (!name) continue;
  const dir = join(checkout, 'node_modules', name);
  if (!existsSync(join(dir, 'package.json'))) fail(`${name} is bundled and is not in node_modules`);
  const pkg = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'));
  // what is left of the block without its two header lines is the licence text Angular found
  const body = block.replace(/^Package: .*$/m, '').replace(/^License: .*$/m, '').trim();
  if (body.length < 80) {
    if (pkg.license !== 'MIT') fail(`${name} (${pkg.license}) comes with no licence text and there is none to add for it`);
    // the holder is who the package names; one that names nobody is credited to its authors at its own address, never to a made-up name
    const home = typeof pkg.repository === 'string' ? pkg.repository : (pkg.repository?.url ?? pkg.homepage);
    const named = typeof pkg.author === 'string' ? pkg.author : (pkg.author?.name ?? pkg.contributors?.[0]?.name);
    const holder = named ?? (home ? `the authors of ${name} (${home.replace(/^git\+/, '').replace(/\.git$/, '')})` : '');
    if (!holder) fail(`${name} comes with no licence text and names neither an author nor an address`);
    extra += `${RULE}\nPackage: ${name}\nLicense: "MIT" (the package carries no licence file: the text of its declared licence)\n\n${MIT(holder)}\n`;
  }
  for (const file of readdirSync(dir)) {
    if (/^(notice|third-?party-?notices)/i.test(file)) extra += `${RULE}\n${name}: ${file}\n\n${readFileSync(join(dir, file), 'utf8')}\n`;
  }
}

// every font of the site comes from a package named above (or is one declared here)
const media = join(site, 'media');
const families = names.filter((n) => n.startsWith('@fontsource')).map((n) => n.split('/')[1]);
for (const file of existsSync(media) ? readdirSync(media) : []) {
  if (!/\.(woff2?|ttf|otf|eot)$/i.test(file)) continue;
  if (/^codicon-/i.test(file)) {
    if (!names.includes('monaco-editor')) fail(`${file} is in the site and monaco-editor is not named`);
    continue;
  }
  if (!families.some((f) => file.startsWith(`${f}-`))) fail(`the font ${file} has no licence in the site`);
}
if (existsSync(media) && readdirSync(media).some((f) => /^codicon-/i.test(f))) {
  extra += `${RULE}\nCodicons (the icon font of monaco-editor)\nLicense: "CC-BY-4.0"\n\nCopyright (c) Microsoft Corporation. https://github.com/microsoft/vscode-codicons\nhttps://creativecommons.org/licenses/by/4.0/legalcode\n\n`;
}

writeFileSync(join(site, '3rdpartylicenses.txt'), text.trimEnd() + '\n' + extra);
console.log(`dashboard-licences: ${names.length} packages in ${join(site, '3rdpartylicenses.txt')}`);
