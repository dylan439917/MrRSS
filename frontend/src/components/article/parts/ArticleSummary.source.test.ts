import { afterEach, describe, expect, it, vi } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';
import { createI18n } from 'vue-i18n';
import en from '@/i18n/locales/en';
import { useAIProfiles } from '@/composables/ai/useAIProfiles';
import ArticleSummary from './ArticleSummary.vue';

const profiles = [
  { id: 3, name: 'Fast', model: 'small-1', endpoint: '', is_default: true },
  { id: 7, name: 'Careful', model: 'large-2', endpoint: '', is_default: false },
];

function render(summaryResult: Record<string, unknown>) {
  return mount(ArticleSummary, {
    props: {
      summaryProvider: 'ai',
      translationEnabled: false,
      isLoadingSummary: false,
      summaryResult: {
        summary: 'A summary.',
        sentence_count: 1,
        is_too_short: false,
        ...summaryResult,
      },
    },
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages: { en } })] },
  });
}

afterEach(() => {
  useAIProfiles().profiles.value = [];
  vi.unstubAllGlobals();
});

describe('summary source', () => {
  it.each([
    [{ source: 'ai', model: 'small-1' }, 'by AI · small-1'],
    [{ source: 'ai' }, 'by AI'],
    [{ source: 'local' }, 'extracted locally'],
    [{ source: 'rss' }, "the feed's own summary"],
    [{ source: 'saved' }, 'saved earlier'],
    [{ source: 'local', used_fallback: true }, 'extracted locally, AI unavailable'],
  ])('labels %o', async (result, label) => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('[]'))
    );
    const wrapper = render(result);
    await flushPromises();
    expect(wrapper.get('[data-testid="summary-source"]').text()).toBe(label);
    wrapper.unmount();
  });

  it('shows no label for an older server that does not say', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('[]'))
    );
    const wrapper = render({});
    await flushPromises();
    expect(wrapper.find('[data-testid="summary-source"]').exists()).toBe(false);
    wrapper.unmount();
  });
});

describe('regenerating with another profile', () => {
  it('is offered only when AI profiles exist', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response('[]'))
    );
    const wrapper = render({ source: 'local' });
    await flushPromises();
    expect(wrapper.find('[data-testid="summary-regenerate-with"]').exists()).toBe(false);
    wrapper.unmount();
  });

  it('lists every profile with its model and reports the choice', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async () => new Response(JSON.stringify(profiles)))
    );
    const wrapper = render({ source: 'local' });
    await flushPromises();
    let detail: {
      items: { label: string; action: string }[];
      callback: (action: string) => void;
    } | null = null;
    const listener = (event: Event) => (detail = (event as CustomEvent).detail);
    window.addEventListener('open-context-menu', listener);
    await wrapper.get('[data-testid="summary-regenerate-with"]').trigger('click');
    window.removeEventListener('open-context-menu', listener);
    expect(detail!.items.map((item) => item.label)).toEqual([
      'Fast · small-1',
      'Careful · large-2',
    ]);
    detail!.callback('7');
    expect(wrapper.emitted('regenerate-with')).toEqual([[7]]);
    wrapper.unmount();
  });
});
