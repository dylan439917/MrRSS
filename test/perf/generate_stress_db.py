#!/usr/bin/env python3
"""Fill a fresh MrRSS database with feeds and articles for stress tests.

Usage: generate_stress_db.py <rss.db> <feeds> <articles-per-feed>
"""
import sqlite3, sys, random, datetime
random.seed(7)
db = sqlite3.connect(sys.argv[1]); per = int(sys.argv[3]); nfeeds = int(sys.argv[2])
now = datetime.datetime.now(datetime.timezone.utc).replace(tzinfo=None)
cats = [f"Topic {i}" for i in range(30)] + [f"Tech/Sub {i}" for i in range(10)] + ['']
kinds = ['blog'] * 70 + ['social'] * 12 + ['video'] * 8 + ['audio'] * 6 + ['pictures'] * 4
feeds = []
for i in range(nfeeds):
    kind = random.choice(kinds)
    url = {
        'blog': f'http://127.0.0.1:9/blog{i}.xml',
        'social': f'rsshub://twitter/user/user{i}',
        'video': f'https://www.youtube.com/feeds/videos.xml?channel_id=UC{i:08d}',
        'audio': f'http://127.0.0.1:9/podcast{i}/feed.xml',
        'pictures': f'http://127.0.0.1:9/pics{i}.xml',
    }[kind]
    cur = db.execute(
        "insert into feeds(title,url,link,description,category,position,last_updated,last_error,is_image_mode,type,sync_provider) values (?,?,?,?,?,?,?,?,?,?,?)",
        (f'{kind.title()} feed {i:04d}', url, url, '', random.choice(cats), i, now.strftime('%Y-%m-%d %H:%M:%S'), '', kind == 'pictures', '', ''))
    feeds.append((cur.lastrowid, kind))
para = 'Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua. '
rows = []
for fid, kind in feeds:
    for j in range(per):
        published = now - datetime.timedelta(minutes=random.randint(0, 60 * 24 * 120))
        img = f'http://127.0.0.1:9/img/{fid}/{j}.jpg' if kind in ('pictures', 'social', 'video') or j % 3 == 0 else ''
        summary = f'<p>{para * 4}</p>' + (f'<img src="{img}">' if kind in ('social', 'pictures') else '')
        rows.append((fid, f'{kind} item {fid}-{j}: an article title of typical length here', f'http://127.0.0.1:9/a/{fid}/{j}',
                     img, f'http://127.0.0.1:9/a/{fid}/{j}.mp3' if kind == 'audio' else '',
                     f'https://www.youtube.com/watch?v=v{fid}x{j}' if kind == 'video' else '',
                     random.randint(60, 4000) if kind in ('audio', 'video') else 0,
                     published.strftime('%Y-%m-%d %H:%M:%S +0000 UTC'), random.random() < 0.6, random.random() < 0.02, False,
                     random.random() < 0.01, '', summary, f'u-{fid}-{j}', 'Author'))
db.executemany("insert into articles(feed_id,title,url,image_url,audio_url,video_url,duration,published_at,is_read,is_favorite,is_hidden,is_read_later,summary,original_summary,unique_id,author) values (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", rows)
for k, v in {'refresh_mode': 'never', 'update_check_enabled': 'false'}.items():
    db.execute("insert into settings(key,value) values(?,?) on conflict(key) do update set value=excluded.value", (k, v))
db.commit()
print('feeds', len(feeds), 'articles', len(rows))
