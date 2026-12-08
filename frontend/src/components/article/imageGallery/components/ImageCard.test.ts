import { describe, expect, it, vi } from 'vitest';
import { mount } from '@vue/test-utils';
import ImageCard from './ImageCard.vue';
import type { Article } from '@/types/models';

vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ locale: { value: 'en' }, t: (key: string) => key }),
}));

const article = {
  id: 1,
  feed_id: 1,
  title: 'Photo',
  url: 'https://e.com/p',
  image_url: 'https://img.example/p.jpg',
  published_at: '2026-12-01T00:00:00Z',
  is_read: true,
  is_favorite: false,
} as Article;

describe('ImageCard', () => {
  it('shows a placeholder for a failed image and retries with a new URL', async () => {
    const wrapper = mount(ImageCard, { props: { article, imageCount: 1, showTextOverlay: true } });
    const firstSrc = wrapper.get('img').attributes('src');
    await wrapper.get('img').trigger('error');
    expect(wrapper.find('img[alt="Photo"]').exists()).toBe(false);
    expect(wrapper.text()).toContain('article.social.imageFailed');

    await wrapper.get('[role="status"] button').trigger('click');
    expect(wrapper.emitted('click')).toBeUndefined();
    const retrySrc = wrapper.get('img').attributes('src');
    expect(retrySrc).not.toBe(firstSrc);
    expect(retrySrc).toContain('mrrss_retry=1');
  });

  it('names the favorite button', () => {
    const wrapper = mount(ImageCard, { props: { article, imageCount: 1, showTextOverlay: true } });
    const button = wrapper.get('button[aria-pressed]');
    expect(button.attributes('aria-label')).toBe('article.action.addToFavorite');
  });
});
