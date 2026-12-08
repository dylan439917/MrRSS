# Visual regression screenshots

Offline before/after screenshots for UI work. The scripts start a server-mode
MrRSS with a temporary data directory and local fixture feeds (articles, social,
pictures, videos, podcast), so they never read or modify a real MrRSS profile
and need no internet access.

## Requirements

- A server-mode binary built from the checkout you want to capture:

  ```sh
  (cd frontend && npm ci && npm run build)
  go build -tags server -o /tmp/mrrss-server .
  ```

- Playwright with Chromium available to Node.

## Capture

```sh
node test/visual/shoot.mjs --server /tmp/mrrss-server --out /tmp/shots/after
```

Captures light and dark variants of the home view, every fixture feed's list
and detail views, Settings, and an 820 px narrow window (1440×900 at 2×).

## Compare

```sh
node test/visual/compare.mjs /tmp/shots/before /tmp/shots/after /tmp/shots/report
```

Writes `index.html` with before, after and highlighted diff images, plus the
share of changed pixels for every screenshot.

Typical workflow: build the base commit and capture `before`, build the branch
and capture `after`, then compare.
