// Generates deterministic offline feeds for visual regression screenshots.
// Usage: node test/visual/fixtures.mjs <outDir> <baseURL>
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';

const [outDir, base = 'http://127.0.0.1:8765'] = process.argv.slice(2);
if (!outDir) {
  console.error('usage: node fixtures.mjs <outDir> [baseURL]');
  process.exit(2);
}

const colors = [
  '#e76f51',
  '#2a9d8f',
  '#264653',
  '#f4a261',
  '#8ab17d',
  '#6d597a',
  '#457b9d',
  '#e9c46a',
];
const sizes = [
  [800, 600],
  [600, 900],
  [800, 800],
  [900, 500],
];

mkdirSync(join(outDir, 'img'), { recursive: true });
for (let i = 0; i < 12; i++) {
  const [w, h] = sizes[i % sizes.length];
  const c = colors[i % colors.length];
  writeFileSync(
    join(outDir, 'img', `p${i}.svg`),
    `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}"><rect width="100%" height="100%" fill="${c}"/>` +
      `<circle cx="${w / 2}" cy="${h / 2}" r="${Math.min(w, h) / 4}" fill="#fff" opacity=".35"/>` +
      `<text x="24" y="${h - 30}" font-size="40" fill="#fff" font-family="sans-serif">Sample ${i}</text></svg>`
  );
}

const esc = (s) =>
  s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
// Dates are relative to "now" so relative-time labels stay identical between runs.
const now = Date.now();
// Each feed gets a distinct minute offset so cross-feed ordering is stable.
const date = (hoursAgo, feedOffset = 0) =>
  new Date(now - hoursAgo * 3600e3 - (feedOffset + 1) * 60e3).toUTCString();
const rss = (title, items, ns = '') =>
  `<?xml version="1.0"?><rss version="2.0" ${ns}><channel><title>${title}</title><link>${base}/</link>` +
  `<description>${title} fixture</description>${items.join('')}</channel></rss>`;
const img = (n) => `<img src="${base}/img/p${n % 12}.svg">`;
const lorem =
  'MrRSS fixture paragraph used for baseline screenshots. It contains enough text to wrap across several lines in the reading pane so typography, spacing and line height can be compared before and after the redesign.';

