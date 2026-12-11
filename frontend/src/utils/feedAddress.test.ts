import { describe, expect, it } from 'vitest';
import { isRSSHubAddress, maskUrlSecrets } from './feedAddress';

describe('maskUrlSecrets', () => {
  it.each([
    [
      'https://rss.example:8444/twitter/user/x?key=s3cret',
      'https://rss.example:8444/twitter/user/x?key=***',
    ],
    ['https://h/r?limit=5&KEY=abc&format=atom', 'https://h/r?limit=5&KEY=***&format=atom'],
    ['https://h/r?code=0a1b#top', 'https://h/r?code=***#top'],
    ['https://h/feed?monkey=1&page=2', 'https://h/feed?monkey=1&page=2'],
    ['rsshub://twitter/user/x', 'rsshub://twitter/user/x'],
  ])('%s', (url, masked) => {
    expect(maskUrlSecrets(url)).toBe(masked);
  });
});

describe('isRSSHubAddress', () => {
  const endpoint = 'https://rss.example:8444';
  it('recognises routes and addresses on the RSSHub instance', () => {
    expect(isRSSHubAddress('rsshub://twitter/user/x')).toBe(true);
    expect(isRSSHubAddress('https://rss.example:8444/twitter/user/x?key=k', endpoint)).toBe(true);
    expect(isRSSHubAddress('https://rss.example:8444/twitter/user/x', `${endpoint}/`)).toBe(true);
    expect(isRSSHubAddress('https://hub.example/rsshub/a', 'https://hub.example/rsshub')).toBe(
      true
    );
  });
  it('rejects other addresses', () => {
    expect(isRSSHubAddress('https://rss.example/twitter/user/x', endpoint)).toBe(false);
    expect(isRSSHubAddress('https://hub.example/other/a', 'https://hub.example/rsshub')).toBe(
      false
    );
    expect(isRSSHubAddress('https://rss.example:8444/x')).toBe(false);
    expect(isRSSHubAddress('not a url', endpoint)).toBe(false);
  });
});
