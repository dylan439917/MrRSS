import { flushPromises, shallowMount } from '@vue/test-utils';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import en from '@/i18n/locales/en';
import type { Article } from '@/types/models';
import ReadingReportModal from './ReadingReportModal.vue';

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const now = new Date();
const daysAgo = (days: number) => new Date(now.getTime() - days * 86_400_000).toISOString();
const articles = [
  { id: 1, title: 'Old read favorite', published_at: daysAgo(3), is_read: true, is_favorite: true },
  { id: 2, title: 'Today unread', published_at: now.toISOString(), is_read: false },
  { id: 3, title: 'Yesterday unread', published_at: daysAgo(1), is_read: false },
  ...Array.from({ length: 12 }, (_, i) => ({
    id: 10 + i,
    title: `Older ${i}`,
    published_at: daysAgo(5 + i),
    is_read: true,
  })),
] as Article[];

async function render() {
  vi.useFakeTimers();
  const fetcher = vi.fn(
    async (url: string, ..._options: [RequestInit?]) =>
      new Response(JSON.stringify(url === '/api/ai/profiles' ? [] : { sources: [] }))
  );
  vi.stubGlobal('fetch', fetcher);
  const wrapper = shallowMount(ReadingReportModal, {
    props: { articles },
    global: {
      plugins: [createI18n({ legacy: false, locale: 'en', messages: { en } })],
      stubs: { BaseModal: { template: '<div><slot /><slot name="footer" /></div>' } },
    },
  });
  const previewedIds = async () => {
    await vi.advanceTimersByTimeAsync(250);
    await flushPromises();
    const previews = fetcher.mock.calls.filter(([url]) => url.endsWith('/preview'));
    const args = previews[previews.length - 1];
    return JSON.parse(String(args?.[1]?.body));
  };
  return { wrapper, previewedIds };
}

describe('Reading report presets', () => {
  it('picks today, unread, favorites or the latest ten with one click', async () => {
    const { wrapper, previewedIds } = await render();
    try {
      const preset = (name: string) => wrapper.get(`[data-preset="${name}"]`);
      expect(preset('today').text()).toBe('Today 1');
      expect(preset('unread').text()).toBe('Unread 2');
      expect(preset('latest').text()).toBe('Latest 10');

      await preset('today').trigger('click');
      expect((await previewedIds()).article_ids).toEqual([2]);
      await preset('unread').trigger('click');
      expect((await previewedIds()).article_ids).toEqual([2, 3]);
      await preset('favorites').trigger('click');
      expect((await previewedIds()).article_ids).toEqual([1]);
      await preset('latest').trigger('click');
      const latest = (await previewedIds()).article_ids;
      expect(latest).toHaveLength(10);
      expect(latest.slice(0, 3)).toEqual([1, 2, 3]);
      expect(latest).not.toContain(21);
    } finally {
      wrapper.unmount();
    }
  });

  it('fills the focus from a suggestion, which can still be edited', async () => {
    const { wrapper, previewedIds } = await render();
    try {
      const buttons = wrapper.findAll('[data-testid="report-focus-presets"] button');
      expect(buttons.map((button) => button.text())).toEqual([
        'Key points',
        'What to act on',
        'Disagreements',
        'Technical details',
      ]);
      await buttons[1].trigger('click');
      const focus = wrapper.get<HTMLTextAreaElement>('[data-testid="report-focus"]');
      expect(focus.element.value).toBe(en.article.report.focusPresets.actions.text);
      expect((await previewedIds()).focus).toBe(en.article.report.focusPresets.actions.text);
    } finally {
      wrapper.unmount();
    }
  });
});