const feeds = {
  'articles.xml': rss(
    'Fixture Blog',
    Array.from({ length: 10 }, (_, k) => {
      const body =
        `<p>${lorem}</p><h2>Section</h2><p>${lorem}</p>` +
        `<pre><code class="language-go">func main() {\n  fmt.Println("hello ${k}")\n  if err := run(context.Background(), os.Args[1:], os.Stdin, os.Stdout); err != nil { log.Fatal(err) }\n}</code></pre>` +
        `<table><thead><tr>${['Feed', 'Type', 'Articles', 'Unread', 'Last update', 'Refresh', 'Status'].map((h) => `<th>${h}</th>`).join('')}</tr></thead>` +
        `<tbody>${[1, 2, 3].map((r) => `<tr><td>Source ${r}</td><td>RSS</td><td>${r * 40}</td><td>${r * 3}</td><td>2026-12-0${r}</td><td>30 min</td><td>OK</td></tr>`).join('')}</tbody></table>` +
        `<p>${img(k)}</p><blockquote>${lorem}</blockquote><p>${lorem}</p>`;
      return (
        `<item><title>Engineering note #${k}: designing a local-first reader</title><link>${base}/a/${k}</link>` +
        `<guid>a${k}</guid><author>dev@example.com (Alice Chen)</author><pubDate>${date(k * 3)}</pubDate>` +
        `<description>${esc(body)}</description></item>`
      );
    })
  ),
  // Paths follow real-world conventions so MrRSS sorts each feed into its view.
  'twitter/user/sample_user.xml': rss(
    'Fixture Social',
    Array.from({ length: 12 }, (_, k) => {
      // Post 1 is long (collapsed with "Show more"), post 2 has six images and
      // post 3 a link; the rest have 0-3 images.
      const text =
        k === 1
          ? Array.from({ length: 14 }, (_, n) => `<p>Thread part ${n + 1}: ${lorem}</p>`).join('')
          : k === 3
            ? `<p>Reading list for today: <a href="https://example.com/post">example.com/post</a> #rss</p>`
            : `<p>Short social post number ${k} — quick thought about RSS readers, timelines and reading flow. #rss</p>`;
      const images = k === 2 ? 6 : k === 1 ? 0 : k % 4;
      const body = text + Array.from({ length: images }, (_, j) => img(k + j)).join('');
      return (
        `<item><title>Status update ${k}</title><link>${base}/s/${k}</link><guid>s${k}</guid>` +
        `<author>@sample_user</author><pubDate>${date(k * 3, 1)}</pubDate><description>${esc(body)}</description></item>`
      );
    })
  ),
  'pictures.xml': rss(
    'Fixture Pictures',
    Array.from({ length: 12 }, (_, k) => {
      // Photo 1 points at a missing file to show the failed-image state.
      const src = k === 1 ? `${base}/img/missing.svg` : `${base}/img/p${k}.svg`;
      return (
        `<item><title>Photo ${k}</title><link>${base}/p/${k}</link><guid>p${k}</guid><pubDate>${date(k * 3, 2)}</pubDate>` +
        `<description>${esc(`<img src="${src}">`)}</description><enclosure url="${src}" type="image/svg+xml" length="1"/></item>`
      );
    })
  ),
  // No address hint: MrRSS recognises this one from its audio attachments.
  'shows/feed.xml': rss(
    'Fixture Podcast',
    Array.from(
      { length: 6 },
      (_, k) =>
        `<item><title>Episode ${k}: talking about feeds</title><link>${base}/e/${k}</link><guid>e${k}</guid>` +
        `<pubDate>${date(k * 24, 3)}</pubDate><description>Show notes for episode ${k}. ${lorem}</description>` +
        `<enclosure url="${base}/audio/silence.wav" type="audio/wav" length="16044"/>` +
        `<itunes:duration>00:42:${String(k).padStart(2, '0')}</itunes:duration><itunes:image href="${base}/img/p${k}.svg"/></item>`
    ),
    'xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"'
  ),
  'feeds/videos.xml': rss(
    'Fixture Videos',
    Array.from(
      { length: 6 },
      (_, k) =>
        `<item><title>Video ${k}: a walkthrough</title><link>https://www.youtube.com/watch?v=dQw4w9WgXc${k}</link>` +
        `<guid>v${k}</guid><pubDate>${date(k * 15, 4)}</pubDate>` +
        `<description>${esc(img(k + 3) + `<p>Video description ${k}.</p>`)}</description>` +
        `<media:group><media:thumbnail url="${base}/img/p${(k + 3) % 12}.svg"/>` +
        `<media:content url="${base}/video/v${k}.mp4" type="video/mp4" duration="${125 + k * 611}"/></media:group></item>`
    ),
    'xmlns:media="http://search.yahoo.com/mrss/"'
  ),
};

// One second of silence (8 kHz, 16-bit mono WAV) so the podcast episodes play.
{
  const rate = 8000;
  const data = Buffer.alloc(rate * 2);
  const header = Buffer.alloc(44);
  header.write('RIFF', 0);
  header.writeUInt32LE(36 + data.length, 4);
  header.write('WAVEfmt ', 8);
  header.writeUInt32LE(16, 16);
  header.writeUInt16LE(1, 20);
  header.writeUInt16LE(1, 22);
  header.writeUInt32LE(rate, 24);
  header.writeUInt32LE(rate * 2, 28);
  header.writeUInt16LE(2, 32);
  header.writeUInt16LE(16, 34);
  header.write('data', 36);
  header.writeUInt32LE(data.length, 40);
  mkdirSync(join(outDir, 'audio'), { recursive: true });
  writeFileSync(join(outDir, 'audio', 'silence.wav'), Buffer.concat([header, data]));
}

for (const [name, xml] of Object.entries(feeds)) {
  mkdirSync(dirname(join(outDir, name)), { recursive: true });
  writeFileSync(join(outDir, name), xml);
}
console.log(`fixtures written to ${outDir}`);
