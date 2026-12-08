import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createPinia, setActivePinia } from 'pinia';
import { mount } from '@vue/test-utils';
import { nextTick } from 'vue';
import { useAppStore } from './app';
import { useSidebar } from '@/composables/core/useSidebar';
import { setSettingsFromRawData } from '@/composables/core/useSettings';
import type { Feed } from '@/types/models';

vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ locale: { value: 'en' }, t: (key: string) => key }),
}));

const feed = (id: number, url: string, extra: Partial<Feed> = {}) =>
  ({ id, url, title: `Feed ${id}`, category: '', ...extra }) as Feed;

const feeds: Feed[] = [
  feed(1, 'https://example.com/blog.xml', { category: 'Tech' }),
  feed(2, 'rsshub://twitter/user/a', { category: 'Tech' }),
  feed(3, 'rsshub://weibo/user/b', { category: 'News' }),
  feed(4, 'rsshub://twitter/user/hidden', { hide_from_timeline: true }),
  feed(5, 'https://www.youtube.com/feeds/videos.xml?channel_id=x'),
];

let fetchMock: ReturnType<typeof vi.fn>;
const requested = () => fetchMock.mock.calls.map(([url]) => String(url));
const articleRequests = () => requested().filter((url) => url.startsWith('/api/articles?'));

beforeEach(() => {
  localStorage.clear();
  setActivePinia(createPinia());
  fetchMock = vi.fn().mockImplementation(async (url: string) => {
    if (String(url).startsWith('/api/articles/unread-counts'))
      return new Response(JSON.stringify({ total: 0, feed_counts: {} }));
    if (String(url).startsWith('/api/articles/filter-counts')) return new Response('{}');
    if (String(url).startsWith('/api/articles?')) return new Response('[]');
    return new Response('', { status: 200 });
  });
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  // Stores share the settings object; stop each test's watchers.
  useAppStore().$dispose();
  vi.unstubAllGlobals();
});

describe('feed views', () => {
  it('defaults to the All view and leaves queries unrestricted', async () => {
    const store = useAppStore();
    store.feeds = feeds;
    expect(store.currentView).toBe('all');
    await store.fetchArticles();
    expect(articleRequests()[0]).not.toContain('feed_ids=');
  });

  it("scopes the timeline to the view's feeds and skips hidden-from-timeline feeds", async () => {
    const store = useAppStore();
    store.feeds = feeds;
    store.setView('social');
    await vi.waitFor(() => expect(articleRequests()).toHaveLength(1));
    const url = new URL(articleRequests()[0], 'http://localhost');
    expect(url.searchParams.get('feed_ids')).toBe('2,3');
    expect(url.searchParams.has('category')).toBe(false);
    expect(localStorage.getItem('feedView')).toBe('social');
  });

  it('intersects a selected category with the view', async () => {
    const store = useAppStore();
    store.feeds = feeds;
    store.currentView = 'social';
    store.currentCategory = 'Tech';
    await store.fetchArticles();
    const url = new URL(articleRequests()[0], 'http://localhost');
    expect(url.searchParams.get('feed_ids')).toBe('2');
    expect(url.searchParams.has('category')).toBe(false);
  });

  it('answers an empty view locally instead of requesting every article', async () => {
    const store = useAppStore();
    store.feeds = feeds;
    store.currentView = 'audio';
    store.articles = [{ id: 9, feed_id: 1 } as never];
    await store.fetchArticles();
    expect(articleRequests()).toHaveLength(0);
    expect(store.articles).toEqual([]);
    expect(store.hasMore).toBe(false);
    expect(store.isLoading).toBe(false);
  });

  it('keeps a selected feed when it belongs to the new view and drops it otherwise', () => {
    const store = useAppStore();
    store.feeds = feeds;
    store.currentFeedId = 2;
    store.setView('social');
    expect(store.currentFeedId).toBe(2);
    store.setView('videos');
    expect(store.currentFeedId).toBeNull();
  });

  it('cycles through views in both directions', () => {
    const store = useAppStore();
    store.feeds = feeds;
    store.cycleView(-1);
    expect(store.currentView).toBe('audio');
    store.cycleView(1);
    expect(store.currentView).toBe('all');
    store.cycleView(1);
    expect(store.currentView).toBe('articles');
  });

  it('leaves the image gallery when a view is chosen', () => {
    const store = useAppStore();
    store.feeds = feeds;
    store.currentFilter = 'imageGallery';
    store.setView('pictures');
    expect(store.currentFilter).toBe('all');
  });

  it('counts unread articles per view without hidden-from-timeline feeds', () => {
    const store = useAppStore();
    store.feeds = feeds;
    store.unreadCounts = { total: 31, feedCounts: { 1: 10, 2: 5, 3: 3, 4: 7, 5: 6 } };
    expect(store.viewUnreadCounts).toMatchObject({
      all: 31,
      articles: 10,
      social: 8,
      videos: 6,
      pictures: 0,
      audio: 0,
    });
  });

  it('marks only the given feeds as read and keeps going after a failure', async () => {
    const store = useAppStore();
    store.feeds = feeds;
    store.articles = [
      { id: 1, feed_id: 2, is_read: false },
      { id: 2, feed_id: 3, is_read: false },
      { id: 3, feed_id: 1, is_read: false },
    ] as never;
    fetchMock.mockImplementation(async (url: string) =>
      String(url).includes('feed_id=3')
        ? new Response('', { status: 500 })
        : new Response(String(url).includes('unread-counts') ? '{"total":0}' : '{}')
    );
    expect(await store.markFeedsAsRead([2, 3])).toBe(false);
    const markCalls = requested().filter((url) => url.includes('mark-all-read'));
    expect(markCalls.sort()).toEqual([
      '/api/articles/mark-all-read?feed_id=2',
      '/api/articles/mark-all-read?feed_id=3',
    ]);
    expect(markCalls.some((url) => !url.includes('feed_id='))).toBe(false);
    expect(store.articles.map((a) => a.is_read)).toEqual([true, false, false]);
  });
});

