const { chromium } = require('playwright');
const { spawn } = require('child_process');
// The server requires an access token; scripts send a fixed one.
const TOKEN = 'perf-test-token-0123456789';
const AUTH = { Authorization: `Bearer ${TOKEN}` };
const plainFetch = globalThis.fetch;
globalThis.fetch = (url, init = {}) => plainFetch(url, { ...init, headers: { ...AUTH, ...(init.headers || {}) } });
(async () => {
  const [bin, dataDir] = process.argv.slice(2);
  const srv = spawn(bin, ['--host', '127.0.0.1', '--port', '1333', '--data-dir', dataDir], { stdio: 'ignore', env: { ...process.env, MRRSS_API_TOKEN: TOKEN } });
  const base = 'http://127.0.0.1:1333';
  for (let i = 0; i < 100; i++) { try { if ((await fetch(base)).ok) break; } catch {} await new Promise((r) => setTimeout(r, 300)); }
  const browser = await chromium.launch();
  const page = await browser.newPage({ extraHTTPHeaders: AUTH, viewport: { width: 1440, height: 900 } });
  const cdp = await page.context().newCDPSession(page); await cdp.send('Performance.enable');
  await page.addInitScript(() => {
    window.__long = [];
    new PerformanceObserver((l) => window.__long.push(...l.getEntries().map((e) => Math.round(e.duration)))).observe({ type: 'longtask', buffered: true });
  });
  const errors = []; page.on('pageerror', (e) => errors.push(e.message));
  await page.goto(base); await page.locator('[data-article-id]').first().waitFor(); await page.waitForTimeout(2500);
  const take = () => page.evaluate(() => { const l = window.__long; window.__long = []; return { count: l.length, total: l.reduce((a, b) => a + b, 0), max: Math.max(0, ...l) }; });
  const heap = async () => { await cdp.send('HeapProfiler.collectGarbage'); const m = Object.fromEntries((await cdp.send('Performance.getMetrics')).metrics.map((x) => [x.name, x.value])); return `${(m.JSHeapUsedSize / 1048576).toFixed(1)}MB ${m.Nodes} nodes`; };
  const report = {};
  report.startup = await take();
  report.startupHeap = await heap();
  for (const v of ['Social', 'Videos', 'Audio', 'Pictures', 'All']) {
    await page.getByRole('radio', { name: v }).click(); await page.waitForTimeout(1500);
    report[`view ${v}`] = await take();
  }
  await page.locator('[data-feed-id]').nth(3).click(); await page.waitForTimeout(1000);
  report.feedClick = await take();
  await page.getByRole('radio', { name: 'All' }).click(); await page.waitForTimeout(1000); await take();
  // Collapse/expand a category
  // Sidebar search typing
  const search = page.getByPlaceholder(/Search feeds/i);
  await search.click();
  await search.pressSequentially('feed 01', { delay: 30 }); await page.waitForTimeout(800);
  report.sidebarSearch = await take();
  await search.fill(''); await page.waitForTimeout(800); await take();
  // Gallery deep scroll
  await page.getByRole('radio', { name: 'Pictures' }).click(); await page.waitForTimeout(1500); await take();
  for (let i = 0; i < 25; i++) {
    await page.evaluate(() => { const el = [...document.querySelectorAll('*')].find((e) => e.scrollHeight > e.clientHeight + 50 && getComputedStyle(e).overflowY.match(/auto|scroll/) && e.querySelector('[data-gallery-article]')); if (el) el.scrollTop = el.scrollHeight; });
    await page.waitForTimeout(400);
  }
  report.galleryScroll = await take();
  report.galleryCards = await page.locator('[data-gallery-article]').count();
  report.galleryHeap = await heap();
  // Article list deep scroll in All view
  await page.getByRole('radio', { name: 'All' }).click(); await page.waitForTimeout(1500); await take();
  for (let i = 0; i < 30; i++) { await page.evaluate(() => { const el = document.querySelector('.article-list-scroll'); el.scrollTop = el.scrollHeight; }); await page.waitForTimeout(300); }
  report.listScroll = await take();
  report.loadedArticles = await page.evaluate(() => window.__pinia?.state?.value?.app?.articles?.length ?? 'n/a');
  report.listRows = await page.locator('[data-article-id]').count();
  report.listHeap = await heap();
  // Mark all read in a big view (All) is destructive; skip. Open palette and search
  report.errors = errors;
  for (const [k, v] of Object.entries(report)) console.log(k.padEnd(16), typeof v === 'object' ? JSON.stringify(v) : v);
  await browser.close(); srv.kill();
})();
