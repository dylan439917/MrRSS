// Visual regression capture for the MrRSS UI.
//
// Starts an offline fixture feed server and a server-mode MrRSS binary with a
// throw-away data directory, subscribes to the fixtures, then captures a fixed
// set of screenshots. Never touches a real MrRSS data directory.
//
// Usage:
//   node test/visual/shoot.mjs --server <path/to/mrrss-server> --out <dir> [--port 1299]
//
// Requires Playwright (the pre-installed one, or `npm i -g playwright`).
import { spawn } from 'node:child_process';
import { createServer } from 'node:http';
import { mkdtempSync, mkdirSync, readFileSync, rmSync, existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, extname, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';

const args = Object.fromEntries(
  process.argv
    .slice(2)
    .reduce((acc, v, i, a) => (v.startsWith('--') ? [...acc, [v.slice(2), a[i + 1]]] : acc), [])
);
const serverBin = args.server;
const outDir = args.out;
const port = Number(args.port || 1299);
const fixturePort = Number(args['fixture-port'] || 8765);
if (!serverBin || !outDir) {
  console.error('usage: node shoot.mjs --server <mrrss-server> --out <dir> [--port 1299]');
  process.exit(2);
}

const here = dirname(fileURLToPath(import.meta.url));
const require = createRequire(import.meta.url);
let chromium;
try {
  ({ chromium } = require('playwright'));
} catch {
  ({ chromium } = await import('playwright'));
}

const work = mkdtempSync(join(tmpdir(), 'mrrss-visual-'));
const fixtures = join(work, 'fixtures');
const dataDir = join(work, 'data');
mkdirSync(dataDir);
mkdirSync(outDir, { recursive: true });

const fixtureBase = `http://127.0.0.1:${fixturePort}`;
await new Promise((resolve, reject) => {
  const p = spawn(process.execPath, [join(here, 'fixtures.mjs'), fixtures, fixtureBase], {
    stdio: 'inherit',
  });
  p.on('exit', (c) => (c === 0 ? resolve() : reject(new Error('fixture generation failed'))));
});

const types = { '.xml': 'application/rss+xml', '.svg': 'image/svg+xml', '.wav': 'audio/wav' };
const fixtureServer = createServer((req, res) => {
  const file = join(fixtures, decodeURIComponent(new URL(req.url, fixtureBase).pathname));
  if (!file.startsWith(fixtures) || !existsSync(file)) {
    res.writeHead(404).end();
    return;
  }
  res.writeHead(200, { 'Content-Type': types[extname(file)] || 'application/octet-stream' });
  res.end(readFileSync(file));
}).listen(fixturePort, '127.0.0.1');

// The server requires an access token; a fixed one keeps runs reproducible.
// Builds from before the token was introduced ignore it.
const token = 'visual-test-token-0123456789';
const authorization = { Authorization: `Bearer ${token}` };
const app = spawn(
  serverBin,
  ['--host', '127.0.0.1', '--port', String(port), '--data-dir', dataDir],
  {
    stdio: ['ignore', 'ignore', 'inherit'],
    env: { ...process.env, MRRSS_API_TOKEN: token },
  }
);
const base = `http://127.0.0.1:${port}`;
const plainFetch = globalThis.fetch;
globalThis.fetch = (url, init = {}) =>
  plainFetch(url, { ...init, headers: { ...authorization, ...(init.headers || {}) } });

const cleanup = () => {
  app.kill();
  fixtureServer.close();
  rmSync(work, { recursive: true, force: true });
};
process.on('SIGINT', () => {
  cleanup();
  process.exit(130);
});

async function waitFor(fn, label, timeout = 30000) {
  const start = Date.now();
  for (;;) {
    try {
      if (await fn()) return;
    } catch {
      /* retry */
    }
    if (Date.now() - start > timeout) throw new Error(`timeout waiting for ${label}`);
    await new Promise((r) => setTimeout(r, 300));
  }
}

// [screenshot name, feed title, fixture path]
const feeds = [
  ['articles', 'Fixture Blog', 'articles.xml'],
  ['social', 'Fixture Social', 'twitter/user/sample_user.xml'],
  ['pictures', 'Fixture Pictures', 'pictures.xml'],
  ['videos', 'Fixture Videos', 'feeds/videos.xml'],
  ['podcast', 'Fixture Podcast', 'shows/feed.xml'],
];

try {
  await waitFor(async () => (await fetch(base + '/')).ok, 'mrrss server');
  // No update check: it needs the network and shows a toast that varies between runs.
  await fetch(base + '/api/settings', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ update_check_enabled: 'false' }),
  });
  for (const [name, , path] of feeds) {
    await fetch(base + '/api/feeds/add', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        url: `${fixtureBase}/${path}`,
        category: name,
        is_image_mode: name === 'pictures',
      }),
    });
  }
  await waitFor(async () => {
    const list = await (await fetch(base + '/api/feeds')).json();
    return Array.isArray(list) && list.length === feeds.length;
  }, 'feeds');
  // Give the background fetch a moment to store articles.
  await new Promise((r) => setTimeout(r, 3000));

  const browser = await chromium.launch();
  const shots = [];
  for (const scheme of ['light', 'dark']) {
    const page = await browser.newPage({
      extraHTTPHeaders: authorization,
      viewport: { width: 1440, height: 900 },
      deviceScaleFactor: 2,
      colorScheme: scheme,
    });
    const errors = [];
    page.on('pageerror', (e) => errors.push(e.message));
    // Freeze animations and the caret so screenshots are comparable.
    await page.addInitScript(() => {
      document.addEventListener('DOMContentLoaded', () => {
        const s = document.createElement('style');
        s.textContent =
          '*,*::before,*::after{transition:none!important;animation:none!important;caret-color:transparent!important}';
        document.head.appendChild(s);
      });
    });
    await page.goto(base + '/', { waitUntil: 'networkidle' });
    await page.waitForTimeout(1500);
    const shot = async (name) => {
      // Park the pointer off the content so no row shows a hover state.
      await page.mouse.move(1, 1);
      await page.waitForTimeout(100);
      const file = `${scheme}-${name}.png`;
      await page.screenshot({ path: join(outDir, file) });
      shots.push(file);
    };
    await shot('00-home');
    for (const [name, title] of feeds) {
      const link = page.getByText(title, { exact: true }).first();
      if (!(await link.count())) continue;
      await link.click();
      await page.waitForTimeout(1200);
      await shot(`${name}-list`);
      const first = page.locator('[data-article-id]').first();
      if (await first.count()) {
        await first.click();
        await page.waitForTimeout(1500);
        await shot(`${name}-detail`);
        if (name === 'articles') {
          // Body typography: code block, wide table, quote.
          await page.locator('[data-article-content] pre').first().scrollIntoViewIfNeeded();
          await page.waitForTimeout(500);
          await shot('articles-detail-body');
          await page.locator('[data-article-content] table').first().scrollIntoViewIfNeeded();
          await page.waitForTimeout(500);
          await shot('articles-detail-table');
        }
        await page.keyboard.press('Escape');
      }
    }
    // Views and sidebar states. Keys are the default shortcuts; on builds
    // without views they leave the screen unchanged.
    const press = async (key, wait = 900) => {
      await page.keyboard.press(key);
      await page.waitForTimeout(wait);
    };
    await press('1');
    await press(']', 300);
    await press(']');
    await shot('view-social');
    // Timeline images open in the image viewer.
    const postImage = page.locator('.social-post__image-button').first();
    if (await postImage.count()) {
      await postImage.click();
      await page.waitForTimeout(700);
      await shot('social-image-viewer');
      await press('Escape', 500);
    }
    await press(']');
    await shot('view-pictures');
    await press(']');
    await shot('view-videos');
    // A video opens in the article modal with the existing player.
    const videoCard = page.locator('.video-card').first();
    if (await videoCard.count()) {
      await videoCard.click();
      await page.waitForTimeout(1500);
      await shot('video-modal');
      await press('Escape', 600);
    }
    await press(']');
    await shot('view-audio');
    // Playing an episode opens the mini player, which stays across views.
    const playButton = page.locator('.episode__play').first();
    if (await playButton.count()) {
      await playButton.click();
      await page.waitForTimeout(1200);
      await page
        .locator('.mini-player')
        .first()
        .waitFor({ timeout: 3000 })
        .catch(() => {});
      // The one-second sample ends on its own, so the clock is the same every run.
      await page.waitForTimeout(2000);
      await shot('audio-mini-player');
      await press('[', 600);
      await shot('mini-player-other-view');
      await page.evaluate(() => document.querySelector('.mini-player__close')?.click());
      await page.waitForTimeout(400);
    } else {
      await press('[', 300);
    }
    await press('[', 300);
    await press('[', 300);
    await press('[', 300);
    await press('[');
    await press('b');
    await shot('sidebar-collapsed');
    await press('b');
    // Feed context menu and the view dialog, where available.
    await page.getByText('Fixture Blog', { exact: true }).first().click({ button: 'right' });
    await page.waitForTimeout(500);
    await shot('feed-context-menu');
    const showAs = page.getByRole('menuitem', { name: 'Show in view…' });
    if (await showAs.count()) {
      await showAs.click();
      await page.waitForTimeout(700);
      await shot('feed-view-dialog');
    }
    await press('Escape', 500);
    // Command palette: empty, then with a query (Ctrl+K on Linux).
    await page.keyboard.press('Control+k');
    await page.waitForTimeout(500);
    if (await page.locator('[role="combobox"]').count()) {
      await shot('command-palette');
      await page.keyboard.type('fixture');
      await page.waitForTimeout(400);
      await shot('command-palette-query');
      await press('Escape', 400);
    }
    // Add-feed dialog with an X profile link pasted in.
    await press('a', 800);
    const urlField = page.locator('input[inputmode="url"]').first();
    if (await urlField.count()) {
      await urlField.fill('https://x.com/sample_user');
      await urlField.press('Tab');
      await page.waitForTimeout(500);
      await shot('add-feed-x-link');
    }
    await press('Escape', 600);
    // Batch selection toolbar: Ctrl-click two rows.
    await page.getByText('Fixture Blog', { exact: true }).first().click();
    await page.waitForTimeout(1200);
    const rows = page.locator('[data-article-id]');
    if ((await rows.count()) > 1) {
      await rows.nth(0).click({ modifiers: ['Control'] });
      await rows.nth(1).click({ modifiers: ['Control'] });
      await page.waitForTimeout(400);
      if (await page.locator('[data-testid="batch-actions"]').count()) {
        await shot('batch-selection');
        await page.locator('[data-testid="batch-actions"] + button').click();
        await page.waitForTimeout(400);
      }
    }
    // Empty state: no favorites yet, through the command palette.
    const runCommand = async (text) => {
      await page.keyboard.press('Control+k');
      await page.waitForTimeout(400);
      if (!(await page.locator('[role="combobox"]').count())) return false;
      await page.keyboard.type(text);
      await page.waitForTimeout(300);
      await press('Enter', 1200);
      return true;
    };
    if (await runCommand('favorites')) {
      await shot('empty-favorites');
      await runCommand('all articles');
    }
    // First load: a skeleton while articles are on their way, then the
    // error panel when the request fails.
    const held = [];
    const articleRequests = /\/api\/articles\?/;
    await page.route(articleRequests, (route) => {
      held.push(route);
    });
    await page.reload({ waitUntil: 'domcontentloaded' });
    await page.waitForTimeout(2000);
    await shot('loading-skeleton');
    await Promise.all(held.splice(0).map((route) => route.abort()));
    await page.waitForTimeout(800);
    await shot('load-error');
    await page.unroute(articleRequests);
    const retry = page.getByRole('button', { name: 'Retry' });
    if (await retry.count()) await retry.first().click();
    await page.waitForTimeout(1500);
    await page.keyboard.press(',');
    await page.waitForTimeout(800);
    await shot('settings');
    await page.keyboard.press('Escape');
    await page.setViewportSize({ width: 820, height: 900 });
    await page.waitForTimeout(800);
    await shot('narrow-820');
    // AI experience. Runs last: it turns summaries on, which changes article pages.
    await page.setViewportSize({ width: 1440, height: 900 });
    await fetch(base + '/api/settings', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ summary_enabled: 'true', summary_provider: 'local' }),
    });
    await page.reload({ waitUntil: 'networkidle' });
    await page.waitForTimeout(1200);
    await page.getByText('Fixture Blog', { exact: true }).first().click();
    await page.waitForTimeout(1200);
    await page.locator('[data-article-id]').nth(2).click();
    await page.waitForTimeout(2500);
    await shot('summary-source');
    await page.keyboard.press('Control+k');
    await page.waitForTimeout(400);
    if (await page.locator('[role="combobox"]').count()) {
      await page.keyboard.type('report');
      await page.waitForTimeout(300);
      await page.keyboard.press('Enter');
      await page.waitForTimeout(1500);
      await shot('reading-report');
      await page.keyboard.press('Escape');
    }
    if (errors.length) console.warn(`[${scheme}] page errors:`, errors);
    await page.close();
  }
  await browser.close();
  console.log(`${shots.length} screenshots written to ${outDir}`);
} finally {
  cleanup();
}