describe('category context menu inside a view', () => {
  async function openCategoryMenu(category: string) {
    let detail:
      | {
          items: Array<{ action?: string }>;
          data: string;
          callback: (action: string, data: string) => Promise<void>;
        }
      | undefined;
    const capture = (event: Event) => (detail = (event as CustomEvent).detail);
    window.addEventListener('open-context-menu', capture);
    const wrapper = mount({
      setup() {
        const { onCategoryContextMenu } = useSidebar();
        return { open: (event: MouseEvent) => onCategoryContextMenu(event, category) };
      },
      template: '<div @contextmenu="open" />',
    });
    await wrapper.trigger('contextmenu');
    window.removeEventListener('open-context-menu', capture);
    wrapper.unmount();
    expect(detail).toBeDefined();
    return detail!;
  }

  it("marks only the view's feeds of the category as read", async () => {
    setSettingsFromRawData({ confirm_mark_as_read: 'false' });
    const store = useAppStore();
    store.feeds = feeds;
    store.currentView = 'social';
    const menu = await openCategoryMenu('Tech');
    await menu.callback('markAllRead', menu.data);
    const markCalls = requested().filter((url) => url.includes('mark-all-read'));
    expect(markCalls).toEqual(['/api/articles/mark-all-read?feed_id=2']);
  });

  it('offers unsubscribing from a whole category only in the All view', async () => {
    const store = useAppStore();
    store.feeds = feeds;
    store.currentView = 'social';
    expect((await openCategoryMenu('Tech')).items.map((i) => i.action)).not.toContain(
      'unsubscribeCategory'
    );
    store.currentView = 'all';
    expect((await openCategoryMenu('Tech')).items.map((i) => i.action)).toContain(
      'unsubscribeCategory'
    );
  });
});

