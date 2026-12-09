import { describe, expect, it } from 'vitest';
import {
  feedInView,
  inferFeedView,
  inferFeedViewFromMedia,
  isViewSelection,
  parseViewOverrides,
  resolveFeedView,
  serializeViewOverrides,
} from './feedView';

describe('inferFeedView', () => {
  it.each([
    ['rsshub://twitter/user/someone', 'social'],
    ['rsshub://weibo/user/1195230310', 'social'],
    ['rsshub://telegram/channel/news', 'social'],
    ['https://rsshub.app/twitter/user/someone', 'social'],
    ['https://rsshub.example.org/bilibili/user/dynamic/2267573', 'social'],
    ['https://rsshub.example.org/bilibili/user/video/2267573', 'videos'],
    ['rsshub://youtube/channel/UC123', 'videos'],
    ['rsshub://xiaoyuzhou/podcast/123', 'audio'],
    ['https://rsshub.app/github/issue/DevXDojo/MrRSS', 'articles'],
    ['https://www.youtube.com/feeds/videos.xml?channel_id=UC123', 'videos'],
    ['https://feeds.simplecast.com/abc', 'audio'],
    ['https://example.libsyn.com/rss', 'audio'],
    ['https://example.com/podcast/feed.xml', 'audio'],
    ['https://mastodon.social/@someone.rss', 'social'],
    ['https://fosstodon.org/@someone.rss', 'social'],
    ['https://bsky.app/profile/someone/rss', 'social'],
    ['https://go.dev/blog/feed.atom', 'articles'],
    ['https://example.com/feed', 'articles'],
  ])('%s → %s', (url, view) => {
    expect(inferFeedView({ url })).toBe(view);
  });

  it('treats image-mode feeds as pictures regardless of URL', () => {
    expect(inferFeedView({ url: 'rsshub://twitter/user/someone', is_image_mode: true })).toBe(
      'pictures'
    );
  });

  it('falls back to articles for unparseable URLs', () => {
    expect(inferFeedView({ url: '' })).toBe('articles');
    expect(inferFeedView({ url: 'not a url' })).toBe('articles');
  });

  it('does not match look-alike hosts', () => {
    expect(inferFeedView({ url: 'https://notyoutube.com/feeds/x' })).toBe('articles');
    expect(inferFeedView({ url: 'https://twitter.com.example.org/feed' })).toBe('articles');
  });
});

describe('feedInView', () => {
  it('includes every feed in the all view', () => {
    expect(feedInView({ url: 'https://example.com/feed' }, 'all')).toBe(true);
    expect(feedInView({ url: 'https://example.com/feed' }, 'social')).toBe(false);
  });
});

describe('isViewSelection', () => {
  it('accepts known views only', () => {
    expect(isViewSelection('social')).toBe(true);
    expect(isViewSelection('notifications')).toBe(false);
    expect(isViewSelection(null)).toBe(false);
  });
});

describe('resolveFeedView', () => {
  const podcastStats = { sampled: 10, audio: 9, video: 0 };

  it('prefers a manual choice over every signal', () => {
    expect(
      resolveFeedView(
        { url: 'rsshub://twitter/user/a', is_image_mode: true },
        { override: 'articles', stats: podcastStats }
      )
    ).toEqual({ view: 'articles', source: 'manual' });
  });

  it('uses image mode, then the address, then attachments', () => {
    expect(resolveFeedView({ url: 'https://e.com/f', is_image_mode: true })).toEqual({
      view: 'pictures',
      source: 'imageMode',
    });
    expect(resolveFeedView({ url: 'rsshub://twitter/user/a' }, { stats: podcastStats })).toEqual({
      view: 'social',
      source: 'address',
    });
    expect(resolveFeedView({ url: 'https://e.com/f' }, { stats: podcastStats })).toEqual({
      view: 'audio',
      source: 'media',
    });
    expect(resolveFeedView({ url: 'https://e.com/f' })).toEqual({
      view: 'articles',
      source: 'default',
    });
  });
});

describe('inferFeedViewFromMedia', () => {
  it('needs enough articles and a majority of one kind of media', () => {
    expect(inferFeedViewFromMedia(undefined)).toBeNull();
    expect(inferFeedViewFromMedia({ sampled: 2, audio: 2, video: 0 })).toBeNull();
    expect(inferFeedViewFromMedia({ sampled: 10, audio: 4, video: 0 })).toBeNull();
    expect(inferFeedViewFromMedia({ sampled: 10, audio: 5, video: 0 })).toBe('audio');
    expect(inferFeedViewFromMedia({ sampled: 10, audio: 0, video: 6 })).toBe('videos');
    expect(inferFeedViewFromMedia({ sampled: 10, audio: 6, video: 6 })).toBe('audio');
  });
});

describe('view overrides', () => {
  it('parses valid entries and ignores the rest', () => {
    const parsed = parseViewOverrides(
      JSON.stringify({ 1: 'social', 2: 'unknown', x: 'audio', '-3': 'audio', 4: 'videos' })
    );
    expect([...parsed]).toEqual([
      [1, 'social'],
      [4, 'videos'],
    ]);
    expect(parseViewOverrides('not json').size).toBe(0);
    expect(parseViewOverrides('[1,2]').size).toBe(0);
    expect(parseViewOverrides(undefined).size).toBe(0);
  });

  it('drops feeds that no longer exist when saving', () => {
    const overrides = new Map([
      [5, 'audio' as const],
      [2, 'social' as const],
      [9, 'videos' as const],
    ]);
    expect(serializeViewOverrides(overrides, [2, 5])).toBe('{"2":"social","5":"audio"}');
  });
});
