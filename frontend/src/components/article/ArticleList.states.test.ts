import { afterEach, describe, expect, it, vi } from 'vitest';
import { shallowMount, flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createI18n } from 'vue-i18n';
import { useAppStore } from '@/stores/app';
import en from '@/i18n/locales/en';
import type { Article, Feed } from '@/types/models';
import ArticleList from './ArticleList.vue';
import StatusPanel from '@/components/common/StatusPanel.vue';
import ListSkeleton from '@/components/common/ListSkeleton.vue';
import ReadingReportModal from './ReadingReportModal.vue';

vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({
    locale: { value: 'en' },
    t: (key: string, values?: Record<string, unknown>) => {
      const text =
        key
          .split('.')
          .reduce<unknown>(
            (value, part) =>
              value && typeof value === 'object'
                ? (value as Record<string, unknown>)[part]
                : undefined,
            en
          ) ?? key;
      return String(text).replace(/\{(\w+)\}/g, (_, name) => String(values?.[name] ?? ''));
    },
  }),
}));

afterEach(() => {
  useAppStore().$dispose();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function mount(prepare: (store: ReturnType<typeof useAppStore>) => void) {
  const pinia = createPinia();
  setActivePinia(pinia);
  const store = useAppStore();
  store.showOnlyUnread = false;
  store.hasMore = false;
  prepare(store);
  const wrapper = shallowMount(ArticleList, {
    global: {
      plugins: [pinia, createI18n({ legacy: false, locale: 'en', messages: { en } })],
      stubs: { teleport: true },
    },
  });
  return { store, wrapper };
}

function panel(wrapper: ReturnType<typeof mount>['wrapper'], testId: string) {
  return wrapper
    .findAllComponents(StatusPanel)
    .find((item) => item.attributes('data-testid') === testId);
}

function shortcutSpy() {
  const actions: string[] = [];
  const listener = (event: Event) => actions.push((event as CustomEvent).detail.action);
  window.addEventListener('run-shortcut-action', listener);
  return { actions, stop: () => window.removeEventListener('run-shortcut-action', listener) };
}

const feed = (patch: Partial<Feed> = {}) =>
  ({ id: 7, title: 'Example', url: 'https://example.com/feed', category: '', ...patch }) as Feed;

describe('article list states', () => {
  it('offers to add a feed when there are no subscriptions', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('[]'))
    );
    const { wrapper } = mount((store) => (store.feeds = []));
    await flushPromises();
    const empty = panel(wrapper, 'article-list-empty');
    expect(empty?.props('title')).toBe(en.article.list.noFeeds);
    const spy = shortcutSpy();
    empty!.vm.$emit('action');
    spy.stop();
    expect(spy.actions).toEqual(['addFeed']);
    wrapper.unmount();
  });

  it("shows an empty feed's last error and offers a refresh", async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('[]'))
    );
    const { wrapper } = mount((store) => {
      store.feeds = [feed({ last_error: 'HTTP 404' })];
      store.currentFeedId = 7;
    });
    await flushPromises();
    const empty = panel(wrapper, 'article-list-empty');
    expect(empty?.props('tone')).toBe('error');
    expect(empty?.props('description')).toBe('The last update failed: HTTP 404');
    const spy = shortcutSpy();
    empty!.vm.$emit('action');
    spy.stop();
    expect(spy.actions).toEqual(['refreshFeeds']);
    wrapper.unmount();
  });

  it('shows a skeleton while the first page loads, then the error with a retry', async () => {
    let fail!: (error: Error) => void;
    const fetch = vi.fn(() => new Promise<Response>((_, reject) => (fail = reject)));
    vi.stubGlobal('fetch', fetch);
    const { store, wrapper } = mount((store) => (store.feeds = [feed()]));
    void store.fetchArticles();
    await flushPromises();
    expect(wrapper.findComponent(ListSkeleton).exists()).toBe(true);

    fail(new Error('offline'));
    await flushPromises();
    expect(wrapper.findComponent(ListSkeleton).exists()).toBe(false);
    const error = panel(wrapper, 'article-list-error');
    expect(error?.props('description')).toBe('Check the connection and try again. (offline)');
    expect(panel(wrapper, 'article-list-empty')).toBeUndefined();

    fetch.mockImplementation(
      async () => new Response(JSON.stringify([{ id: 1, feed_id: 7, published_at: '2026-12-01' }]))
    );
    error!.vm.$emit('action');
    await flushPromises();
    expect(store.articlesError).toBeNull();
    expect(store.articles.map((article: Article) => article.id)).toEqual([1]);
    expect(panel(wrapper, 'article-list-error')).toBeUndefined();
    wrapper.unmount();
  });
});

describe('reading report entry', () => {
  it('opens on the listed articles when asked, and explains an empty list', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('[]'))
    );
    const toast = vi.spyOn(window, 'showToast');
    const { store, wrapper } = mount((store) => {
      store.feeds = [feed()];
      store.articles = [];
    });
    await flushPromises();
    window.dispatchEvent(new CustomEvent('open-reading-report'));
    await flushPromises();
    expect(toast).toHaveBeenCalledWith(en.article.report.nothingToSummarize, 'info');
    expect(wrapper.findComponent(ReadingReportModal).exists()).toBe(false);

    store.articles = [1, 2].map(
      (id) => ({ id, feed_id: 7, published_at: `2026-12-0${id}` }) as Article
    );
    await flushPromises();
    window.dispatchEvent(new CustomEvent('open-reading-report'));
    await flushPromises();
    const report = wrapper.findComponent(ReadingReportModal);
    expect(
      report
        .props('articles')
        .map((article: Article) => article.id)
        .sort()
    ).toEqual([1, 2]);
    wrapper.unmount();
  });
});

describe('loading more articles', () => {
  it('asks for the same page again after a failure', async () => {
    const pinia = createPinia();
    setActivePinia(pinia);
    const store = useAppStore();
    store.feeds = [feed()];
    const pages: string[] = [];
    let failNext = true;
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        pages.push(new URL(url, 'http://x').searchParams.get('page') ?? '');
        if (failNext) throw new Error('offline');
        return new Response('[]');
      })
    );
    store.page = 1;
    store.hasMore = true;
    store.articles = [{ id: 1, feed_id: 7 } as Article];
    await store.loadMore();
    expect(store.page).toBe(1);
    expect(store.articlesError).toBe('offline');
    expect(store.articles).toHaveLength(1);

    failNext = false;
    await store.retryArticles();
    expect(pages).toEqual(['2', '2']);
    expect(store.articlesError).toBeNull();
  });
});
