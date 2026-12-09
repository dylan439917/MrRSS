const { chromium } = require('playwright');
const { spawn } = require('child_process');
// The server requires an access token; scripts send a fixed one.
const TOKEN = 'perf-test-token-0123456789';
const AUTH = { Authorization: `Bearer ${TOKEN}` };
const plainFetch = globalThis.fetch;
globalThis.fetch = (url, init = {}) => plainFetch(url, { ...init, headers: { ...AUTH, ...(init.headers || {}) } });
(async () => {
  const [bin, dataDir] = process.argv.slice(2);
  const srv = spawn(bin, ['--host', '127.0.0.1', '--port', '1335', '--data-dir', dataDir], { stdio: 'ignore', env: { ...process.env, MRRSS_API_TOKEN: TOKEN } });
  const base = 'http://127.0.0.1:1335';
  for (let i = 0; i < 100; i++) { try { if ((await fetch(base)).ok) break; } catch {} await new Promise((r) => setTimeout(r, 300)); }
  const browser = await chromium.launch();
  const page = await browser.newPage({ extraHTTPHeaders: AUTH, viewport: { width: 1440, height: 900 } });
  await page.goto(base); await page.locator('[data-article-id]').first().waitFor(); await page.waitForTimeout(2500);
  let count = 0; page.on('request', (r) => { if (r.url().endsWith('/api/settings') && r.method() === 'GET') count++; });
  const t = Date.now();
  await page.evaluate(() => window.dispatchEvent(new CustomEvent('settings-updated')));
  await page.waitForLoadState('networkidle');
  console.log(`one settings-updated event -> ${count} GET /api/settings, settled in ${Date.now() - t - 500}ms`);
  await browser.close(); srv.kill();
})();
