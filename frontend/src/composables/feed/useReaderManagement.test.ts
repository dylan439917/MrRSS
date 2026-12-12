import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { useSidebar } from '@/composables/core/useSidebar';
import { useAppStore } from '@/stores/app';
import type { Feed } from '@/types/models';

// Messages are returned as "key {params}" so tests can read what was said.
vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({
    locale: { value: 'en' },
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key} ${JSON.stringify(params)}` : key,
  }),
}));

const synced = (over: Partial<Feed>): Feed =>
  ({
    id: 1,
    title: 'Blog',
    url: 'https://blog.example/rss',
    category: 'News',
    is_freshrss_source: true,
    sync_provider: 'freshrss',
    freshrss_stream_id: 'feed/1',
    ...over,
  }) as Feed;

interface MenuItem {
  action?: string;
  danger?: boolean;
}
interface MenuDetail<T> {
  items: MenuItem[];
  data: T;
  callback: (action: string, data: T) => Promise<void>;
}

/** Opens a sidebar context menu and returns what it offers. */
async function openMenu<T>(kind: 'feed' | 'category', target: T): Promise<MenuDetail<T>> {
  let detail: MenuDetail<T> | undefined;
  const listener = (event: Event) => (detail = (event as CustomEvent<MenuDetail<T>>).detail);
  window.addEventListener('open-context-menu', listener);
  const wrapper = mount({
    setup() {
      const sidebar = useSidebar();
      return {
        open: (event: MouseEvent) =>
          kind === 'feed'
            ? sidebar.onFeedContextMenu(event, target as Feed)
            : sidebar.onCategoryContextMenu(event, target as string),
      };
    },
    template: '<div @contextmenu="open" />',
  });
  await wrapper.trigger('contextmenu');
  window.removeEventListener('open-context-menu', listener);
  wrapper.unmount();
  return detail!;
}

const actions = (detail: { items: MenuItem[] }) => detail.items.map((item) => item.action);

let requests: { url: string; body?: unknown }[];
let toasts: [string, string][];
const last = () => toasts[toasts.length - 1];
let reply: (url: string) => Response;

beforeEach(() => {
  setActivePinia(createPinia());
  requests = [];
  toasts = [];
  reply = () => new Response('[]');
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      requests.push({ url, body: init?.body ? JSON.parse(String(init.body)) : undefined });
      return reply(url);
    })
  );
  window.showToast = (message: string, type: string) => void toasts.push([message, type]);
  window.showConfirm = vi.fn().mockResolvedValue(true);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

const writes = () =>
  requests.filter((r) => r.url.startsWith('/api/reader/') || r.url.includes('/delete'));

describe('synced feed menu', () => {
  it('offers unsubscribing on the server and asks first', async () => {
    const store = useAppStore();
    const feed = synced({});
    store.feeds = [feed];
    store.currentFeedId = feed.id;
    const menu = await openMenu('feed', feed);
    expect(actions(menu)).toContain('unsubscribeSynced');
    expect(actions(menu)).not.toContain('delete');
    reply = (url) =>
      url.startsWith('/api/reader/feeds/unsubscribe')
        ? new Response(JSON.stringify({ success: true }))
        : new Response('[]');
    await menu.callback('unsubscribeSynced', feed);
    const confirm = vi.mocked(window.showConfirm).mock.calls[0][0];
    expect(confirm.isDanger).toBe(true);
    expect(confirm.message).toContain('modal.feed.manage.unsubscribeMessage');
    expect(writes()).toEqual([{ url: '/api/reader/feeds/unsubscribe?feed_id=1' }]);
    expect(last()).toEqual([
      'modal.feed.manage.unsubscribed {"service":"FreshRSS","name":"Blog"}',
      'success',
    ]);
    expect(store.currentFeedId).toBeNull();
  });

  it('changes nothing when the user cancels', async () => {
    window.showConfirm = vi.fn().mockResolvedValue(false);
    const feed = synced({});
    useAppStore().feeds = [feed];
    const menu = await openMenu('feed', feed);
    await menu.callback('unsubscribeSynced', feed);
    expect(writes()).toEqual([]);
  });

  it('reports why the server did not unsubscribe', async () => {
    const store = useAppStore();
    const feed = synced({});
    store.feeds = [feed];
    store.currentFeedId = feed.id;
    reply = (url) =>
      url.startsWith('/api/reader/')
        ? new Response(JSON.stringify({ success: false, reason: 'unreachable' }), { status: 502 })
        : new Response('[]');
    const menu = await openMenu('feed', feed);
    await menu.callback('unsubscribeSynced', feed);
    expect(last()?.[1]).toBe('error');
    expect(last()?.[0]).toContain('modal.feed.manage.reasons.unreachable');
    expect(store.currentFeedId).toBe(feed.id);
  });

  it('offers only removing the local copy once the server unsubscribed', async () => {
    const feed = synced({ remote_state: 'removed' });
    useAppStore().feeds = [feed];
    const menu = await openMenu('feed', feed);
    expect(actions(menu)).toContain('forgetRemoved');
    expect(actions(menu)).not.toContain('edit');
    expect(actions(menu)).not.toContain('unsubscribeSynced');
    expect(actions(menu)).not.toContain('syncFeed');
    await menu.callback('forgetRemoved', feed);
    expect(writes()).toEqual([{ url: '/api/feeds/delete?id=1' }]);
  });
});

describe('synced category menu', () => {
  it('renames on the server under its server name', async () => {
    const store = useAppStore();
    store.feeds = [synced({ category: 'News (FreshRSS)' })];
    window.showInput = vi.fn().mockResolvedValue(' World ');
    reply = (url) =>
      url === '/api/reader/categories/rename'
        ? new Response(JSON.stringify({ category: 'World' }))
        : new Response('[]');
    const menu = await openMenu('category', 'News (FreshRSS)');
    expect(actions(menu)).toEqual(expect.arrayContaining(['renameSynced', 'deleteSynced']));
    expect(actions(menu)).not.toContain('rename');
    await menu.callback('renameSynced', 'News (FreshRSS)');
    expect(vi.mocked(window.showInput).mock.calls[0][0].defaultValue).toBe('News');
    expect(writes()).toEqual([
      {
        url: '/api/reader/categories/rename',
        body: { category: 'News (FreshRSS)', name: 'World' },
      },
    ]);
    expect(last()?.[1]).toBe('success');
  });

  it('explains a refused rename', async () => {
    useAppStore().feeds = [synced({})];
    window.showInput = vi.fn().mockResolvedValue('Tech');
    reply = (url) =>
      url.startsWith('/api/reader/')
        ? new Response(JSON.stringify({ reason: 'category_exists' }), { status: 409 })
        : new Response('[]');
    const menu = await openMenu('category', 'News');
    await menu.callback('renameSynced', 'News');
    expect(last()?.[0]).toContain('modal.feed.manage.reasons.category_exists');
    expect(last()?.[1]).toBe('error');
  });

  it('deletes after a confirmation that says where the feeds go', async () => {
    useAppStore().feeds = [synced({}), synced({ id: 2, freshrss_stream_id: 'feed/2' })];
    reply = (url) =>
      url === '/api/reader/categories/delete'
        ? new Response(JSON.stringify({ category: '', moved: 2, default_category: '未分类' }))
        : new Response('[]');
    const menu = await openMenu('category', 'News');
    await menu.callback('deleteSynced', 'News');
    const confirm = vi.mocked(window.showConfirm).mock.calls[0][0];
    expect(confirm.isDanger).toBe(true);
    expect(confirm.message).toContain('"count":2');
    expect(writes()).toEqual([
      { url: '/api/reader/categories/delete', body: { category: 'News' } },
    ]);
    expect(last()).toEqual([
      'modal.feed.manage.deleted {"service":"FreshRSS","count":2,"category":"未分类"}',
      'success',
    ]);
  });

  it('leaves the default category and mixed categories alone', async () => {
    useAppStore().feeds = [
      synced({ category: '未分类', in_default_category: true }),
      synced({ id: 2, category: 'Mixed' }),
      { id: 3, title: 'Local', url: 'https://l.example', category: 'Mixed' } as Feed,
    ];
    for (const category of ['未分类', 'Mixed']) {
      const menu = await openMenu('category', category);
      expect(actions(menu)).not.toContain('renameSynced');
      expect(actions(menu)).not.toContain('deleteSynced');
    }
  });
});