describe('manual view choices and media statistics', () => {
  it('moves a feed with a manual choice and saves only existing feeds', async () => {
    setSettingsFromRawData({ feed_view_overrides: '{"999":"audio"}' });
    const store = useAppStore();
    store.feeds = feeds;
    expect(store.feedViews.get(1)).toBe('articles');

    expect(await store.setFeedViewOverride(1, 'videos')).toBe(true);
    const save = fetchMock.mock.calls.find(([url]) => url === '/api/settings');
    expect(JSON.parse(save![1].body)).toEqual({ feed_view_overrides: '{"1":"videos"}' });
    expect(store.feedViews.get(1)).toBe('videos');
    expect(store.feedViewInfo.get(1)?.source).toBe('manual');

    expect(await store.setFeedViewOverride(1, null)).toBe(true);
    expect(store.feedViews.get(1)).toBe('articles');
  });

  it('saves a choice for a feed that is not listed yet', async () => {
    setSettingsFromRawData({ feed_view_overrides: '{}' });
    const store = useAppStore();
    store.feeds = feeds;
    expect(await store.setFeedViewOverride(99, 'pictures')).toBe(true);
    const save = fetchMock.mock.calls.find(([url]) => url === '/api/settings');
    expect(JSON.parse(save![1].body)).toEqual({ feed_view_overrides: '{"99":"pictures"}' });
  });

  it('keeps the previous choice when saving fails', async () => {
    setSettingsFromRawData({ feed_view_overrides: '{}' });
    const store = useAppStore();
    store.feeds = feeds;
    fetchMock.mockResolvedValue(new Response('', { status: 500 }));
    expect(await store.setFeedViewOverride(1, 'social')).toBe(false);
    expect(store.feedViews.get(1)).toBe('articles');
  });

  it('recognises podcasts from attachments once statistics load', async () => {
    setSettingsFromRawData({ feed_view_overrides: '{}' });
    const store = useAppStore();
    store.feeds = feeds;
    fetchMock.mockImplementation(async (url: string) =>
      url === '/api/feeds/media-stats'
        ? new Response(JSON.stringify({ 1: { sampled: 8, audio: 8, video: 0 } }))
        : new Response('[]')
    );
    await store.fetchFeedMediaStats();
    expect(store.feedViewInfo.get(1)).toEqual({ view: 'audio', source: 'media' });
  });

  it('reloads an open view and drops a selection that left it', async () => {
    setSettingsFromRawData({ feed_view_overrides: '{}' });
    const store = useAppStore();
    store.feeds = feeds;
    store.currentView = 'social';
    store.currentFeedId = 2;
    await nextTick();
    fetchMock.mockClear();

    await store.setFeedViewOverride(2, 'articles');
    await nextTick();
    expect(store.currentFeedId).toBeNull();
    await vi.waitFor(() => expect(articleRequests()).toHaveLength(1));
    expect(new URL(articleRequests()[0], 'http://x').searchParams.get('feed_ids')).toBe('3');
  });
});

describe('pictures gallery', () => {
  const pictureFeeds: Feed[] = [
    feed(10, 'https://e.com/photos.xml', { is_image_mode: true, category: 'Art' }),
    feed(11, 'https://e.com/blog.xml'),
    feed(12, 'https://e.com/more-photos.xml', { is_image_mode: true }),
  ];

  it('is active in the Pictures view for the All and Unread lists only', () => {
    const store = useAppStore();
    store.feeds = pictureFeeds;
    expect(store.isPicturesGallery).toBe(false);
    store.currentView = 'pictures';
    expect(store.isPicturesGallery).toBe(true);
    store.currentFilter = 'unread';
    expect(store.isPicturesGallery).toBe(true);
    store.currentFilter = 'favorites';
    expect(store.isPicturesGallery).toBe(false);
    expect(store.galleryFeedIds()).toBeNull();
  });

  it("lists the view's feeds, narrowed by a selected category or feed", () => {
    const store = useAppStore();
    store.feeds = pictureFeeds;
    store.currentView = 'pictures';
    expect(store.galleryFeedIds()).toEqual([10, 12]);
    store.currentCategory = 'Art';
    expect(store.galleryFeedIds()).toEqual([10]);
    store.currentCategory = null;
    store.currentFeedId = 12;
    expect(store.galleryFeedIds()).toEqual([12]);
  });

  it('includes feeds moved to Pictures by hand', async () => {
    setSettingsFromRawData({ feed_view_overrides: '{"11":"pictures"}' });
    const store = useAppStore();
    store.feeds = pictureFeeds;
    store.currentView = 'pictures';
    expect(store.galleryFeedIds()).toEqual([10, 11, 12]);
    setSettingsFromRawData({ feed_view_overrides: '{}' });
  });
});

describe('video grid', () => {
  it('is active in the Videos view outside the image gallery', () => {
    const store = useAppStore();
    expect(store.isVideoGrid).toBe(false);
    store.currentView = 'videos';
    expect(store.isVideoGrid).toBe(true);
    store.currentFilter = 'favorites';
    expect(store.isVideoGrid).toBe(true);
    store.currentFilter = 'imageGallery';
    expect(store.isVideoGrid).toBe(false);
  });

  it('loads feed descriptions with the list', async () => {
    const store = useAppStore();
    store.feeds = feeds;
    store.currentView = 'videos';
    await store.fetchArticles();
    expect(articleRequests()[0]).toContain('include_original_summary=true');
  });
});
