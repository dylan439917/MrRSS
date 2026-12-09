const { chromium } = require('playwright');
const { spawn } = require('child_process');
// The server requires an access token; scripts send a fixed one.
const TOKEN = 'perf-test-token-0123456789';
const AUTH = { Authorization: `Bearer ${TOKEN}` };
const plainFetch = globalThis.fetch;
globalThis.fetch = (url, init = {}) => plainFetch(url, { ...init, headers: { ...AUTH, ...(init.headers || {}) } });
(async () => {
  const [bin, dataDir, outDir] = process.argv.slice(2);
  const http = require('http');
  const img = http.createServer((q, r) => {
    const id = Number((q.url.match(/(\d+)\.svg/) || [])[1] || 1);
    const h = 150 + ((id * 7919) % 650);
    r.writeHead(200, { 'Content-Type': 'image/svg+xml', 'Cache-Control': 'max-age=3600' });
    r.end(`<svg xmlns="http://www.w3.org/2000/svg" width="400" height="${h}"><rect width="400" height="${h}" fill="hsl(${id % 360},55%,60%)"/><text x="20" y="40" font-size="28">${id} · ${h}px</text></svg>`);
  }).listen(8790, '127.0.0.1');
  const srv = spawn(bin, ['--host', '127.0.0.1', '--port', '1339', '--data-dir', dataDir], { stdio: 'ignore', env: { ...process.env, MRRSS_API_TOKEN: TOKEN } });
  const base = 'http://127.0.0.1:1339';
  for (let i = 0; i < 100; i++) { try { if ((await fetch(base)).ok) break; } catch {} await new Promise((r) => setTimeout(r, 300)); }
  const browser = await chromium.launch();
  const page = await browser.newPage({ extraHTTPHeaders: AUTH, viewport: { width: 1440, height: 900 } });
  await page.goto(base); await page.locator('[data-article-id]').first().waitFor(); await page.waitForTimeout(1500);
  await page.getByRole('radio', { name: 'Pictures' }).click(); await page.waitForTimeout(1500);
  const sc = '[data-testid="gallery-scroll"]';
  for (let i = 0; i < 20; i++) { await page.evaluate((s) => { const el = document.querySelector(s); el.scrollTop = el.scrollHeight; }, sc); await page.waitForTimeout(300); }
  const check = async (label) => {
    const r = await page.evaluate((s) => {
      const el = document.querySelector(s); const box = el.getBoundingClientRect();
      const cards = [...el.querySelectorAll('[data-gallery-article]')].map((c) => c.getBoundingClientRect());
      const visible = cards.filter((c) => c.bottom > box.top && c.top < box.bottom);
      // overlaps between cards in the same column
      let overlaps = 0;
      for (const a of cards) for (const b of cards) if (a !== b && Math.abs(a.left - b.left) < 2 && a.top < b.top && a.bottom > b.top + 1) overlaps++;
      // largest empty vertical gap inside the viewport per column
      const cols = {}; for (const c of visible) (cols[Math.round(c.left)] ??= []).push(c);
      let maxGap = 0; for (const list of Object.values(cols)) { list.sort((a, b) => a.top - b.top); for (let i = 1; i < list.length; i++) maxGap = Math.max(maxGap, list[i].top - list[i - 1].bottom); }
      return { scrollTop: Math.round(el.scrollTop), scrollHeight: el.scrollHeight, rendered: cards.length, visible: visible.length, columns: Object.keys(cols).length, overlaps, maxGapInView: Math.round(maxGap) };
    }, sc);
    console.log(label.padEnd(14), JSON.stringify(r));
    await page.screenshot({ path: `${outDir}/gallery-${label}.png` });
  };
  await check('deep');
  await page.evaluate((s) => { const el = document.querySelector(s); el.scrollTop = el.scrollHeight * 0.4; }, sc); await page.waitForTimeout(800);
  await check('middle');
  // Scroll upward in small steps: the view must not jump.
  const jumps = await page.evaluate(async (s) => {
    const el = document.querySelector(s); let worst = 0;
    for (let i = 0; i < 40; i++) { const before = el.scrollTop; el.scrollTop = before - 300; await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))); worst = Math.max(worst, Math.abs(el.scrollTop - (before - 300))); }
    return Math.round(worst);
  }, sc);
  console.log('scroll-up drift (px):', jumps);
  await check('after-up');
  await page.evaluate((s) => { document.querySelector(s).scrollTop = 0; }, sc); await page.waitForTimeout(800);
  await check('top');
  await browser.close(); srv.kill(); img.close();
})();
