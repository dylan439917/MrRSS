import { beforeEach, describe, expect, it, vi } from 'vitest';
import { mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import VideoCardItem from './VideoCardItem.vue';
import type { Article } from '@/types/models';

vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ locale: { value: 'en' }, t: (key: string) => key }),
}));
vi.mock('@/utils/mediaProxy', () => ({
  isMediaCacheEnabled: () => Promise.resolve(false),
  getProxiedMediaUrl: (url: string) => url,
}));

const base = {
  id: 1,
  feed_id: 1,
  title: 'A walkthrough',
  url: 'https://www.youtube.com/watch?v=abcdefghijk',
  published_at: '2026-12-01T00:00:00Z',
  is_read: false,
  is_favorite: false,
  is_read_later: false,
} as Article;

beforeEach(() => setActivePinia(createPinia()));

describe('VideoCardItem', () => {
  it("uses YouTube's thumbnail when the feed gives none", () => {
    const wrapper = mount(VideoCardItem, {
      props: { article: { ...base, video_url: 'https://www.youtube.com/watch?v=abcdefghijk' } },
    });
    expect(wrapper.get('.video-card__thumb > img').attributes('src')).toContain('abcdefghijk');
    expect(wrapper.text()).toContain('YouTube');
  });

  it('shows the excerpt unless it repeats the title', () => {
    const withText = mount(VideoCardItem, {
      props: { article: { ...base, original_summary: '<p>In this video we build a reader.</p>' } },
    });
    expect(withText.get('.video-card__excerpt').text()).toBe('In this video we build a reader.');
    const repeat = mount(VideoCardItem, {
      props: { article: { ...base, original_summary: '<p>A walkthrough</p>' } },
    });
    expect(repeat.find('.video-card__excerpt').exists()).toBe(false);
  });

  it('retries a failed thumbnail with a new URL', async () => {
    const wrapper = mount(VideoCardItem, {
      props: { article: { ...base, image_url: 'https://img.example/t.jpg' } },
    });
    await wrapper.get('.video-card__thumb > img').trigger('error');
    expect(wrapper.find('.video-card__thumb > img').exists()).toBe(false);
    await wrapper.get('.video-card__retry').trigger('click');
    expect(wrapper.emitted('click')).toBeUndefined();
    expect(wrapper.get('.video-card__thumb > img').attributes('src')).toBe(
      'https://img.example/t.jpg?mrrss_retry=1'
    );
  });

  it('emits actions without opening the video', async () => {
    const wrapper = mount(VideoCardItem, { props: { article: base } });
    await wrapper.get('.video-card__quick button').trigger('click');
    expect(wrapper.emitted('action')?.[0]).toEqual(['toggleFavorite']);
    expect(wrapper.emitted('click')).toBeUndefined();
  });

  it('shows the duration when the feed states it', () => {
    const timed = mount(VideoCardItem, {
      props: { article: { ...base, image_url: 'https://img.example/t.jpg', duration: 3723 } },
    });
    expect(timed.get('.video-card__duration').text()).toBe('1:02:03');
    const untimed = mount(VideoCardItem, {
      props: { article: { ...base, image_url: 'https://img.example/t.jpg' } },
    });
    expect(untimed.find('.video-card__duration').exists()).toBe(false);
  });
});
