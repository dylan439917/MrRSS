/**
 * Recognises profile pages of social networks that publish no feed of their
 * own and suggests the RSSHub route that follows them.
 */

export type SuggestedPlatform = 'x' | 'weibo' | 'telegram' | 'bilibili';

export interface RSSHubSuggestion {
  platform: SuggestedPlatform;
  /** Account name or ID taken from the link. */
  account: string;
  /** Subscription address, using MrRSS's rsshub:// scheme. */
  url: string;
}

// First path segments on x.com that are app pages, not accounts.
const X_RESERVED = new Set([
  'home',
  'explore',
  'search',
  'notifications',
  'messages',
  'settings',
  'i',
  'intent',
  'share',
  'compose',
  'hashtag',
  'login',
  'logout',
  'signup',
  'tos',
  'privacy',
  'about',
  'jobs',
  'download',
]);

function parse(input: string): URL | null {
  const value = input.trim();
  if (!value || /\s/.test(value)) return null;
  try {
    return new URL(/^[a-z][a-z0-9+.-]*:\/\//i.test(value) ? value : `https://${value}`);
  } catch {
    return null;
  }
}

function hostIs(host: string, ...domains: string[]): boolean {
  const bare = host.toLowerCase().replace(/^(www|mobile|m)\./, '');
  return domains.includes(bare);
}

/** Suggests an RSSHub subscription for a social profile link, or null. */
export function suggestRSSHubRoute(input: string): RSSHubSuggestion | null {
  const url = parse(input);
  if (!url || !['http:', 'https:'].includes(url.protocol)) return null;
  const segments = url.pathname.split('/').filter(Boolean);
  const host = url.hostname;

  if (hostIs(host, 'x.com', 'twitter.com')) {
    const account = segments[0];
    if (!account || !/^[A-Za-z0-9_]{1,15}$/.test(account)) return null;
    if (X_RESERVED.has(account.toLowerCase())) return null;
    return { platform: 'x', account, url: `rsshub://twitter/user/${account}` };
  }

  if (hostIs(host, 'weibo.com', 'weibo.cn')) {
    // weibo.com/u/123, weibo.com/123, m.weibo.cn/u/123, m.weibo.cn/profile/123
    const uid =
      ['u', 'profile'].includes(segments[0]) && /^\d{5,}$/.test(segments[1] || '')
        ? segments[1]
        : /^\d{5,}$/.test(segments[0] || '')
          ? segments[0]
          : '';
    return uid ? { platform: 'weibo', account: uid, url: `rsshub://weibo/user/${uid}` } : null;
  }

  if (hostIs(host, 't.me', 'telegram.me')) {
    // t.me/channel and its web preview t.me/s/channel; invite links are not channels.
    const name = segments[0] === 's' ? segments[1] : segments[0];
    if (!name || !/^[A-Za-z][A-Za-z0-9_]{4,31}$/.test(name) || name === 'joinchat') return null;
    return { platform: 'telegram', account: name, url: `rsshub://telegram/channel/${name}` };
  }

  if (hostIs(host, 'space.bilibili.com')) {
    const uid = segments[0];
    if (!uid || !/^\d+$/.test(uid)) return null;
    return {
      platform: 'bilibili',
      account: uid,
      url: `rsshub://bilibili/user/dynamic/${uid}`,
    };
  }

  return null;
}
