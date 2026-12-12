import { afterEach, describe, expect, it, vi } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createI18n } from 'vue-i18n';
import en from '@/i18n/locales/en';
import { useAppStore } from '@/stores/app';
import type { Feed } from '@/types/models';
import FeedFormModal from './FeedFormModal.vue';
import BaseSelect from '@/components/common/BaseSelect.vue';
import AccountSelector from './parts/AccountSelector.vue';
import CategorySelector from './parts/CategorySelector.vue';

type Handler = (url: string, init?: RequestInit) => Response | Promise<Response>;

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

const accounts = [
  { id: 'freshrss', kind: 'freshrss', name: 'reader @ rss.example', can_subscribe: true },
  { id: 'local', kind: 'local', name: 'MrRSS', can_subscribe: true },
  { id: 'miniflux', kind: 'miniflux', name: 'me @ mini.example', can_subscribe: false },
];

function setup(subscribe: Handler, accountList = accounts) {
  const calls: { url: string; body?: unknown }[] = [];
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    calls.push({ url, body: init?.body ? JSON.parse(String(init.body)) : undefined });
    if (url === '/api/reader/accounts') return json(accountList);
    if (url.startsWith('/api/reader/categories')) {
      return json([
        { id: 'user/-/label/News', name: 'News' },
        { id: 'user/-/label/未分类', name: '未分类', default: true },
      ]);
    }
    if (url === '/api/reader/subscriptions') return subscribe(url, init);
    if (url === '/api/settings') return json({});
    return json([]);
  });
  vi.stubGlobal('fetch', fetchMock);
  const pinia = createPinia();
  setActivePinia(pinia);
  const wrapper = mount(FeedFormModal, {
    props: { mode: 'add' },
    attachTo: document.body,
    global: {
      plugins: [pinia, createI18n({ legacy: false, locale: 'en', messages: { en } })],
      stubs: { teleport: true, transition: false },
    },
  });
  // The store needs a component context to start.
  useAppStore().feeds = [
    { id: 1, title: 'Local', url: 'https://l.example/rss', category: 'Local only' } as Feed,
  ];
  return { wrapper, calls };
}

async function fillAndSubmit(wrapper: ReturnType<typeof setup>['wrapper'], url: string) {
  await wrapper.get('input[inputmode="url"]').setValue(url);
  const submit = wrapper.findAll('button').find((b) => b.text() === 'Add to FreshRSS');
  expect(submit, 'the submit button names the account').toBeTruthy();
  await submit!.trigger('click');
  await flushPromises();
}

afterEach(() => {
  vi.unstubAllGlobals();
  document.body.innerHTML = '';
});

