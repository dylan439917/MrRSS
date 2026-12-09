# Stress tests

Offline performance checks against a large generated library (1,000 feeds,
100,000 articles by default). They start a server-mode MrRSS on a copy of the
generated data directory, never on a real profile, and need no internet access.

## Prepare a library

```sh
go build -tags server -o /tmp/mrrss-server .
mkdir -p /tmp/stress/data
/tmp/mrrss-server --host 127.0.0.1 --port 1320 --data-dir /tmp/stress/data &  # creates the schema
sleep 3; kill %1
python3 test/perf/generate_stress_db.py /tmp/stress/data/rss.db 1000 100   # feeds, articles per feed
cp -r /tmp/stress/data /tmp/stress/pristine                               # keep a clean copy
```

The generator sets `refresh_mode` to `never`, so the server never tries to fetch
the made-up feeds while measuring. Feeds are a mix of blogs, social, video,
podcast and image feeds, so every view has content.

## Run

Each script takes the server binary and a data directory (use a fresh copy of
`pristine` per run; some scripts mark articles read or change settings).

| Script | Measures |
| --- | --- |
| `bench.cjs <bin> <dir> <label>` | Startup time, slowest requests, heap and DOM size, view switches, list scrolling, command palette keystrokes, window resizing |
| `long-tasks.cjs <bin> <dir>` | Main-thread stalls (>50 ms) for each view switch, feed click, sidebar search and deep scrolling |
| `gallery-scroll.cjs <bin> <dir>` | Loads every picture in the gallery, reporting DOM size, heap and stalls per 500 images, then scroll frame times |
| `gallery-layout.cjs <bin> <dir> <out>` | Checks the virtualised gallery for overlapping cards, uneven gaps and drift when scrolling up, and saves screenshots. Serves images of varied height on 127.0.0.1:8790; point the image feeds' `image_url` there first (see the module log) |
| `settings-events.cjs <bin> <dir>` | How many settings requests one `settings-updated` event causes |

Run them with Node from a directory where `require('playwright')` resolves. The scripts start the server with a fixed `MRRSS_API_TOKEN` and send it with every request, so they also work against builds that require an access token.
