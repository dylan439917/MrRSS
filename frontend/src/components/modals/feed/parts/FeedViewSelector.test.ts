import { afterEach, describe, expect, it } from 'vitest';
import { mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createI18n } from 'vue-i18n';
import en from '@/i18n/locales/en';
import { useAppStore } from '@/stores/app';
import BaseSelect from '@/components/common/BaseSelect.vue';
import FeedViewSelector from './FeedViewSelector.vue';

afterEach(() => useAppStore().$dispose());

function render(props: Record<string, unknown>) {
  const pinia = createPinia();
  setActivePinia(pinia);
  return mount(FeedViewSelector, {
    props: { modelValue: 'auto', url: '', ...props },
    global: { plugins: [pinia, createI18n({ legacy: false, locale: 'en', messages: { en } })] },
  });
}

const autoLabel = (wrapper: ReturnType<typeof render>) =>
  (wrapper.findComponent(BaseSelect).props('options') as { value: string; label: string }[])[0]
    .label;

describe('FeedViewSelector', () => {
  it('names the guessed view and why, from the address', () => {
    const wrapper = render({ url: 'https://www.youtube.com/feeds/videos.xml?channel_id=x' });
    expect(autoLabel(wrapper)).toBe(`Automatic (${en.sidebar.view.videos})`);
    expect(wrapper.get('[data-testid="feed-view-reason"]').text()).toBe(
      en.sidebar.view.source.address
    );
  });

  it('follows the multimedia switch', async () => {
    const wrapper = render({ url: 'https://example.com/feed' });
    expect(autoLabel(wrapper)).toBe(`Automatic (${en.sidebar.view.articles})`);
    await wrapper.setProps({ isImageMode: true });
    expect(autoLabel(wrapper)).toBe(`Automatic (${en.sidebar.view.pictures})`);
  });

  it('hides the reason for a manual choice and reports changes', async () => {
    const wrapper = render({ modelValue: 'social', url: 'https://example.com/feed' });
    expect(wrapper.find('[data-testid="feed-view-reason"]').exists()).toBe(false);
    wrapper.findComponent(BaseSelect).vm.$emit('update:modelValue', 'audio');
    expect(wrapper.emitted('update:modelValue')).toEqual([['audio']]);
  });
});
