const { chromium } = require('playwright');
const { spawn } = require('child_process');
// The server requires an access token; scripts send a fixed one.
const TOKEN = 'perf-test-token-0123456789';
const AUTH = { Authorization: `Bearer ${TOKEN}` };
const plainFetch = globalThis.fetch;
globalThis.fetch = (url, init = {}) => plainFetch(url, { ...init, headers: { ...AUTH, ...(init.headers || {}) } });
(async () => {
  const [bin, dataDir] = process.argv.slice(2);
  const srv = spawn(bin, ['--host', '127.0.0.1', '--port', '1337', '--data-dir', dataDir], { stdio: 'ignore', env: { ...process.env, MRRSS_API_TOKEN: TOKEN } });
  const base = 'http://127.0.0.1:1337';
  for (let i = 0; i < 100; i++) { try { if ((await fetch(base)).ok) break; } catch {} await new Promise((r) => setTimeout(r, 300)); }
  const browser = await chromium.launch();
  const page = await browser.newPage({ extraHTTPHeaders: AUTH, viewport: { width: 1440, height: 900 } });
  await page.addInitScript(() => { window.__long = []; new PerformanceObserver((l) => window.__long.push(...l.getEntries().map((e) => Math.round(e.duration)))).observe({ type: 'longtask', buffered: true }); });
  const cdp = await page.context().newCDPSession(page); await cdp.send('Performance.enable');
  await page.goto(base); await page.locator('[data-article-id]').first().waitFor(); await page.waitForTimeout(2000);
  let loaded = 0;
  page.on('response', async (r) => { if (r.url().includes('/api/articles/images')) { try { const d = await r.json(); loaded += (Array.isArray(d) ? d : d.articles || []).length; } catch {} } });
  await page.getByRole('radio', { name: 'Pictures' }).click(); await page.waitForTimeout(1500);
  await page.evaluate(() => (window.__long = []));
  let last = 0, same = 0;
  for (let i = 0; i < 200 && same < 6; i++) {
    await page.evaluate(() => { const el = [...document.querySelectorAll('*')].find((e) => e.scrollHeight > e.clientHeight + 50 && /auto|scroll/.test(getComputedStyle(e).overflowY) && e.querySelector('[data-gallery-article]')); if (el) el.scrollTop = el.scrollHeight; });
    await page.waitForTimeout(250);
    const n = loaded;
    if (n === last) same++; else same = 0;
    if (n !== last && n % 500 < 50) {
      const l = await page.evaluate(() => { const v = window.__long; window.__long = []; return v; });
      const m = Object.fromEntries((await cdp.send('Performance.getMetrics')).metrics.map((x) => [x.name, x.value]));
      console.log(`loaded ${n} (DOM cards ${await page.locator('[data-gallery-article]').count()}): nodes ${m.Nodes}, heap ${(m.JSHeapUsedSize / 1048576).toFixed(0)}MB, long tasks since last: ${l.length ? l.join('+') : 'none'}`);
    }
    last = n;
  }
  const t = await page.evaluate(async () => {
    const el = [...document.querySelectorAll('*')].find((e) => e.scrollHeight > e.clientHeight + 50 && /auto|scroll/.test(getComputedStyle(e).overflowY) && e.querySelector('[data-gallery-article]'));
    const frames = []; let prev = performance.now();
    for (let i = 0; i < 60; i++) { el.scrollTop = (el.scrollHeight * i) / 60; await new Promise((r) => requestAnimationFrame(r)); const now = performance.now(); frames.push(now - prev); prev = now; }
    frames.sort((a, b) => a - b); return { median: Math.round(frames[30]), p95: Math.round(frames[57]), max: Math.round(frames[59]) };
  });
  console.log('final loaded', last, 'DOM cards', await page.locator('[data-gallery-article]').count(), '| scroll frame times ms', JSON.stringify(t));
  const tb = Date.now(); await page.getByRole('radio', { name: 'All' }).click(); await page.locator('[data-article-id]').first().waitFor(); console.log('leave gallery ms', Date.now() - tb);
  await browser.close(); srv.kill();
})();
