// Usage: node bench.cjs <server-binary> <data-dir> <label>
const { chromium } = require('playwright');
const { spawn } = require('child_process');
// The server requires an access token; scripts send a fixed one.
const TOKEN = 'perf-test-token-0123456789';
const AUTH = { Authorization: `Bearer ${TOKEN}` };
const plainFetch = globalThis.fetch;
globalThis.fetch = (url, init = {}) => plainFetch(url, { ...init, headers: { ...AUTH, ...(init.headers || {}) } });
(async () => {
  const [bin, dataDir, label] = process.argv.slice(2);
  const port = 1330;
  const srv = spawn(bin, ['--host', '127.0.0.1', '--port', String(port), '--data-dir', dataDir], { stdio: 'ignore', env: { ...process.env, MRRSS_API_TOKEN: TOKEN } });
  const base = `http://127.0.0.1:${port}`;
  for (let i = 0; i < 100; i++) { try { if ((await fetch(base)).ok) break; } catch {} await new Promise((r) => setTimeout(r, 300)); }
  const out = { label };
  const browser = await chromium.launch();
  const page = await browser.newPage({ extraHTTPHeaders: AUTH, viewport: { width: 1440, height: 900 } });
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Performance.enable');
  const errors = []; page.on('pageerror', (e) => errors.push(e.message));
  const reqs = new Map(); const timings = [];
  page.on('request', (r) => { if (r.url().includes('/api/')) reqs.set(r, Date.now()); });
  page.on('requestfinished', async (r) => {
    if (!reqs.has(r)) return;
    const size = (await r.sizes().catch(() => ({ responseBodySize: 0 }))).responseBodySize;
    timings.push({ url: r.url().replace(base, '').slice(0, 70), ms: Date.now() - reqs.get(r), kb: Math.round(size / 1024) });
  });
  const t0 = Date.now();
  await page.goto(base);
  await page.locator('[data-article-id]').first().waitFor({ timeout: 60000 });
  out.firstArticlesMs = Date.now() - t0;
  await page.waitForLoadState('networkidle');
  out.idleMs = Date.now() - t0;
  const slow = [...timings].sort((a, b) => b.ms - a.ms).slice(0, 8);
  out.slowestRequests = slow;
  out.startupRequests = timings.length;
  const heap = async () => {
    await cdp.send('HeapProfiler.collectGarbage');
    const { metrics } = await cdp.send('Performance.getMetrics');
    const m = Object.fromEntries(metrics.map((x) => [x.name, x.value]));
    return { heapMB: +(m.JSHeapUsedSize / 1048576).toFixed(1), nodes: m.Nodes };
  };
  out.afterStartup = await heap();
  // Sidebar: how many feed rows are rendered
  out.sidebarFeedRows = await page.locator('[data-feed-id]').count();
  // View switching
  const viewTimes = {};
  for (const [name, label_] of [['social', 'Social'], ['videos', 'Videos'], ['audio', 'Audio'], ['pictures', 'Pictures'], ['all', 'All']]) {
    const t = Date.now();
    await page.getByRole('radio', { name: label_ }).click();
    await page.waitForLoadState('networkidle');
    await page.waitForTimeout(100);
    viewTimes[name] = Date.now() - t;
  }
  out.viewSwitchMs = viewTimes;
  out.afterViews = await heap();
  // Scroll the list: load more pages
  const t = Date.now();
  for (let i = 0; i < 10; i++) {
    await page.evaluate(() => { const el = document.querySelector('.article-list-scroll'); el.scrollTop = el.scrollHeight; });
    await page.waitForLoadState('networkidle');
    await page.waitForTimeout(150);
  }
  out.scroll10PagesMs = Date.now() - t;
  out.rowsAfterScroll = await page.locator('[data-article-id]').count();
  out.afterScroll = await heap();
  // Command palette typing latency
  await page.keyboard.press('Control+k');
  await page.locator('[role="combobox"]').waitFor();
  const typing = await page.evaluate(async () => {
    const input = document.querySelector('[role="combobox"]');
    const times = [];
    for (const text of ['b', 'bl', 'blo', 'blog', 'blog f', 'blog fe', 'blog fee', 'blog feed']) {
      const s = performance.now();
      input.value = text; input.dispatchEvent(new Event('input'));
      await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
      times.push(Math.round(performance.now() - s));
    }
    return times;
  });
  out.paletteKeystrokeMs = typing;
  await page.keyboard.press('Escape');
  // Mark one feed's unread as read via the sidebar? Instead time a feed click.
  const tf = Date.now();
  await page.locator('[data-feed-id]').nth(5).click();
  await page.waitForLoadState('networkidle');
  out.openFeedMs = Date.now() - tf;
  // Window resize
  const tr = Date.now();
  for (const w of [820, 1200, 1920, 1440]) { await page.setViewportSize({ width: w, height: 900 }); await page.waitForTimeout(150); }
  out.resizeCycleMs = Date.now() - tr;
  out.final = await heap();
  out.pageErrors = errors;
  console.log(JSON.stringify(out, null, 1));
  await browser.close(); srv.kill();
})().catch((e) => { console.error(e); process.exit(1); });
