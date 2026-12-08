import { describe, expect, it } from 'vitest';
import { feedInView, inferFeedView, isViewSelection } from './feedView';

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
