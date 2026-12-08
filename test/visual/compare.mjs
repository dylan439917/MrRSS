// Compares two screenshot directories produced by shoot.mjs and writes an
// HTML report with before / after / diff images and the changed-pixel ratio.
//
// Usage: node test/visual/compare.mjs <beforeDir> <afterDir> <reportDir>
import {
  readdirSync,
  mkdirSync,
  writeFileSync,
  readFileSync,
  copyFileSync,
  existsSync,
} from 'node:fs';
import { join } from 'node:path';
import { createRequire } from 'node:module';

const [beforeDir, afterDir, reportDir] = process.argv.slice(2);
if (!beforeDir || !afterDir || !reportDir) {
  console.error('usage: node compare.mjs <beforeDir> <afterDir> <reportDir>');
  process.exit(2);
}
const require = createRequire(import.meta.url);
let chromium;
try {
  ({ chromium } = require('playwright'));
} catch {
  ({ chromium } = await import('playwright'));
}

mkdirSync(join(reportDir, 'img'), { recursive: true });
const names = [...new Set([...readdirSync(beforeDir), ...readdirSync(afterDir)])]
  .filter((n) => n.endsWith('.png'))
  .sort();

const browser = await chromium.launch();
const page = await browser.newPage();
const rows = [];
for (const name of names) {
  const b = join(beforeDir, name);
  const a = join(afterDir, name);
  if (!existsSync(b) || !existsSync(a)) {
    rows.push({ name, ratio: null, note: existsSync(b) ? 'removed' : 'new' });
    if (existsSync(a)) copyFileSync(a, join(reportDir, 'img', `after-${name}`));
    if (existsSync(b)) copyFileSync(b, join(reportDir, 'img', `before-${name}`));
    continue;
  }
  copyFileSync(b, join(reportDir, 'img', `before-${name}`));
  copyFileSync(a, join(reportDir, 'img', `after-${name}`));
  const toURL = (p) => 'data:image/png;base64,' + readFileSync(p).toString('base64');
  const result = await page.evaluate(
    async ([u1, u2]) => {
      const load = (u) =>
        new Promise((res) => {
          const i = new Image();
          i.onload = () => res(i);
          i.src = u;
        });
      const [i1, i2] = await Promise.all([load(u1), load(u2)]);
      const w = Math.max(i1.width, i2.width);
      const h = Math.max(i1.height, i2.height);
      const draw = (img) => {
        const c = document.createElement('canvas');
        c.width = w;
        c.height = h;
        const x = c.getContext('2d');
        x.drawImage(img, 0, 0);
        return x.getImageData(0, 0, w, h);
      };
      const d1 = draw(i1);
      const d2 = draw(i2);
      const out = document.createElement('canvas');
      out.width = w;
      out.height = h;
      const ox = out.getContext('2d');
      const od = ox.createImageData(w, h);
      let changed = 0;
      for (let p = 0; p < d1.data.length; p += 4) {
        const delta =
          Math.abs(d1.data[p] - d2.data[p]) +
          Math.abs(d1.data[p + 1] - d2.data[p + 1]) +
          Math.abs(d1.data[p + 2] - d2.data[p + 2]);
        const grey = (d2.data[p] + d2.data[p + 1] + d2.data[p + 2]) / 3;
        if (delta > 24) {
          changed++;
          od.data.set([255, 0, 80, 255], p);
        } else {
          od.data.set([grey, grey, grey, 70], p);
        }
      }
      ox.putImageData(od, 0, 0);
      return { ratio: changed / (w * h), diff: out.toDataURL('image/png') };
    },
    [toURL(b), toURL(a)]
  );
  writeFileSync(
    join(reportDir, 'img', `diff-${name}`),
    Buffer.from(result.diff.split(',')[1], 'base64')
  );
  rows.push({ name, ratio: result.ratio });
}
await browser.close();

const cell = (src) =>
  existsSync(join(reportDir, src)) ? `<img loading="lazy" src="${src}">` : '<em>—</em>';
const html = `<!doctype html><meta charset="utf-8"><title>MrRSS visual comparison</title>
<style>body{font:14px system-ui;margin:24px;background:#f5f5f7}h2{font-size:15px;margin:32px 0 8px}
.g{display:grid;grid-template-columns:repeat(3,1fr);gap:8px}.g img{width:100%;border:1px solid #ddd;border-radius:6px;background:#fff}
.g div>b{display:block;font-size:12px;color:#666;margin-bottom:4px}</style>
<h1>MrRSS visual comparison</h1>
<table>${rows.map((r) => `<tr><td><a href="#${r.name}">${r.name}</a></td><td>${r.ratio === null ? r.note : (r.ratio * 100).toFixed(2) + '% changed'}</td></tr>`).join('')}</table>
${rows
  .map(
    (
      r
    ) => `<h2 id="${r.name}">${r.name}</h2><div class="g"><div><b>Before</b>${cell(`img/before-${r.name}`)}</div>
<div><b>After</b>${cell(`img/after-${r.name}`)}</div><div><b>Diff</b>${cell(`img/diff-${r.name}`)}</div></div>`
  )
  .join('')}`;
writeFileSync(join(reportDir, 'index.html'), html);
for (const r of rows)
  console.log(r.name.padEnd(32), r.ratio === null ? r.note : `${(r.ratio * 100).toFixed(2)}%`);
console.log(`report: ${join(reportDir, 'index.html')}`);
