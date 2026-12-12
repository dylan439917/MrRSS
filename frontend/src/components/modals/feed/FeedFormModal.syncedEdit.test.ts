import { afterEach, describe, expect, it, vi } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createI18n } from 'vue-i18n';
import en from '@/i18n/locales/en';
import type { Feed } from '@/types/models';
import FeedFormModal from './FeedFormModal.vue';
import CategorySelector from './parts/CategorySelector.vue';
import { setSettingsFromRawData } from '@/composables/core/useSettings';
import SidebarFeed from '@/components/sidebar/SidebarFeed.vue';

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

const syncedFeed = {
  id: 9,
  title: 'Blog',
  url: 'https://blog.example/rss',
  category: 'News (FreshRSS)',
  is_freshrss_source: true,
  sync_provider: 'freshrss',
  freshrss_stream_id: 'feed/3',
  sync_state: 'synced',
} as Feed;

function i18n() {
  return createI18n({ legacy: false, locale: 'en', messages: { en } });
}

function mountEdit(
  update: (body: Record<string, unknown>) => Response,
  categories = () =>
    json([
      { id: 'user/-/label/News', name: 'News' },
      { id: 'user/-/label/Tech', name: 'Tech' },
    ]),
  feed: Feed = syncedFeed
) {
  const sent: Record<string, unknown>[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url === '/api/reader/accounts')
        return json([
          { id: 'freshrss', kind: 'freshrss', name: 'reader @ rss.example', can_subscribe: true },
          { id: 'local', kind: 'local', name: 'MrRSS', can_subscribe: true },
        ]);
      if (url.startsWith('/api/reader/categories')) return categories();
      if (url === '/api/feeds/update') {
        const body = JSON.parse(String(init?.body));
        sent.push(body);
        return update(body);
      }
      return json({});
    })
  );
  const pinia = createPinia();
  setActivePinia(pinia);
  const wrapper = mount(FeedFormModal, {
    props: { mode: 'edit', feed },
    attachTo: document.body,
    global: { plugins: [pinia, i18n()], stubs: { teleport: true, transition: false } },
  });
  return { wrapper, sent };
}

async function save(wrapper: ReturnType<typeof mountEdit>['wrapper']) {
  const button = wrapper.findAll('button').find((b) => b.text() === 'Save and sync to FreshRSS');
  expect(button, 'the save button names the account').toBeTruthy();
  await button!.trigger('click');
  await flushPromises();
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  document.body.innerHTML = '';
});

