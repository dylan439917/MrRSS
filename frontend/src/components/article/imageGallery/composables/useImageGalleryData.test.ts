import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { useAppStore } from '@/stores/app';
import { useImageGalleryData } from './useImageGalleryData';
import type { Feed } from '@/types/models';

vi.mock('vue-i18n', async (importOriginal) => ({
  ...(await importOriginal<typeof import('vue-i18n')>()),
  useI18n: () => ({ locale: { value: 'en' }, t: (key: string) => key }),
}));

let fetchMock: ReturnType<typeof vi.fn>;

beforeEach(() => {
  localStorage.clear();
  setActivePinia(createPinia());
  fetchMock = vi.fn().mockResolvedValue(new Response('[]'));
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  useAppStore().$dispose();
  vi.unstubAllGlobals();
});

function withGallery() {
  let data!: ReturnType<typeof useImageGalleryData>;
  const wrapper = mount({
    setup() {
      data = useImageGalleryData();
      return {};
    },
    template: '<div />',
  });
  return { data, wrapper };
}

const galleryRequests = () =>
  fetchMock.mock.calls
    .map(([url]) => String(url))
    .filter((url) => url.startsWith('/api/articles/images'))
    .map((url) => new URL(url, 'http://x').searchParams);

describe('useImageGalleryData in the Pictures view', () => {
  it("asks for the view's feeds, and only unread ones in the Unread list", async () => {
    const store = useAppStore();
    store.feeds = [
      { id: 3, url: 'https://e.com/a', title: 'A', category: '', is_image_mode: true },
      { id: 4, url: 'https://e.com/b', title: 'B', category: '' },
    ] as Feed[];
    store.currentView = 'pictures';
    store.currentFilter = 'unread';
    const { data, wrapper } = withGallery();
    await data.fetchImages();
    const params = galleryRequests()[0];
    expect(params.get('feed_ids')).toBe('3');
    expect(params.get('only_unread')).toBe('true');
    expect(params.has('feed_id')).toBe(false);
    wrapper.unmount();
  });

  it('loads nothing for a view without feeds', async () => {
    const store = useAppStore();
    store.feeds = [{ id: 4, url: 'https://e.com/b', title: 'B', category: '' }] as Feed[];
    store.currentView = 'pictures';
    const { data, wrapper } = withGallery();
    data.articles.value = [{ id: 1 } as never];
    await data.fetchImages();
    expect(galleryRequests()).toHaveLength(0);
    expect(data.articles.value).toEqual([]);
    expect(data.hasMore.value).toBe(false);
    expect(data.isLoading.value).toBe(false);
    wrapper.unmount();
  });

  it('keeps the image-mode gallery query outside the Pictures view', async () => {
    const store = useAppStore();
    store.currentFilter = 'imageGallery';
    store.currentFeedId = 7;
    const { data, wrapper } = withGallery();
    await data.fetchImages();
    const params = galleryRequests()[0];
    expect(params.get('feed_id')).toBe('7');
    expect(params.has('feed_ids')).toBe(false);
    wrapper.unmount();
  });
});