describe('adding a subscription to a reader account', () => {
  it('defaults to FreshRSS and offers its categories, not local ones', async () => {
    const { wrapper } = setup(() => json({}));
    await flushPromises();
    const account = wrapper.getComponent(AccountSelector);
    expect(account.props('modelValue')).toBe('freshrss');
    const options = account.getComponent(BaseSelect).props('options') as {
      label: string;
      disabled?: boolean;
    }[];
    expect(options.map((o) => o.label)).toEqual([
      'FreshRSS · reader @ rss.example',
      'MrRSS (this device)',
      'Miniflux · me @ mini.example (not supported yet)',
    ]);
    expect(options[2].disabled).toBe(true);

    const categories = wrapper.getComponent(CategorySelector);
    // The default category ("未分类" on a Chinese server) is the default
    // choice, not a second entry.
    expect(categories.props('existingCategories')).toEqual(['News']);
    expect(categories.props('defaultLabel')).toBe('FreshRSS default category');
    // Scripts, XPath and email depend on local fetching.
    expect(wrapper.find('[role="tablist"]').exists()).toBe(false);
    wrapper.unmount();
  });

  it('sends the subscription to the account and reports what the server confirmed', async () => {
    const toast = vi.spyOn(window, 'showToast');
    const { wrapper, calls } = setup(() =>
      json({
        remote_id: 'feed/5',
        local_feed_id: 42,
        title: 'My blog',
        url: 'https://b.example/rss',
        category: 'News',
        articles_loaded: 3,
      })
    );
    await flushPromises();
    wrapper.getComponent(CategorySelector).vm.$emit('handle-category-change', 'News');
    await fillAndSubmit(wrapper, 'https://b.example/rss');
    const request = calls.find((c) => c.url === '/api/reader/subscriptions');
    expect(request?.body).toEqual({
      account: 'freshrss',
      url: 'https://b.example/rss',
      title: '',
      category: 'News',
    });
    expect(wrapper.emitted('added')).toEqual([[42]]);
    expect(toast).toHaveBeenCalledWith('Added to FreshRSS: My blog (News)', 'success');
    wrapper.unmount();
  });

  it('shows why the server refused and claims no success', async () => {
    const toast = vi.spyOn(window, 'showToast');
    const { wrapper } = setup(() =>
      json({ success: false, reason: 'rejected', message: 'x' }, 502)
    );
    await flushPromises();
    await fillAndSubmit(wrapper, 'https://down.example/rss');
    expect(wrapper.emitted('added')).toBeUndefined();
    expect(toast).not.toHaveBeenCalled();
    expect(wrapper.get('[role="alert"]').text()).toContain('FreshRSS rejected the feed');
    wrapper.unmount();
  });

  it('sends RSSHub routes to the account and says how they are stored', async () => {
    const { wrapper, calls } = setup(() =>
      json({ remote_id: 'feed/9', local_feed_id: 9, title: 'X', category: '', articles_loaded: 1 })
    );
    await flushPromises();
    await wrapper.get('input[inputmode="url"]').setValue('rsshub://twitter/user/example');
    expect(wrapper.get('[data-testid="remote-rsshub-note"]').text()).toContain(
      'access key included'
    );
    await fillAndSubmit(wrapper, 'rsshub://twitter/user/example');
    const request = calls.find((c) => c.url === '/api/reader/subscriptions');
    expect(request?.body).toMatchObject({ url: 'rsshub://twitter/user/example' });
    expect(wrapper.emitted('added')).toEqual([[9]]);
    wrapper.unmount();
  });

  it.each([
    ['rsshub_denied', 'RSSHub refused the access key'],
    ['rsshub_route_not_found', 'or the access key is wrong'],
    ['rsshub_disabled', 'Turn on RSSHub'],
  ])('explains %s', async (reason, text) => {
    const { wrapper } = setup(() => json({ success: false, reason, message: 'x' }, 400));
    await flushPromises();
    await fillAndSubmit(wrapper, 'rsshub://twitter/user/example');
    expect(wrapper.get('[role="alert"]').text()).toContain(text);
    expect(wrapper.emitted('added')).toBeUndefined();
    wrapper.unmount();
  });

  it('opens the existing subscription for a duplicate', async () => {
    const { wrapper } = setup(() =>
      json(
        {
          existing_remote_id: 'feed/4',
          existing_local_feed_id: 7,
          title: 'Blog',
          url: 'x',
          category: '',
        },
        409
      )
    );
    await flushPromises();
    await fillAndSubmit(wrapper, 'https://b.example/rss');
    expect(wrapper.emitted('added')).toEqual([[7]]);
    wrapper.unmount();
  });

  it('switching to the local library restores local categories and sources', async () => {
    const { wrapper } = setup(() => json({}));
    await flushPromises();
    wrapper.getComponent(CategorySelector).vm.$emit('handle-category-change', 'News');
    wrapper.getComponent(AccountSelector).vm.$emit('update:modelValue', 'local');
    await flushPromises();
    const categories = wrapper.getComponent(CategorySelector);
    expect(categories.props('existingCategories')).toEqual(['Local only']);
    expect(categories.props('categorySelection')).toBe('');
    expect(wrapper.find('[role="tablist"]').exists()).toBe(true);
    wrapper.unmount();
  });

  it('shows no account choice when no reader account is connected', async () => {
    const { wrapper } = setup(() => json({}), [accounts[1]]);
    await flushPromises();
    expect(wrapper.findComponent(AccountSelector).exists()).toBe(false);
    expect(wrapper.findAll('button').some((b) => b.text() === 'Add Subscription')).toBe(true);
    wrapper.unmount();
  });
});
