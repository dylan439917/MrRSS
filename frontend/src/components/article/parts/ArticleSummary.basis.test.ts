import { describe, expect, it, vi } from 'vitest';
import { mount } from '@vue/test-utils';
import ArticleSummary from './ArticleSummary.vue';

vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ locale: { value: 'en' }, t: (key: string) => key }),
}));

const summaryResult = { summary: 'A summary.', sentence_count: 1, is_too_short: false };

describe('ArticleSummary basis note', () => {
  it('states what the summary was made from', () => {
    const wrapper = mount(ArticleSummary, {
      props: {
        summaryResult,
        isLoadingSummary: false,
        translationEnabled: false,
        basisNote: 'Made from the video description only.',
      },
    });
    expect(wrapper.get('.summary-basis').text()).toBe('Made from the video description only.');
  });

  it('shows no note by default', () => {
    const wrapper = mount(ArticleSummary, {
      props: { summaryResult, isLoadingSummary: false, translationEnabled: false },
    });
    expect(wrapper.find('.summary-basis').exists()).toBe(false);
  });
});
