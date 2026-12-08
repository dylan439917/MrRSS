import { describe, expect, it } from 'vitest';
import { suggestRSSHubRoute } from './rsshubSuggest';
import { inferFeedView } from './feedView';

describe('suggestRSSHubRoute', () => {
  it.each([
    ['https://x.com/elonmusk', 'rsshub://twitter/user/elonmusk'],
    ['x.com/elonmusk', 'rsshub://twitter/user/elonmusk'],
    ['https://twitter.com/jack/status/20', 'rsshub://twitter/user/jack'],
    ['https://mobile.twitter.com/Some_User/media', 'rsshub://twitter/user/Some_User'],
    ['https://www.x.com/abc?s=20', 'rsshub://twitter/user/abc'],
    ['https://weibo.com/u/1195230310', 'rsshub://weibo/user/1195230310'],
    ['https://weibo.com/1195230310', 'rsshub://weibo/user/1195230310'],
    ['https://m.weibo.cn/profile/1195230310', 'rsshub://weibo/user/1195230310'],
    ['https://t.me/s/durov_channel', 'rsshub://telegram/channel/durov_channel'],
    ['t.me/durov_channel', 'rsshub://telegram/channel/durov_channel'],
    ['https://space.bilibili.com/2267573', 'rsshub://bilibili/user/dynamic/2267573'],
  ])('%s → %s', (input, url) => {
    expect(suggestRSSHubRoute(input)?.url).toBe(url);
  });

  it.each([
    '',
    'not a url',
    'https://x.com',
    'https://x.com/home',
    'https://x.com/explore',
    'https://x.com/i/lists/1',
    'https://x.com/this_name_is_way_too_long',
    'https://notx.com/user',
    'https://x.com.evil.example/user',
    'https://weibo.com/hot',
    'https://t.me/joinchat/abc',
    'https://t.me/+abcdef',
    'https://example.com/feed.xml',
    'ftp://x.com/user',
    'rsshub://twitter/user/abc',
  ])('ignores %s', (input) => {
    expect(suggestRSSHubRoute(input)).toBeNull();
  });

  it('produces routes that land in the Social view', () => {
    for (const input of [
      'https://x.com/a',
      'https://weibo.com/u/12345',
      'https://t.me/abcde',
      'https://space.bilibili.com/1',
    ]) {
      expect(inferFeedView({ url: suggestRSSHubRoute(input)!.url })).toBe('social');
    }
  });
});
