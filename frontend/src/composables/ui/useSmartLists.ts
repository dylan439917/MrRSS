import { computed, onMounted, onUnmounted, ref, type Component } from 'vue';
import { useI18n } from 'vue-i18n';
import {
  PhClockCountdown,
  PhImages,
  PhListDashes,
  PhSquaresFour,
  PhStar,
  PhTray,
} from '@phosphor-icons/vue';
import { useAppStore, type Filter } from '@/stores/app';
import { useArticleFilter } from '@/composables/article/useArticleFilter';
import type { KeyboardShortcuts } from '@/composables/ui/shortcutBindings';

export type SmartListFilter = Exclude<Filter, ''>;

export interface SmartListItem {
  id: SmartListFilter;
  icon: Component;
  activeIcon?: Component;
  label: string;
  shortcut?: (keyof KeyboardShortcuts)[];
}

/**
 * Smart lists (All, Unread, Favorites, Read Later, Gallery) shared by the
 * collapsed activity bar and the expanded sidebar.
 */
export function useSmartLists() {
  const store = useAppStore();
  const { t } = useI18n();
  const { clearAllFilters } = useArticleFilter();
  const imageGalleryEnabled = ref(false);

  const items = computed<SmartListItem[]>(() => {
    const list: SmartListItem[] = [
      {
        id: 'all',
        icon: PhListDashes,
        activeIcon: PhSquaresFour,
        label: t('sidebar.activity.allArticles'),
        shortcut: ['goToAllArticles'],
      },
      {
        id: 'unread',
        icon: PhTray,
        label: t('sidebar.feedList.unread'),
        shortcut: ['goToUnread', 'toggleUnreadFilter'],
      },
      {
        id: 'favorites',
        icon: PhStar,
        label: t('sidebar.activity.favorites'),
        shortcut: ['goToFavorites', 'toggleFavoritesFilter'],
      },
      {
        id: 'readLater',
        icon: PhClockCountdown,
        label: t('sidebar.activity.readLater'),
        shortcut: ['goToReadLater', 'toggleReadLaterFilter'],
      },
    ];
    if (imageGalleryEnabled.value) {
      list.push({ id: 'imageGallery', icon: PhImages, label: t('sidebar.activity.imageGallery') });
    }
    return list;
  });

  function isActive(id: SmartListFilter): boolean {
    return store.currentFilter === id;
  }

  function select(id: SmartListFilter): void {
    // Saved filters are replaced by the list the user picked.
    clearAllFilters();
    void store.setFilter(id);
  }

  async function loadImageGallerySetting(): Promise<void> {
    try {
      const res = await fetch('/api/settings');
      if (res.ok) {
        const data = await res.json();
        imageGalleryEnabled.value = data.image_gallery_enabled === 'true';
      }
    } catch (e) {
      console.error('Failed to load settings:', e);
    }
  }

  function onGallerySettingChanged(e: Event): void {
    imageGalleryEnabled.value = Boolean((e as CustomEvent).detail?.enabled);
  }

  onMounted(() => {
    void loadImageGallerySetting();
    window.addEventListener('image-gallery-setting-changed', onGallerySettingChanged);
  });
  onUnmounted(() => {
    window.removeEventListener('image-gallery-setting-changed', onGallerySettingChanged);
  });

  return { items, isActive, select, imageGalleryEnabled };
}
