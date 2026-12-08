import { ref, watch, onBeforeUnmount } from 'vue';
import { useAppStore } from '@/stores/app';
import type { Article } from '@/types/models';
import type { ImageGalleryDataReturn } from '../types';
import type { MediaTypeFilter } from '../types';

const ITEMS_PER_PAGE = 30;

/**
 * Composable for managing image gallery data fetching and state
 * @returns Image gallery data state and methods
 */
export function useImageGalleryData(): ImageGalleryDataReturn {
  const store = useAppStore();
  const articles = ref<Article[]>([]);
  const isLoading = ref(false);
  let generation = 0;
  let controller: AbortController | null = null;
  onBeforeUnmount(() => {
    generation++;
    controller?.abort();
  });
  const page = ref(1);
  const hasMore = ref(true);
  const imageCountCache = ref<Map<number, number>>(new Map());

  // Load showOnlyUnread preference from localStorage
  const showOnlyUnread = ref<boolean>(
    localStorage.getItem('imageGalleryShowOnlyUnread') === 'true'
  );
  const savedMediaType = localStorage.getItem('imageGalleryMediaType');
  const mediaType = ref<MediaTypeFilter>(
    savedMediaType === 'images' || savedMediaType === 'videos' ? savedMediaType : 'all'
  );

  // Watch for changes and save to localStorage
  watch(showOnlyUnread, (newValue) => {
    localStorage.setItem('imageGalleryShowOnlyUnread', String(newValue));
  });
  watch(mediaType, (newValue) => {
    localStorage.setItem('imageGalleryMediaType', newValue);
  });

  /**
   * Fetch image gallery articles
   * @param loadMore - Whether to append to existing articles or replace them
   */
  async function fetchImages(loadMore = false): Promise<void> {
    if (isLoading.value && loadMore) return;
    const requestId = ++generation;
    controller?.abort();
    controller = new AbortController();

    // The Pictures view names its feeds; an empty view has nothing to load.
    const viewFeedIds = store.galleryFeedIds();
    if (viewFeedIds !== null && viewFeedIds.length === 0) {
      if (!loadMore) articles.value = [];
      hasMore.value = false;
      isLoading.value = false;
      return;
    }

    isLoading.value = true;
    try {
      // Build URL with query parameters
      let url = `/api/articles/images?page=${page.value}&limit=${ITEMS_PER_PAGE}`;
      url += `&media_type=${mediaType.value}`;
      url += `&sort_order=${store.articleSortOrder || 'newest'}`;

      // Add only_unread filter if enabled, or when the Unread list is open
      if (showOnlyUnread.value || (viewFeedIds !== null && store.currentFilter === 'unread')) {
        url += '&only_unread=true';
      }

      if (viewFeedIds !== null) {
        // The feed list replaces the image-mode, feed and category filters.
        url += `&feed_ids=${viewFeedIds.slice(0, 1000).join(',')}`;
      } else if (store.currentFeedId) {
        // Add feed_id filter if viewing a specific feed
        url += `&feed_id=${store.currentFeedId}`;
      } else if (store.currentCategory !== null) {
        // Add category filter if viewing a specific category
        url += `&category=${encodeURIComponent(store.currentCategory)}`;
      }

      const res = await fetch(url, { signal: controller.signal });
      if (res.ok) {
        const data = await res.json();
        if (requestId !== generation) return;

        // Validate that data is an array
        if (!Array.isArray(data)) {
          console.error('API response is not an array:', data);
          return;
        }

        const newArticles = data;

        if (loadMore) {
          articles.value = [
            ...new Map(
              [...articles.value, ...newArticles].map((article) => [article.id, article])
            ).values(),
          ];
        } else {
          articles.value = newArticles;
        }

        hasMore.value = newArticles.length >= ITEMS_PER_PAGE;

        // Preload image counts for new articles
        newArticles.forEach((article: Article) => {
          if (!imageCountCache.value.has(article.id)) {
            fetchImageCount(article.id);
          }
        });
      }
    } catch (e) {
      console.error('Failed to load images:', e);
    } finally {
      if (requestId === generation) isLoading.value = false;
    }
  }

  /**
   * Fetch image count for an article
   * @param articleId - The article ID to fetch image count for
   */
  async function fetchImageCount(articleId: number): Promise<void> {
    try {
      const res = await fetch(`/api/articles/extract-images?id=${articleId}`);
      if (res.ok) {
        const data = await res.json();
        if (data.images && Array.isArray(data.images)) {
          imageCountCache.value.set(articleId, data.images.length);
        }
      }
    } catch (e) {
      console.error('Failed to fetch image count:', e);
    }
  }

  /**
   * Get image count for an article from cache
   * @param article - The article to get image count for
   * @returns The number of images in the article
   */
  function getImageCount(article: Article): number {
    return imageCountCache.value.get(article.id) || 1;
  }

  /**
   * Refresh the image gallery by resetting and fetching from page 1
   */
  async function refresh(): Promise<void> {
    page.value = 1;
    articles.value = [];
    hasMore.value = true;
    await fetchImages();
  }

  /**
   * Toggle the show only unread filter
   */
  function toggleShowOnlyUnread(): void {
    showOnlyUnread.value = !showOnlyUnread.value;
  }

  function setMediaType(value: MediaTypeFilter): void {
    mediaType.value = value;
  }

  return {
    articles,
    isLoading,
    page,
    hasMore,
    imageCountCache,
    showOnlyUnread,
    mediaType,
    fetchImages,
    fetchImageCount,
    getImageCount,
    refresh,
    toggleShowOnlyUnread,
    setMediaType,
  };
}