describe('editing a FreshRSS feed', () => {
  it('locks the address and offers the server categories under their server names', async () => {
    const { wrapper } = mountEdit(() => json({ sync_state: 'synced' }));
    await flushPromises();
    const url = wrapper.get('input[inputmode="url"]');
    expect(url.attributes('readonly')).toBeDefined();
    expect(wrapper.get('[data-testid="remote-url-note"]').text()).toContain('cannot change');
    const categories = wrapper.getComponent(CategorySelector);
    expect(categories.props('existingCategories')).toEqual(['News', 'Tech']);
    // The local name carries an account suffix; the server name is shown.
    expect(categories.props('categorySelection')).toBe('News');
    expect(wrapper.find('[role="tablist"]').exists()).toBe(false);
    wrapper.unmount();
  });

  it('masks an access key in the locked address but keeps the real one', async () => {
    const keyed = 'https://hub.example:8444/twitter/user/x?key=s3cret';
    const { wrapper, sent } = mountEdit(() => json({ sync_state: 'synced' }), undefined, {
      ...syncedFeed,
      url: keyed,
    });
    await flushPromises();
    const input = wrapper.get<HTMLInputElement>('input[inputmode="url"]');
    expect(input.element.value).toBe('https://hub.example:8444/twitter/user/x?key=***');
    expect(wrapper.html()).not.toContain('s3cret');
    await save(wrapper);
    expect(sent[0]).toMatchObject({ url: keyed });
    wrapper.unmount();
  });

  it('shows a feed in the server default category under the default choice', async () => {
    const { wrapper } = mountEdit(() => json({ sync_state: 'synced' }), undefined, {
      ...syncedFeed,
      category: '未分类',
      in_default_category: true,
    });
    await flushPromises();
    expect(wrapper.getComponent(CategorySelector).props('categorySelection')).toBe('');
    wrapper.unmount();
  });

  it('saves and reports what the server confirmed', async () => {
    const toast = vi.spyOn(window, 'showToast');
    const { wrapper, sent } = mountEdit(() =>
      json({ sync_state: 'pending', reason: 'unreachable' })
    );
    await flushPromises();
    await wrapper.get('.feed-title-field input').setValue('Engineering');
    wrapper.getComponent(CategorySelector).vm.$emit('handle-category-change', 'Tech');
    await save(wrapper);
    expect(sent[0]).toMatchObject({
      id: 9,
      title: 'Engineering',
      category: 'Tech',
      url: 'https://blog.example/rss',
    });
    expect(toast).toHaveBeenCalledWith(
      'Saved here. It is sent to FreshRSS once FreshRSS can be reached.',
      'info'
    );
    expect(wrapper.emitted('updated')).toHaveLength(1);
    wrapper.unmount();
  });

  it('says edits are kept locally when FreshRSS cannot be reached', async () => {
    const { wrapper } = mountEdit(
      () => json({ sync_state: 'pending', reason: 'unreachable' }),
      () => json({ success: false, reason: 'unreachable', message: 'x' }, 502)
    );
    await flushPromises();
    const status = wrapper.get('[data-testid="remote-categories-status"]').text();
    expect(status).toContain('Could not read the FreshRSS categories.');
    expect(status).toContain('saved here first');
    expect(status).not.toMatch(/nothing was added/i);
    // The current category stays selectable while offline.
    expect(wrapper.getComponent(CategorySelector).props('categorySelection')).toBe('News');
    wrapper.unmount();
  });

  it('explains a refusal without claiming success', async () => {
    const toast = vi.spyOn(window, 'showToast');
    const { wrapper } = mountEdit(() =>
      json({ success: false, reason: 'url_change_unsupported', message: 'x' }, 409)
    );
    await flushPromises();
    await save(wrapper);
    expect(wrapper.get('[role="alert"]').text()).toContain(
      'cannot change a subscription’s address'
    );
    expect(wrapper.emitted('updated')).toBeUndefined();
    expect(toast).not.toHaveBeenCalled();
    wrapper.unmount();
  });
});

describe('sync state in the sidebar', () => {
  function row(feed: Partial<Feed>) {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => json({}))
    );
    const pinia = createPinia();
    setActivePinia(pinia);
    return mount(SidebarFeed, {
      props: { feed: { ...syncedFeed, ...feed } as Feed, isActive: false, unreadCount: 0 },
      global: { plugins: [pinia, i18n()] },
    });
  }

  it.each([
    [{ sync_state: 'pending' }, 'pending', 'Waiting to sync to FreshRSS'],
    [
      { sync_state: 'failed', sync_error: 'rejected' },
      'failed',
      'Sync to FreshRSS failed. FreshRSS refused the change.',
    ],
    [
      { remote_state: 'removed', sync_state: 'pending' },
      'removed',
      'Unsubscribed on FreshRSS; its articles stay on this device',
    ],
    [{ remote_state: 'hidden' }, 'hidden', 'Hidden on FreshRSS'],
    [
      { sync_state: 'failed', sync_error: 'changed_elsewhere' },
      'failed',
      'Sync to FreshRSS failed. It was changed on another device or in the FreshRSS web interface, so the FreshRSS values are shown. “Retry sync” puts back your change from MrRSS; “Discard local change” keeps the current values.',
    ],
  ] as const)('shows %o', (feed, kind, label) => {
    const wrapper = row(feed);
    const state = wrapper.get('[data-sync-state]');
    expect(state.attributes('data-sync-state')).toBe(kind);
    expect(state.attributes('aria-label')).toBe(label);
    wrapper.unmount();
  });

  it('shows nothing for synced and local feeds', () => {
    for (const feed of [
      { sync_state: 'synced' },
      { is_freshrss_source: false, sync_state: undefined },
    ] as Partial<Feed>[]) {
      const wrapper = row(feed);
      expect(wrapper.find('[data-sync-state]').exists()).toBe(false);
      wrapper.unmount();
    }
  });

  it('marks feeds on the configured RSSHub instance as RSSHub feeds', () => {
    setSettingsFromRawData({ rsshub_endpoint: 'https://hub.example:8444' });
    const hub = row({ url: 'https://hub.example:8444/twitter/user/x?key=k' });
    expect(hub.find('img[alt="RSSHub"]').exists()).toBe(true);
    hub.unmount();
    const other = row({ url: 'https://blog.example/rss' });
    expect(other.find('img[alt="RSSHub"]').exists()).toBe(false);
    other.unmount();
  });
});
