/**
 * Feed view types: how a subscription is best read.
 *
 * The view of a feed is inferred from its subscription URL. Inference is
 * deliberately conservative; anything unrecognised is an article feed.
 */
import type { Feed } from '@/types/models';

export type FeedView = 'articles' | 'social' | 'pictures' | 'videos' | 'audio';
/** A sidebar view selection: one feed view, or every feed. */
export type ViewSelection = 'all' | FeedView;

export const VIEW_SELECTIONS: readonly ViewSelection[] = [
  'all',
  'articles',
  'social',
  'pictures',
  'videos',
  'audio',
];

export function isViewSelection(value: unknown): value is ViewSelection {
  return typeof value === 'string' && (VIEW_SELECTIONS as readonly string[]).includes(value);
}

// RSSHub routes are matched on the path so self-hosted instances work too.
// Each entry is the leading route segment(s) without a slash.
const SOCIAL_ROUTES = [
  'twitter',
  'x',
  'weibo',
  'telegram/channel',
  'mastodon',
  'bsky',
  'threads',
  'instagram',
  'bilibili/user/dynamic',
  'bilibili/followings/dynamic',
  'xiaohongshu/user',
  'douban/people',
  'jike/user',
  'zhihu/people/activities',
  'misskey',
  'nitter',
];

const VIDEO_ROUTES = [
  'youtube',
  'bilibili/user/video',
  'bilibili/user/collection',
  'bilibili/user/channel',
  'bilibili/partion',
  'bilibili/ranking',
  'douyin/user',
  'vimeo',
  'twitch',
  'niconico',
];

const AUDIO_ROUTES = ['xiaoyuzhou', 'ximalaya', 'podcast', 'apple/podcast', 'spotify'];

const SOCIAL_HOSTS = [
  'x.com',
  'twitter.com',
  'weibo.com',
  'weibo.cn',
  't.me',
  'bsky.app',
  'threads.net',
  'mastodon.social',
  'mstdn.jp',
  'instagram.com',
];

const VIDEO_HOSTS = ['youtube.com', 'vimeo.com', 'dailymotion.com', 'nebula.tv', 'peertube.tv'];

const AUDIO_HOSTS = [
  'anchor.fm',
  'feeds.megaphone.fm',
  'feeds.simplecast.com',
  'libsyn.com',
  'podbean.com',
  'buzzsprout.com',
  'feeds.transistor.fm',
  'omny.fm',
  'art19.com',
  'acast.com',
  'feeds.captivate.fm',
  'pinecast.com',
  'podcasts.apple.com',
  'xiaoyuzhoufm.com',
  'ximalaya.com',
  'lizhi.fm',
  'typlog.io',
  'fireside.fm',
  'soundcloud.com',
];

function hostMatches(host: string, list: readonly string[]): boolean {
  return list.some((entry) => host === entry || host.endsWith(`.${entry}`));
}

function routeMatches(path: string, routes: readonly string[]): boolean {
  return routes.some((route) => path === `/${route}` || path.startsWith(`/${route}/`));
}

/** Returns the route path of an RSSHub-style URL, or null when it is not one. */
function rsshubRoute(url: URL): string | null {
  if (url.protocol === 'rsshub:') {
    // rsshub://twitter/user/foo parses with host "twitter" and path "/user/foo".
    return `/${url.host}${url.pathname}`.replace(/\/+$/, '');
  }
  if (/(^|\.)rsshub\./.test(url.hostname) || url.hostname.startsWith('rsshub')) {
    return url.pathname.replace(/\/+$/, '');
  }
  return null;
}

function parse(value: string | undefined): URL | null {
  if (!value) return null;
  try {
    return new URL(value.trim());
  } catch {
    return null;
  }
}

/** Infers how a subscription is best read from its configuration and URL. */
export function inferFeedView(
  feed: Pick<Feed, 'url'> & Partial<Pick<Feed, 'is_image_mode' | 'link'>>
): FeedView {
  if (feed.is_image_mode) return 'pictures';

  const url = parse(feed.url);
  if (!url) return 'articles';
  const host = url.hostname.toLowerCase();
  const path = url.pathname.toLowerCase();

  const route = rsshubRoute(url)?.toLowerCase();
  if (route) {
    if (routeMatches(route, AUDIO_ROUTES)) return 'audio';
    if (routeMatches(route, VIDEO_ROUTES)) return 'videos';
    if (routeMatches(route, SOCIAL_ROUTES)) return 'social';
    return 'articles';
  }

  if (hostMatches(host, AUDIO_HOSTS)) return 'audio';
  if (hostMatches(host, VIDEO_HOSTS)) return 'videos';
  if (hostMatches(host, SOCIAL_HOSTS)) return 'social';

  // Generic path conventions used by self-hosted bridges and podcast hosts.
  if (/(^|\/)(podcasts?)(\/|\.|-|$)/.test(path)) return 'audio';
  if (/^\/feeds\/videos\.xml$/.test(path)) return 'videos';
  // Mastodon-compatible profile feeds: /@user.rss
  if (/^\/@[^/]+\.rss$/.test(path)) return 'social';
  if (/^\/(twitter|weibo|telegram\/channel|mastodon|bsky)\//.test(path)) return 'social';

  return 'articles';
}

/** Whether a feed belongs to the given view selection. */
export function feedInView(feed: Parameters<typeof inferFeedView>[0], view: ViewSelection) {
  return view === 'all' || inferFeedView(feed) === view;
}
