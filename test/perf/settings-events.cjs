const { chromium } = require('playwright');
const { spawn } = require('child_process');
(async () => {
  const [bin, dataDir] = process.argv.slice(2);
  const srv = spawn(bin, ['--host', '127.0.0.1', '--port', '1335', '--data-dir', dataDir], { stdio: 'ignore' });
  const base = 'http://127.0.0.1:1335';
  for (let i = 0; i < 100; i++) { try { if ((await fetch(base)).ok) break; } catch {} await new Promise((r) => setTimeout(r, 300)); }
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
  await page.goto(base); await page.locator('[data-article-id]').first().waitFor(); await page.waitForTimeout(2500);
  let count = 0; page.on('request', (r) => { if (r.url().endsWith('/api/settings') && r.method() === 'GET') count++; });
  const t = Date.now();
  await page.evaluate(() => window.dispatchEvent(new CustomEvent('settings-updated')));
  await page.waitForLoadState('networkidle');
  console.log(`one settings-updated event -> ${count} GET /api/settings, settled in ${Date.now() - t - 500}ms`);
  await browser.close(); srv.kill();
})();
