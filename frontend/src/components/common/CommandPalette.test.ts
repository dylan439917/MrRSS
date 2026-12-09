import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { defineComponent, h } from 'vue';
import CommandPalette from './CommandPalette.vue';
import { useAppStore } from '@/stores/app';
import { useKeyboardShortcuts } from '@/composables/ui/useKeyboardShortcuts';
import { shortcuts } from '@/composables/ui/shortcutBindings';
import type { Feed } from '@/types/models';

vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({
    locale: { value: 'en' },
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key}:${Object.values(params).join(',')}` : key,
  }),
}));

let fetchMock: ReturnType<typeof vi.fn>;

beforeEach(() => {
  localStorage.clear();
  setActivePinia(createPinia());
  fetchMock = vi.fn().mockResolvedValue(new Response('[]'));
  vi.stubGlobal('fetch', fetchMock);
  document.body.innerHTML = '';
});

afterEach(() => {
  useAppStore().$dispose();
  vi.unstubAllGlobals();
});

async function openPalette() {
  const wrapper = mount(CommandPalette, { attachTo: document.body });
  window.dispatchEvent(new CustomEvent('toggle-command-palette'));
  await flushPromises();
  const input = document.querySelector<HTMLInputElement>('[role="combobox"]')!;
  return { wrapper, input };
}

const options = () =>
  Array.from(document.querySelectorAll('[role="option"]')).map((el) => el.textContent?.trim());

async function type(input: HTMLInputElement, text: string) {
  input.value = text;
  input.dispatchEvent(new Event('input'));
  await flushPromises();
}

function key(target: Element, name: string, init: KeyboardEventInit = {}) {
  target.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true, ...init }));
}

describe('CommandPalette', () => {
  it('opens on request, focuses its input and closes with Escape', async () => {
    const { wrapper, input } = await openPalette();
    expect(document.activeElement).toBe(input);
    expect(options().length).toBeGreaterThan(5);
    key(input, 'Escape');
    await flushPromises();
    expect(document.querySelector('[role="dialog"]')).toBeNull();
    wrapper.unmount();
  });

  it('offers feeds only for a query and runs the chosen command', async () => {
    const store = useAppStore();
    store.feeds = [
      { id: 4, title: 'The Verge', url: 'https://theverge.com/rss', category: 'Tech' },
    ] as Feed[];
    const { wrapper, input } = await openPalette();
    expect(options().some((text) => text?.includes('The Verge'))).toBe(false);

    await type(input, 'verge');
    expect(options()[0]).toContain('The Verge');
    // The last row searches articles for the text.
    expect(options()[options().length - 1]).toContain('commandPalette.searchArticles:verge');
    key(input, 'Enter');
    await flushPromises();
    expect(store.currentFeedId).toBe(4);
    expect(document.querySelector('[role="dialog"]')).toBeNull();
    wrapper.unmount();
  });

  it('moves with the arrow keys and remembers recent commands', async () => {
    const store = useAppStore();
    const { wrapper, input } = await openPalette();
    await type(input, 'goToView');
    const first = document.querySelector('[aria-selected="true"]')!;
    key(input, 'ArrowDown');
    await flushPromises();
    const second = document.querySelector('[aria-selected="true"]')!;
    expect(second).not.toBe(first);
    expect(input.getAttribute('aria-activedescendant')).toBe(second.id);
    key(input, 'ArrowUp');
    await flushPromises();
    expect(input.getAttribute('aria-activedescendant')).toBe(first.id);

    await type(input, 'sidebar.view.articles');
    key(input, 'Enter');
    await flushPromises();
    expect(store.currentView).toBe('articles');
    expect(JSON.parse(localStorage.getItem('commandPaletteRecent')!)).toEqual(['view:articles']);
    wrapper.unmount();

    const again = await openPalette();
    expect(document.querySelector('.palette__heading')?.textContent).toContain(
      'commandPalette.groups.recent'
    );
    expect(options()[0]).toContain('sidebar.view.articles');
    again.wrapper.unmount();
  });

  it('hands a search query to the article search bar', async () => {
    const received = vi.fn();
    window.addEventListener('search-articles', (e) => received((e as CustomEvent).detail));
    const { wrapper, input } = await openPalette();
    await type(input, 'quantum computing');
    key(input, 'End');
    // End moves within the text once there is a query; go to the last row instead.
    for (let i = 0; i < options().length - 1; i++) key(input, 'ArrowDown');
    key(input, 'Enter');
    await new Promise((resolve) => setTimeout(resolve, 5));
    expect(received).toHaveBeenCalledWith({ query: 'quantum computing' });
    wrapper.unmount();
  });

  it('opens the reading report from words like "brief", leaving the gallery first', async () => {
    const opened = vi.fn();
    window.addEventListener('open-reading-report', opened);
    const store = useAppStore();
    store.currentFilter = 'imageGallery';
    const { wrapper, input } = await openPalette();
    await type(input, 'brief');
    expect(options()[0]).toContain('article.report.paletteCommand');
    key(input, 'Enter');
    await new Promise((resolve) => setTimeout(resolve, 5));
    window.removeEventListener('open-reading-report', opened);
    expect(store.currentFilter).toBe('all');
    expect(opened).toHaveBeenCalledTimes(1);
    wrapper.unmount();
  });
});

describe('command palette shortcut', () => {
  const Host = defineComponent({
    setup() {
      useKeyboardShortcuts({
        onOpenSettings: () => {},
        onAddFeed: () => {},
        onMarkAllRead: () => {},
      } as never);
      return () => h('input', { 'data-test': 'field' });
    },
  });

  it('opens from inside a text field and runs actions by name', async () => {
    const host = mount(Host, { attachTo: document.body });
    const toggled = vi.fn();
    window.addEventListener('toggle-command-palette', toggled);
    const [mod, ...rest] = shortcuts.value.commandPalette.split('+').reverse();
    const init = { metaKey: rest.includes('Meta'), ctrlKey: rest.includes('Ctrl') };
    key(host.get('input').element, mod, init);
    expect(toggled).toHaveBeenCalledTimes(1);
    window.removeEventListener('toggle-command-palette', toggled);

    const store = useAppStore();
    const setFilter = vi.spyOn(store, 'setFilter');
    window.dispatchEvent(
      new CustomEvent('run-shortcut-action', { detail: { action: 'goToFavorites' } })
    );
    expect(setFilter).toHaveBeenCalledWith('favorites');
    host.unmount();
  });
});
