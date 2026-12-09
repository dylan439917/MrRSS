<script setup lang="ts">
import { withShortcut } from '@/composables/ui/shortcutBindings';
import { useAppStore, type ArticleSortOrder } from '@/stores/app';
import { useI18n } from 'vue-i18n';
import { ref, computed, onMounted, onBeforeUnmount, watch, nextTick, useId, useTemplateRef, type Ref } from 'vue';
import {
  PhArrowClockwise,
  PhList,
  PhSpinner,
  PhTrash,
  PhCheckCircle,
  PhCircle,
  PhClock,
  PhLightning,
  PhStar,
  PhCheckSquare,
  PhSquare,
  PhX,
  PhArticle,
  PhSparkle,
  PhClockCountdown,
  PhEnvelopeOpen,
  PhEnvelopeSimple,
  PhMagnifyingGlass,
  PhRssSimple,
  PhWarningCircle,
} from '@phosphor-icons/vue';
import ArticleFilterModal from '../modals/filter/ArticleFilterModal.vue';
import ArticleListMoreMenu from './ArticleListMoreMenu.vue';
import StatusPanel from '@/components/common/StatusPanel.vue';
import ListSkeleton from '@/components/common/ListSkeleton.vue';
import { runShortcutAction } from '@/composables/commands/usePaletteCommands';
import TranslationQueueStatus from './parts/TranslationQueueStatus.vue';
import ReadingReportModal from './ReadingReportModal.vue';
import {
  articleGroupStarts,
  orderGroupedArticles,
  parseArticleGroupBy,
} from '@/utils/articleGrouping';
import { formatCalendarDate } from '@/utils/date';
import ArticleItem from './ArticleItem.vue';
import SocialPostItem from './SocialPostItem.vue';
import VideoCardItem from './VideoCardItem.vue';
import PodcastEpisodeItem from './PodcastEpisodeItem.vue';
import { usePlayerStore } from '@/stores/player';
import ImageViewer from '../common/ImageViewer.vue';
import ArticleCardItem from './ArticleCardItem.vue';
import ArticleTableRow from './ArticleTableRow.vue';
import { parseArticleTableColumns } from '@/utils/articleTable';
import { loadArticleContent, invalidateArticleContent } from '@/utils/articleContentCache';
import ArticleDetailModal from './ArticleDetailModal.vue';
import ArticleSearchBar from './ArticleSearchBar.vue';
import { useArticleTranslation } from '@/composables/article/useArticleTranslation';
import { useArticleFilter } from '@/composables/article/useArticleFilter';
import { useArticleActions } from '@/composables/article/useArticleActions';
import { useArticleSelectionMenu } from '@/composables/article/useArticleSelectionMenu';
import { useArticleListTransition } from '@/composables/article/useArticleListTransition';
import { useArticleListWindow } from '@/composables/article/useArticleListWindow';
import { useArticleListScrollReset } from '@/composables/article/useArticleListScrollReset';
import { useShowPreviewImages } from '@/composables/ui/useShowPreviewImages';
import { useSettings } from '@/composables/core/useSettings';
import { parseSettingsData } from '@/composables/core/useSettings.generated';
import { openInBrowser } from '@/utils/browser';
import { proxyImagesInHtml, isMediaCacheEnabled } from '@/utils/mediaProxy';
import type { Article } from '@/types/models';

const store = useAppStore();
const { t, locale } = useI18n();
const { settings } = useSettings();

const listRef: Ref<HTMLDivElement | null> = ref(null);
const defaultViewMode = ref<'original' | 'rendered' | 'external'>('original');
const showFilterModal = ref(false);
const reportArticles = ref<Article[] | null>(null);
const isRefreshing = ref(false);
const savedScrollTop = ref(0);
const showRefreshTooltip = ref(false);
const refreshTooltipId = useId();
// Track articles that should be temporarily kept in list even if read
const temporarilyKeepArticles = ref<Set<number>>(new Set());
const selectionMode = ref(false);
const selectedArticleIds = ref<Set<number>>(new Set());
let selectionAnchor: number | null = null;
const isApplyingSelection = ref(false);
const isMarkingAllRead = ref(false);
// Flag to control when scroll position should be restored
const shouldRestoreScroll = ref(false);
const pendingFeedArticleId = ref<number | null>(null);
const scrollReadElements = new Map<number, Element>();
const scrollReadSeen = new Set<number>();
const scrollReadPending = new Set<number>();
let scrollReadObserver: IntersectionObserver | null = null;
let scrollReadGeneration = 0;

// Card mode modal state
const showCardModal = ref(false);
const cardModalArticle = ref<Article | null>(null);
const cardModalContent = ref('');
const isCardModalLoading = ref(false);
const recentlyClosedCardId = ref<number | null>(null);
let cardHighlightTimer: ReturnType<typeof setTimeout> | null = null;

// Track if user has scrolled to bottom
const hasScrolledToBottom = ref(false);

// Layout mode computed
const layoutMode = computed(() => settings.value.layout_mode || 'normal');
const isCardMode = computed(() => layoutMode.value === 'card');
const isTableMode = computed(() => layoutMode.value === 'table');
// The Social view replaces the configured layout with a full-width timeline.
const isSocialTimeline = computed(() => store.isSocialTimeline);
// The Videos view shows a grid of video cards.
const isVideoGrid = computed(() => store.isVideoGrid);
// The Audio view lists episodes that play in the app-wide player.
const isPodcastList = computed(() => store.isPodcastList);
const player = usePlayerStore();
const tableColumns = computed(() => parseArticleTableColumns(settings.value.article_table_columns));

async function scrollPendingFeedArticleIntoView(): Promise<void> {
  const articleId = pendingFeedArticleId.value;
  if (!articleId || !listRef.value) return;

  await ensureArticleVisible(articleId);
  await nextTick();
  const articleElement = listRef.value.querySelector<HTMLElement>(
    `[data-article-id="${articleId}"]`
  );
  if (articleElement) {
    articleElement.scrollIntoView({ block: 'nearest' });
    pendingFeedArticleId.value = null;
  }
}

function onArticleFeedSelected(): void {
  pendingFeedArticleId.value = store.currentArticleId;
  void scrollPendingFeedArticleIntoView();
}

interface Props {
  isSidebarOpen?: boolean;
}

defineProps<Props>();

const emit = defineEmits<{
  toggleSidebar: [];
}>();

// Use composables
const {
  translationSettings,
  loadTranslationSettings,
  setupIntersectionObserver,
  observeArticle,
  unobserveArticle,
  handleTranslationSettingsChange,
  cleanup: cleanupTranslation,
} = useArticleTranslation(() => !settings.value.translation_skip_title);

watch(
  () => settings.value.translation_skip_title,
  (skipTitle) => {
    if (!skipTitle && translationSettings.value.enabled && listRef.value) {
      setupIntersectionObserver(listRef.value, store.articles);
    }
  }
);

const { activeFilters, resetFilterState, fetchFilteredArticles, loadMoreFilteredArticles } =
  useArticleFilter();

const searchResults = ref<Article[] | null>(null);
const isSearchActive = computed(() => searchResults.value !== null);
const resultGroupBy = computed(() => (isSearchActive.value ? 'none' : store.articleGroupBy));

// Use store's filtered articles and loading state directly
const filteredArticlesFromServer = computed(() => store.filteredArticlesFromServer);
const isFilterLoading = computed(() => store.isFilterLoading);

const applyUnreadFilter = computed(
  () => store.showOnlyUnread && store.currentFilter !== 'favorites'
);

// Computed filtered articles - optimized to avoid excessive recomputation
const filteredArticles = computed(() => {
  if (searchResults.value) {
    let articles = searchResults.value;
    if (applyUnreadFilter.value) {
      articles = articles.filter(
        (article) =>
          !article.is_read ||
          temporarilyKeepArticles.value.has(article.id) ||
          article.id === store.currentArticleId
      );
    }
    return articles;
  }

  let articles = activeFilters.value.length > 0 ? filteredArticlesFromServer.value : store.articles;

  // Normal article pages apply showOnlyUnread on the server so pagination does
  // not return a page of read articles that then disappears client-side.
  // Using a simpler filter that avoids Set.has() calls when possible
  if (
    activeFilters.value.length > 0 &&
    applyUnreadFilter.value &&
    temporarilyKeepArticles.value.size > 0
  ) {
    articles = articles.filter(
      (article) => !article.is_read || temporarilyKeepArticles.value.has(article.id)
    );
  } else if (activeFilters.value.length > 0 && applyUnreadFilter.value) {
    // Fast path when no temporarily kept articles
    articles = articles.filter((article) => !article.is_read);
  }

  return articles;
});

function handleSearchResults(articles: Article[], query: string) {
  temporarilyKeepArticles.value.clear();
  searchResults.value = articles;
  store.searchQuery = query;
  store.setArticleNavigationContext(articles);
}

function handleSearchClear() {
  temporarilyKeepArticles.value.clear();
  searchResults.value = null;
  store.searchQuery = '';
  store.setArticleNavigationContext(null);
  if (
    store.currentArticleId !== null &&
    !store.articles.some((article) => article.id === store.currentArticleId)
  ) {
    store.currentArticleId = null;
  }
}

const { showArticleContextMenu, handleArticleAction } = useArticleActions(
  t,
  defaultViewMode,
  async () => {
    await store.fetchUnreadCounts();
    await store.fetchFilterCounts();
  },
  preserveRelativeReadPosition
);
const { onContextMenu: showSelectionContextMenu } = useArticleSelectionMenu(listRef);

// Image viewer for pictures opened from timeline posts.
const timelineViewer = ref<{ images: string[]; index: number } | null>(null);

function handleSocialAction(article: Article, action: string): void {
  void handleArticleAction(action, article, async () => {
    await store.fetchUnreadCounts();
    await store.fetchFilterCounts();
  });
}

/** Plays an episode in the app-wide player and marks it as read. */
async function playEpisode(article: Article): Promise<void> {
  if (!article.audio_url) return;
  const feed = store.feedMap.get(article.feed_id);
  const ok = await player.play({
    articleId: article.id,
    audioUrl: article.audio_url,
    title: article.title,
    showTitle: article.feed_title || feed?.title,
    coverUrl: article.image_url || feed?.image_url,
    duration: article.duration,
  });
  if (!ok) {
    window.showToast(t('article.audioPlayer.audioPlaybackError'), 'error');
    return;
  }
  if (!article.is_read) handleSocialAction(article, 'toggleRead');
}

/** Opens the episode shown in the mini player, loading it when not listed. */
async function onOpenPodcastEpisode(event: Event): Promise<void> {
  const articleId = (event as CustomEvent<{ articleId: number }>).detail?.articleId;
  if (!articleId) return;
  let article = store.articles.find((item) => item.id === articleId);
  if (!article) {
    try {
      const res = await fetch(`/api/articles?id=${articleId}`);
      if (res.ok) article = ((await res.json()) as Article[])[0];
    } catch (e) {
      console.error('Error loading episode:', e);
    }
  }
  if (article) void openCardModal(article);
}

function handleArticleContextMenu(event: MouseEvent, article: Article): void {
  if (showingPrevious.value || selectionMode.value) {
    event.preventDefault();
    return;
  }
  showSelectionContextMenu(event);
  if (!event.defaultPrevented) showArticleContextMenu(event, article);
}
async function preserveRelativeReadPosition(
  referenceArticle: Article,
  direction: 'above' | 'below'
): Promise<void> {
  const list = listRef.value;
  const anchor = list?.querySelector<HTMLElement>(`[data-article-id="${referenceArticle.id}"]`);
  const anchorTop = anchor?.getBoundingClientRect().top;
  const referenceTime = new Date(referenceArticle.published_at).getTime();
  const markNewer = (direction === 'above') === (store.articleSortOrder === 'newest');

  if (Number.isFinite(referenceTime)) {
    filteredArticles.value.forEach((article) => {
      const publishedTime = new Date(article.published_at).getTime();
      if (
        (store.articleGroupBy !== 'feed' || article.feed_id === referenceArticle.feed_id) &&
        Number.isFinite(publishedTime) &&
        (markNewer ? publishedTime > referenceTime : publishedTime < referenceTime)
      ) {
        article.is_read = true;
      }
    });
  }

  await nextTick();
  if (list && anchorTop !== undefined) {
    const updatedAnchor = list.querySelector<HTMLElement>(
      `[data-article-id="${referenceArticle.id}"]`
    );
    if (updatedAnchor) {
      list.scrollTop += updatedAnchor.getBoundingClientRect().top - anchorTop;
    }
  }
}

const visibleArticles = computed(() =>
  isSearchActive.value
    ? filteredArticles.value
    : orderGroupedArticles(filteredArticles.value, store.articleGroupBy, store.articleSortOrder)
);
const selectedArticleCount = computed(() => selectedArticleIds.value.size);
const selectVisibleButton = useTemplateRef<HTMLButtonElement>('selectVisibleButton');
const articleMoreMenu = useTemplateRef<InstanceType<typeof ArticleListMoreMenu>>('articleMoreMenu');
const allVisibleArticlesSelected = computed(
  () =>
    visibleArticles.value.length > 0 &&
    visibleArticles.value.every((article) => selectedArticleIds.value.has(article.id))
);

const batchActions = [
  { value: 'read', label: 'markAsRead', status: 'read', enabled: true },
  { value: 'unread', label: 'markAsUnread', status: 'read', enabled: false },
  { value: 'favorite', label: 'addToFavorite', status: 'favorite', enabled: true },
  { value: 'unfavorite', label: 'removeFromFavorites', status: 'favorite', enabled: false },
  { value: 'later', label: 'addToReadLater', status: 'read_later', enabled: true },
  { value: 'unlater', label: 'removeFromReadLater', status: 'read_later', enabled: false },
] as const;
const batchActionIcons = {
  read: { icon: PhEnvelopeOpen, weight: 'regular' },
  unread: { icon: PhEnvelopeSimple, weight: 'fill' },
  favorite: { icon: PhStar, weight: 'fill' },
  unfavorite: { icon: PhStar, weight: 'regular' },
  later: { icon: PhClockCountdown, weight: 'fill' },
  unlater: { icon: PhClockCountdown, weight: 'regular' },
} as const;
const batchButtons = computed(() =>
  batchActions.map(({ value, label }) => ({
    value,
    label: t(`article.action.${label}`),
    ...batchActionIcons[value],
    // A divider before each pair after the first.
    groupStart: value === 'favorite' || value === 'later',
  }))
);

function enterSelectionMode(keyboard: boolean): void {
  selectionMode.value = true;
  if (keyboard) void nextTick(() => selectVisibleButton.value?.focus({ preventScroll: true }));
}

function exitSelectionMode(): void {
  selectionMode.value = false;
  selectedArticleIds.value = new Set();
  selectionAnchor = null;
}

function closeSelectionFromToolbar(): void {
  exitSelectionMode();
  articleMoreMenu.value?.focusTrigger();
}

function toggleArticleSelection(articleId: number, withRange: boolean): void {
  const next = new Set(selectedArticleIds.value);
  if (withRange) {
    const anchorId = selectionAnchor ?? store.currentArticleId;
    const anchorIndex = visibleArticles.value.findIndex((article) => article.id === anchorId);
    const targetIndex = visibleArticles.value.findIndex((article) => article.id === articleId);
    if (anchorIndex >= 0 && targetIndex >= 0) {
      const first = Math.min(anchorIndex, targetIndex);
      const last = Math.max(anchorIndex, targetIndex);
      visibleArticles.value.slice(first, last + 1).forEach((article) => next.add(article.id));
    } else {
      next.add(articleId);
    }
  } else if (next.has(articleId)) {
    next.delete(articleId);
  } else {
    next.add(articleId);
  }
  selectionAnchor = articleId;
  selectedArticleIds.value = next;
}

function toggleAllVisibleArticles(): void {
  const visibleIds = visibleArticles.value.map((article) => article.id);
  const next = new Set(selectedArticleIds.value);
  if (allVisibleArticlesSelected.value) visibleIds.forEach((id) => next.delete(id));
  else visibleIds.forEach((id) => next.add(id));
  selectionAnchor = null;
  selectedArticleIds.value = next;
}

function updateSelectedStatus(
  ids: Set<number>,
  status: (typeof batchActions)[number]['status'],
  value: boolean
): void {
  const field = { read: 'is_read', favorite: 'is_favorite', read_later: 'is_read_later' } as const;
  for (const articles of [store.articles, filteredArticlesFromServer.value, searchResults.value ?? []]) {
    articles.forEach((article) => {
      if (ids.has(article.id)) article[field[status]] = value;
    });
  }
}

async function applySelection(action: string | number): Promise<void> {
  if (selectedArticleIds.value.size === 0 || isApplyingSelection.value) return;
  const selectedAction = batchActions.find(({ value }) => value === action);
  if (!selectedAction) return;
  const { status, enabled } = selectedAction;

  const selection = selectedArticleIds.value;
  const ids = [...selection];
  if (ids.length > 5000) {
    window.showToast(t('article.action.batchSelectionLimit'), 'error');
    return;
  }
  isApplyingSelection.value = true;
  try {
    const endpoint = status === 'read' ? 'read-batch' : 'status-batch';
    const body = status === 'read' ? { ids, read: enabled } : { ids, status, value: enabled };
    const result = await fetch(`/api/articles/${endpoint}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    if (!result.ok) throw new Error(`HTTP ${result.status}`);

    updateSelectedStatus(selection, status, enabled);
    const updates = [store.fetchUnreadCounts(), store.fetchFilterCounts()];
    if (selection === selectedArticleIds.value) {
      closeSelectionFromToolbar();
      if (status !== 'read' && !isSearchActive.value) {
        if (activeFilters.value.length) {
          updates.push(fetchFilteredArticles(activeFilters.value));
        } else if (
          (status === 'favorite' && store.currentFilter === 'favorites') ||
          (status === 'read_later' && store.currentFilter === 'readLater')
        ) {
          updates.push(store.fetchArticles());
        }
      }
    }
    await Promise.allSettled(updates);
    window.showToast(
      t(
        status === 'read'
          ? enabled ? 'article.action.markedSelectedAsRead' : 'article.action.markedSelectedAsUnread'
          : 'article.action.batchStatusUpdated',
        { count: ids.length }
      ),
      'success'
    );
  } catch (error) {
    console.error('Error updating selected articles:', error);
    window.showToast(t('article.action.batchReadUpdateFailed'), 'error');
  } finally {
    isApplyingSelection.value = false;
  }
}
const { displayedArticles, showingPrevious, showLoadingIndicator } = useArticleListTransition(
  visibleArticles,
  computed(() => store.isLoading)
);
// Keeps only the rows around the viewport mounted: rendering every loaded
// article costs roughly 0.5 MB per row in the web view (measured).
const {
  windowItems,
  topSpacerHeight,
  bottomSpacerHeight,
  updateFromScroll: updateListWindow,
  ensureArticleVisible,
  resetWindow: resetArticleListWindow,
} = useArticleListWindow(displayedArticles, listRef, {
  // Grid row boundaries and grouped/table headers need layout-specific
  // virtualization. Preserve those layouts until that support is available.
  enabled: computed(
    () =>
      !isVideoGrid.value &&
      (isSocialTimeline.value ||
        isPodcastList.value ||
        (!isCardMode.value && !isTableMode.value)) &&
      resultGroupBy.value === 'none'
  ),
  layoutKey: computed(() =>
    isSocialTimeline.value
      ? 'social'
      : isVideoGrid.value
        ? 'videos'
        : isPodcastList.value
          ? 'audio'
          : layoutMode.value
  ),
});
const groupStarts = computed(() =>
  articleGroupStarts(displayedArticles.value, resultGroupBy.value)
);

const resettingListScroll = useArticleListScrollReset(
  computed(() =>
    JSON.stringify([
      store.currentFeedId,
      store.currentCategory,
      store.currentFilter,
      store.searchQuery,
      store.showOnlyUnread,
      activeFilters.value,
    ])
  ),
  computed(() => store.isLoading || isFilterLoading.value),
  () => {
    shouldRestoreScroll.value = false;
    savedScrollTop.value = 0;
    hasScrolledToBottom.value = false;
    if (scrollThrottleTimer) clearTimeout(scrollThrottleTimer);
    scrollThrottleTimer = null;
    if (listRef.value) listRef.value.scrollTop = 0;
    resetArticleListWindow();
  },
  () => {
    scrollReadGeneration++;
    scrollReadObserver?.disconnect();
    scrollReadSeen.clear();
    temporarilyKeepArticles.value.clear();
  },
  () => {
    setupScrollReadObserver();
    if (pendingFeedArticleId.value) void scrollPendingFeedArticleIntoView();
  }
);

function groupLabel(article: Article): string {
  if (store.articleGroupBy === 'feed')
    return article.feed_title || t('article.list.grouping.unknownFeed');
  const date = new Date(article.published_at);
  return Number.isFinite(date.getTime())
    ? formatCalendarDate(date, locale.value, settings.value.date_format)
    : t('article.list.grouping.unknownDate');
}

async function markArticleAfterScroll(articleId: number): Promise<void> {
  const article = filteredArticles.value.find((item) => item.id === articleId);
  if (
    !settings.value.scroll_mark_as_read ||
    resettingListScroll.value ||
    showingPrevious.value ||
    store.isLoading ||
    isFilterLoading.value ||
    !article ||
    article.is_read ||
    article.is_read_later ||
    scrollReadPending.has(articleId)
  ) {
    return;
  }

  scrollReadPending.add(articleId);
  try {
    const response = await fetch(`/api/articles/read?id=${articleId}&read=true`, {
      method: 'POST',
    });
    if (!response.ok) throw new Error(`Mark as read failed: ${response.status}`);
    temporarilyKeepArticles.value.add(articleId);
    handleHoverMarkAsRead(articleId);
    await store.fetchUnreadCounts();
    await store.fetchFilterCounts();
  } catch (error) {
    console.error('Error marking article as read after scrolling:', error);
  } finally {
    scrollReadPending.delete(articleId);
  }
}

function setupScrollReadObserver(): void {
  scrollReadObserver?.disconnect();
  const generation = ++scrollReadGeneration;
  scrollReadSeen.clear();
  if (!listRef.value || !('IntersectionObserver' in window)) return;

  scrollReadObserver = new IntersectionObserver(
    (entries) => {
      if (
        generation !== scrollReadGeneration ||
        resettingListScroll.value ||
        showingPrevious.value ||
        store.isLoading ||
        isFilterLoading.value
      )
        return;
      for (const entry of entries) {
        const articleId = Number((entry.target as HTMLElement).dataset.articleId);
        if (!articleId) continue;
        if (entry.isIntersecting && entry.intersectionRatio >= 0.6) {
          scrollReadSeen.add(articleId);
        } else if (!entry.isIntersecting && scrollReadSeen.delete(articleId)) {
          const top = entry.rootBounds?.top ?? listRef.value?.getBoundingClientRect().top ?? 0;
          if (entry.boundingClientRect.bottom <= top) void markArticleAfterScroll(articleId);
        }
      }
    },
    { root: listRef.value, threshold: [0, 0.6] }
  );
  scrollReadElements.forEach((element) => scrollReadObserver?.observe(element));
}

function observeListArticle(element: Element | null, articleId: number): void {
  const previous = scrollReadElements.get(articleId);
  if (previous) {
    scrollReadObserver?.unobserve(previous);
    unobserveArticle(previous);
  }
  observeArticle(element);
  if (!element) {
    scrollReadElements.delete(articleId);
    scrollReadSeen.delete(articleId);
    return;
  }
  scrollReadElements.set(articleId, element);
  scrollReadObserver?.observe(element);
}

// Helper to truncate text to max length
function truncateText(text: string, maxLength: number): string {
  if (text.length <= maxLength) return text;
  return text.substring(0, maxLength - 1) + '…';
}

// Dynamic title based on current filter and temporary selection
const articleListTitle = computed(() => {
  // If there's a temporary selection from feed drawer, show feed/category name with filter
  if (store.tempSelection.feedId) {
    const feed = store.feeds?.find((f) => f.id === store.tempSelection.feedId);
    const feedName = feed?.title || '';
    const filterText = store.currentFilter === 'all' ? '' : getFilterText();

    // Truncate feed name if it's too long (leave room for " - filterText")
    const maxFeedNameLength = filterText ? 40 : 50;
    const truncatedFeedName = truncateText(feedName, maxFeedNameLength);

    return filterText ? `${truncatedFeedName} - ${filterText}` : truncatedFeedName;
  }

  if (store.tempSelection.category) {
    const categoryName =
      store.tempSelection.category === 'uncategorized'
        ? t('sidebar.feedList.uncategorized')
        : store.tempSelection.category;
    const filterText = store.currentFilter === 'all' ? '' : getFilterText();

    // Truncate category name if it's too long
    const maxCategoryLength = filterText ? 40 : 50;
    const truncatedCategory = truncateText(categoryName, maxCategoryLength);

    return filterText ? `${truncatedCategory} - ${filterText}` : truncatedCategory;
  }

  // No temporary selection: show the view, then the filter.
  if (store.currentView !== 'all' && store.currentFilter !== 'imageGallery') {
    const viewText = t(`sidebar.view.${store.currentView}`);
    return store.currentFilter === 'all' ? viewText : `${viewText} - ${getFilterText()}`;
  }
  return getFilterText() || t('sidebar.feedList.articles');
});

// Helper to get filter text
function getFilterText(): string {
  switch (store.currentFilter) {
    case 'all':
      return t('sidebar.activity.allArticles');
    case 'unread':
      return t('sidebar.activity.unreadArticles');
    case 'favorites':
      return t('sidebar.activity.favorites');
    case 'readLater':
      return t('sidebar.activity.readLater');
    case 'imageGallery':
      return t('sidebar.activity.imageGallery');
    default:
      return '';
  }
}

// Initialize show preview images setting
const { initialize: initializeShowPreviewImages } = useShowPreviewImages();

// Load settings and setup
onMounted(async () => {
  await loadTranslationSettings();
  await initializeShowPreviewImages();

  try {
    const res = await fetch('/api/settings');
    const data = await res.json();
    defaultViewMode.value = data.default_view_mode || 'original';

    // Parse and apply settings including layout_mode
    settings.value = parseSettingsData(data);
    console.log('ArticleList settings loaded on mount:', settings.value.layout_mode);

    // Set up intersection observer for auto-translation
    if (translationSettings.value.enabled && listRef.value) {
      setupIntersectionObserver(listRef.value, store.articles);
    }
    await nextTick();
    setupScrollReadObserver();
  } catch (e) {
    console.error('Error loading settings:', e);
  }

  // Listen for translation settings changes
  window.addEventListener(
    'translation-settings-changed',
    onTranslationSettingsChanged as EventListener
  );
  // Listen for default view mode changes
  window.addEventListener('default-view-mode-changed', onDefaultViewModeChanged as EventListener);
  // Listen for show preview images changes
  window.addEventListener(
    'show-preview-images-changed',
    onShowPreviewImagesChanged as EventListener
  );
  // Listen for layout mode changes
  window.addEventListener('layout-mode-changed', onLayoutModeChanged as EventListener);
  // Listen for settings loaded event (from App.vue on startup)
  window.addEventListener('settings-loaded', onSettingsLoaded as EventListener);
  // Listen for refresh articles events
  window.addEventListener('refresh-articles', onRefreshArticles);
  // The mini player asks to open its episode
  window.addEventListener('open-podcast-episode', onOpenPodcastEpisode);
  window.addEventListener('open-reading-report', openReadingReport);
  // Listen for toggle filter events (from keyboard shortcut)
  window.addEventListener('toggle-filter', onToggleFilter);
  // Listen for mark-all-read events (from keyboard shortcut)
  window.addEventListener('mark-all-as-read', onMarkAllAsRead);
  window.addEventListener('article-feed-selected', onArticleFeedSelected);
});

// Watch for articles array length changes (list content changes)
watch(
  () => store.articles.length,
  async () => {
    // Only restore scroll position when explicitly needed (e.g., during refresh)
    if (shouldRestoreScroll.value && listRef.value) {
      const currentScroll = listRef.value.scrollTop;
      await nextTick();
      listRef.value.scrollTop = currentScroll;
      shouldRestoreScroll.value = false;
    }
  }
);

// Watch for articles array changes to re-observe new articles for translation
// Use shallow watch to avoid triggering on property changes (like is_read)
watch(
  () => store.articles,
  async () => {
    if (pendingFeedArticleId.value) {
      await scrollPendingFeedArticleIntoView();
    }
    // Re-setup observer to observe newly added articles
    if (translationSettings.value.enabled && listRef.value) {
      await nextTick();
      setupIntersectionObserver(listRef.value, store.articles);
    }
  }
);

// Watch for refresh completion to scroll to top
watch(
  () => store.refreshProgress.isRunning,
  (isRunning) => {
    if (!isRunning && isRefreshing.value) {
      // Refresh completed, scroll to top and reset state
      isRefreshing.value = false;
      shouldRestoreScroll.value = false; // Disable scroll restoration after refresh
      if (listRef.value) {
        listRef.value.scrollTop = 0;
        resetArticleListWindow();
      }
    }
  }
);

// Watch for filtered articles length changes to re-observe new articles
// Changed from deep watch to length watch for better performance
watch(
  () => filteredArticlesFromServer.value.length,
  async () => {
    // Re-setup observer to observe newly added filtered articles
    if (translationSettings.value.enabled && listRef.value) {
      await nextTick();
      setupIntersectionObserver(listRef.value, filteredArticlesFromServer.value);
    }
  }
);

// Keep detail navigation in the same order as grouped lists and search results.
watch(
  () => [isSearchActive.value, store.articleGroupBy, visibleArticles.value],
  () => {
    store.setArticleNavigationContext(
      isSearchActive.value || store.articleGroupBy !== 'none' ? [...visibleArticles.value] : null
    );
  },
  { immediate: true }
);

// Detail buttons and global shortcuts can move inside the search result set
// without going through selectArticle(). Keep only the newly selected result
// visible when the unread-only filter marks it as read.
watch(
  () => store.currentArticleId,
  (articleId) => {
    if (articleId !== null && searchResults.value?.some((article) => article.id === articleId)) {
      temporarilyKeepArticles.value.add(articleId);
    }
  }
);

watch(
  () => [store.currentFeedId, store.currentCategory, store.currentFilter, isSearchActive.value],
  () => exitSelectionMode()
);

watch(
  () => visibleArticles.value.map((article) => article.id),
  (visibleIds) => {
    if (!selectionMode.value || selectedArticleIds.value.size === 0) return;
    const visible = new Set(visibleIds);
    const next = new Set([...selectedArticleIds.value].filter((id) => visible.has(id)));
    if (next.size !== selectedArticleIds.value.size) selectedArticleIds.value = next;
  }
);

// Keyboard/detail navigation can move the selection to a row that is outside
// the rendered window; bring it back in before it is scrolled into view.
watch(
  () => store.currentArticleId,
  async (articleId) => {
    if (articleId === null) return;
    await ensureArticleVisible(articleId);
    if (store.currentArticleId !== articleId) return;
    listRef.value
      ?.querySelector<HTMLElement>(`[data-article-id="${articleId}"]`)
      ?.scrollIntoView({ block: 'nearest' });
  }
);

onBeforeUnmount(() => {
  store.setArticleNavigationContext(null);
  window.removeEventListener('open-podcast-episode', onOpenPodcastEpisode);
  window.removeEventListener('open-reading-report', openReadingReport);
  cleanupTranslation();
  // Clear scroll throttle timer
  if (scrollThrottleTimer) {
    clearTimeout(scrollThrottleTimer);
    scrollThrottleTimer = null;
  }
  if (cardHighlightTimer) {
    clearTimeout(cardHighlightTimer);
    cardHighlightTimer = null;
  }
  scrollReadObserver?.disconnect();
  scrollReadObserver = null;
  scrollReadElements.clear();
  scrollReadSeen.clear();
  window.removeEventListener(
    'translation-settings-changed',
    onTranslationSettingsChanged as EventListener
  );
  window.removeEventListener(
    'default-view-mode-changed',
    onDefaultViewModeChanged as EventListener
  );
  window.removeEventListener(
    'show-preview-images-changed',
    onShowPreviewImagesChanged as EventListener
  );
  window.removeEventListener('layout-mode-changed', onLayoutModeChanged as EventListener);
  window.removeEventListener('settings-loaded', onSettingsLoaded as EventListener);
  window.removeEventListener('refresh-articles', onRefreshArticles);
  window.removeEventListener('toggle-filter', onToggleFilter);
  window.removeEventListener('mark-all-as-read', onMarkAllAsRead);
  window.removeEventListener('article-feed-selected', onArticleFeedSelected);
});

interface CustomEventDetail {
  mode?: string;
  enabled?: boolean;
  targetLang?: string;
  triggerMode?: string;
}

// Event handlers
function onDefaultViewModeChanged(e: Event): void {
  const customEvent = e as CustomEvent<CustomEventDetail>;
  if (customEvent.detail.mode) {
    defaultViewMode.value = customEvent.detail.mode as 'original' | 'rendered';
  }
}

function onTranslationSettingsChanged(e: Event): void {
  const customEvent = e as CustomEvent<CustomEventDetail>;
  const { enabled, targetLang, triggerMode } = customEvent.detail;
  if (enabled !== undefined && targetLang) {
    handleTranslationSettingsChange(enabled, targetLang, triggerMode);

    // Re-setup observer if needed
    if (enabled && listRef.value) {
      setupIntersectionObserver(listRef.value, store.articles);
    }
  }
}

function onMarkAllAsRead(): void {
  void markAllAsRead();
}

function onShowPreviewImagesChanged(e: Event): void {
  const customEvent = e as CustomEvent<{ value: boolean }>;
  const { updateValue } = useShowPreviewImages();
  updateValue(customEvent.detail.value);
}

function onLayoutModeChanged(): void {
  // Force a re-fetch of settings to update the reactive settings object
  fetch('/api/settings')
    .then((res) => res.json())
    .then((data) => {
      settings.value = parseSettingsData(data);
      if (isCardMode.value && !isSearchActive.value && !activeFilters.value.length) {
        void store.fetchArticles(false, 'navigation');
      }
    })
    .catch((err) => console.error('Error refreshing settings after layout mode change:', err));
}

function onSettingsLoaded(): void {
  // Load initial settings when App.vue has loaded them
  fetch('/api/settings')
    .then((res) => res.json())
    .then((data) => {
      settings.value = parseSettingsData(data);
      console.log('ArticleList settings loaded on startup:', settings.value.layout_mode);
    })
    .catch((err) => console.error('Error loading initial settings in ArticleList:', err));
}

function onRefreshArticles(): void {
  store.fetchArticles();
}

function onToggleFilter(): void {
  showFilterModal.value = !showFilterModal.value;
}

// Show tooltip when hovering over refresh button
function onRefreshTooltipShow(): void {
  showRefreshTooltip.value = true;
  // Task details are automatically updated via pollProgress()
}

function onRefreshTooltipHide(): void {
  showRefreshTooltip.value = false;
}

function onRefreshTooltipEscape(event: KeyboardEvent) {
  if (!showRefreshTooltip.value) return;
  event.stopPropagation();
  onRefreshTooltipHide();
}

// Article selection and interaction
function selectArticle(article: Article, event: MouseEvent): void {
  if (showingPrevious.value) return;
  if (selectionMode.value || event.shiftKey || event.ctrlKey || event.metaKey) {
    if (isApplyingSelection.value) return;
    if (!selectionMode.value) enterSelectionMode(false);
    toggleArticleSelection(article.id, event.shiftKey);
    return;
  }
  // Check if we should open in browser based on feed or global settings
  const feed = store.feeds.find((f) => f.id === article.feed_id);
  let openInBrowserMode = false;

  if (feed?.article_view_mode === 'external') {
    openInBrowserMode = true;
  } else if (feed?.article_view_mode === 'global' || !feed?.article_view_mode) {
    // Check global setting
    if (defaultViewMode.value === 'external') {
      openInBrowserMode = true;
    }
  }

  // If external mode is selected, open in browser and mark as read
  if (openInBrowserMode) {
    // Mark as read if not already read
    if (!article.is_read) {
      article.is_read = true;
      fetch(`/api/articles/read?id=${article.id}&read=true`, { method: 'POST' })
        .then(async () => {
          await store.fetchUnreadCounts();
          await store.fetchFilterCounts();
        })
        .catch((e) => {
          console.error('Error marking as read:', e);
        });
    }
    // Open article URL in browser
    openInBrowser(article.url);
    return;
  }

  // Card mode and the social timeline have no reading pane: open in a modal
  if (isCardMode.value || store.isWideLayout) {
    openCardModal(article);
    return;
  }

  // Normal article selection - show in app
  // If switching from one article to another, remove the previous one from temp list
  if (store.currentArticleId && !isSearchActive.value) {
    temporarilyKeepArticles.value.delete(store.currentArticleId);
  }

  store.currentArticleId = article.id;
  if (!article.is_read) {
    article.is_read = true;
    // Add to temporarily keep list so it doesn't disappear immediately
    temporarilyKeepArticles.value.add(article.id);
    fetch(`/api/articles/read?id=${article.id}&read=true`, { method: 'POST' })
      .then(async () => {
        await store.fetchUnreadCounts();
        await store.fetchFilterCounts();
      })
      .catch((e) => {
        console.error('Error marking as read:', e);
      });
  }
}

// Scrolling handler with throttling to improve performance
let scrollThrottleTimer: ReturnType<typeof setTimeout> | null = null;
const SCROLL_THROTTLE_DELAY = 200; // 200ms throttle
const SCROLL_THRESHOLD = 400; // Increased from 200 to 400 for better UX

// Keeps the rendered window in sync on every scroll event; the load-more check
// stays throttled inside handleScroll.
function onListScroll(event: Event): void {
  updateListWindow();
  handleScroll(event);
}

function handleScroll(e: Event): void {
  if (
    resettingListScroll.value ||
    showingPrevious.value ||
    store.isLoading ||
    isFilterLoading.value
  )
    return;
  // Throttle scroll events to improve performance
  if (scrollThrottleTimer) return;

  scrollThrottleTimer = setTimeout(() => {
    scrollThrottleTimer = null;

    if (
      resettingListScroll.value ||
      showingPrevious.value ||
      store.isLoading ||
      isFilterLoading.value
    )
      return;

    const target = e.target as HTMLElement;
    const { scrollTop, clientHeight, scrollHeight } = target;

    // Check if scrolled to bottom (within small threshold)
    const isAtBottom = scrollTop + clientHeight >= scrollHeight - 10;
    hasScrolledToBottom.value = isAtBottom;

    // Load more when user is within threshold distance from bottom
    if (scrollTop + clientHeight >= scrollHeight - SCROLL_THRESHOLD) {
      if (activeFilters.value.length > 0) {
        loadMoreFilteredArticles();
      } else {
        store.loadMore();
      }
    }
  }, SCROLL_THROTTLE_DELAY);
}

// Filter handlers
async function handleApplyFilters(filters: typeof activeFilters.value): Promise<void> {
  activeFilters.value = filters;
  if (filters.length === 0) {
    resetFilterState();
    store.page = 1;
    shouldRestoreScroll.value = false; // Don't restore scroll when clearing filters
    await store.fetchArticles(false);
  } else {
    shouldRestoreScroll.value = false; // Don't restore scroll when applying filters
    await fetchFilteredArticles(filters, false);
  }
}

// Actions
async function refreshArticles(): Promise<void> {
  // Save current scroll position and set refreshing state
  if (listRef.value) {
    savedScrollTop.value = listRef.value.scrollTop;
  }
  isRefreshing.value = true;
  shouldRestoreScroll.value = true; // Enable scroll restoration during refresh

  await store.refreshFeeds();
  // Note: Scrolling to top is now handled by the watch on refreshProgress.isRunning
}

async function markAllAsRead(): Promise<void> {
  if (isMarkingAllRead.value || showingPrevious.value || store.isLoading || isFilterLoading.value)
    return;
  const feedId = store.currentFeedId ?? undefined;
  const category = store.currentCategory ?? undefined;
  const scopedIds =
    activeFilters.value.length > 0 ||
    isSearchActive.value ||
    store.currentFilter === 'favorites' ||
    store.currentFilter === 'readLater'
      ? filteredArticles.value.map((article) => article.id)
      : null;
  isMarkingAllRead.value = true;
  try {
    const confirmed = settings.value.confirm_mark_as_read
      ? await window.showConfirm({
          title: t('article.action.markAllReadConfirmTitle'),
          message: scopedIds
            ? t('article.action.markFilteredReadConfirmMessage', { count: scopedIds.length })
            : t('article.action.markListReadConfirmMessage'),
          confirmText: t('article.action.markAllReadShortcut'),
          cancelText: t('common.cancel'),
          isDanger: false,
        })
      : true;

    if (!confirmed) {
      return;
    }

    // If filters are active, mark only filtered articles as read
    if (scopedIds !== null) {
      try {
        // Get IDs of filtered articles
        const articleIds = scopedIds;
        if (articleIds.length === 0) {
          window.showToast(t('article.action.noArticlesToMark'), 'info');
          return;
        }

        // Mark all filtered articles as read
        for (let start = 0; start < articleIds.length; start += 5000) {
          const ids = articleIds.slice(start, start + 5000);
          const response = await fetch('/api/articles/read-batch', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ ids, read: true }),
          });
          if (!response.ok) throw new Error(`HTTP ${response.status}`);
          ids.forEach((id) => temporarilyKeepArticles.value.add(id));
          updateSelectedStatus(new Set(ids), 'read', true);
        }
        await store.fetchUnreadCounts();
        await store.fetchFilterCounts();
        window.showToast(t('article.action.markedAllAsRead'), 'success');
      } catch (e) {
        console.error('Error marking filtered articles as read:', e);
        await Promise.allSettled([store.fetchUnreadCounts(), store.fetchFilterCounts()]);
        window.showToast(t('article.action.batchReadUpdateFailed'), 'error');
      }
    } else {
      // Inside a view, "all" means the view's feeds, never every article.
      const viewFeedIds = store.viewScopedFeedIds();
      const marked =
        viewFeedIds !== null
          ? await store.markFeedsAsRead(viewFeedIds)
          : await store.markAllAsRead(feedId, feedId === undefined ? category : undefined);
      if (marked) {
        window.showToast(t('article.action.markedAllAsRead'), 'success');
      } else {
        window.showToast(t('article.action.batchReadUpdateFailed'), 'error');
      }
    }
  } finally {
    isMarkingAllRead.value = false;
  }
}

async function clearReadLater(): Promise<void> {
  try {
    const res = await fetch('/api/articles/clear-read-later', { method: 'POST' });
    if (res.ok) {
      await store.fetchArticles();
      await store.fetchFilterCounts();
      window.showToast(t('common.toast.clearedReadLater'), 'success');
    }
  } catch (e) {
    console.error('Error clearing read later:', e);
  }
}

// Handle hover mark as read event from ArticleItem
function handleHoverMarkAsRead(articleId: number): void {
  // Find and update the article in the store
  const article = store.articles.find((a) => a.id === articleId);
  if (article) {
    article.is_read = true;
  }
  // Also update in filtered articles if applicable
  const filteredArticle = filteredArticlesFromServer.value.find((a) => a.id === articleId);
  if (filteredArticle) {
    filteredArticle.is_read = true;
  }
}

// Card mode functions
async function openCardModal(article: Article): Promise<void> {
  cardModalArticle.value = article;
  showCardModal.value = true;
  isCardModalLoading.value = true;
  cardModalContent.value = '';

  // Mark as read
  if (!article.is_read) {
    article.is_read = true;
    temporarilyKeepArticles.value.add(article.id);
    fetch(`/api/articles/read?id=${article.id}&read=true`, { method: 'POST' })
      .then(async () => {
        await store.fetchUnreadCounts();
        await store.fetchFilterCounts();
      })
      .catch((e) => console.error('Error marking as read:', e));
  }

  // Load article content
  try {
    const mediaCacheEnabled = await isMediaCacheEnabled();
    const data = await loadArticleContent(article.id);
    if (cardModalArticle.value?.id !== article.id || !showCardModal.value) return;
    let content = data.content;
    if (mediaCacheEnabled && content) {
      content = proxyImagesInHtml(content, data.feedUrl || article.url);
    }
    cardModalContent.value = content;
  } catch (e) {
    if (cardModalArticle.value?.id !== article.id || !showCardModal.value) return;
    console.error('Error loading article content:', e);
    cardModalContent.value = '';
  } finally {
    if (cardModalArticle.value?.id === article.id) isCardModalLoading.value = false;
  }
}

async function closeCardModal(): Promise<void> {
  const articleId = cardModalArticle.value?.id;
  showCardModal.value = false;
  cardModalArticle.value = null;
  cardModalContent.value = '';

  if (!articleId || !listRef.value) return;
  recentlyClosedCardId.value = articleId;
  if (cardHighlightTimer) clearTimeout(cardHighlightTimer);
  cardHighlightTimer = setTimeout(() => {
    if (recentlyClosedCardId.value === articleId) recentlyClosedCardId.value = null;
    cardHighlightTimer = null;
  }, 1600);
  await nextTick();
  listRef.value
    .querySelector<HTMLElement>(`[data-article-id="${articleId}"]`)
    ?.scrollIntoView({ block: 'nearest' });
}

function cardModalPrevious(): void {
  if (!cardModalArticle.value) return;
  const currentIndex = filteredArticles.value.findIndex((a) => a.id === cardModalArticle.value!.id);
  if (currentIndex > 0) {
    openCardModal(filteredArticles.value[currentIndex - 1]);
  }
}

function cardModalNext(): void {
  if (!cardModalArticle.value) return;
  const currentIndex = filteredArticles.value.findIndex((a) => a.id === cardModalArticle.value!.id);
  if (currentIndex >= 0 && currentIndex < filteredArticles.value.length - 1) {
    openCardModal(filteredArticles.value[currentIndex + 1]);
  }
}

async function cardModalToggleRead(): Promise<void> {
  if (!cardModalArticle.value) return;
  const article = cardModalArticle.value;
  const newReadState = !article.is_read;

  try {
    await fetch(`/api/articles/read?id=${article.id}&read=${newReadState}`, { method: 'POST' });
    article.is_read = newReadState;
    await store.fetchUnreadCounts();
    await store.fetchFilterCounts();
  } catch (e) {
    console.error('Error toggling read state:', e);
  }
}

async function cardModalToggleFavorite(): Promise<void> {
  if (!cardModalArticle.value) return;
  const article = cardModalArticle.value;
  const newFavoriteState = !article.is_favorite;

  try {
    await fetch(`/api/articles/favorite?id=${article.id}&favorite=${newFavoriteState}`, {
      method: 'POST',
    });
    article.is_favorite = newFavoriteState;
    await store.fetchFilterCounts();
  } catch (e) {
    console.error('Error toggling favorite:', e);
  }
}

async function cardModalToggleReadLater(): Promise<void> {
  if (!cardModalArticle.value) return;
  const article = cardModalArticle.value;

  try {
    const response = await fetch(`/api/articles/toggle-read-later?id=${article.id}`, {
      method: 'POST',
    });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    article.is_read_later = !article.is_read_later;
    await store.fetchFilterCounts();
  } catch (e) {
    console.error('Error toggling read later:', e);
    window.showToast(t('common.errors.savingSettings'), 'error');
  }
}

function cardModalRetryLoadContent(): void {
  if (cardModalArticle.value) {
    openCardModal(cardModalArticle.value);
  }
}

async function cardModalReloadContent(): Promise<void> {
  if (!cardModalArticle.value) return;

  const article = cardModalArticle.value;
  isCardModalLoading.value = true;
  cardModalContent.value = '';

  try {
    const res = await fetch(`/api/articles/reload-content?id=${article.id}`, { method: 'POST' });
    if (!res.ok) {
      throw new Error(t('common.errors.fetchingArticleContent'));
    }
    invalidateArticleContent(article.id);
    await openCardModal(article);
  } catch (e) {
    console.error('Error reloading article content:', e);
    window.showToast(t('common.errors.fetchingArticleContent'), 'error');
    isCardModalLoading.value = false;
  }
}

// Show "Mark All Visible as Read" button at bottom
const shouldShowBottomMarkAllRead = computed(() => {
  return (
    hasScrolledToBottom.value &&
    !store.hasMore &&
    !store.isLoading &&
    !isFilterLoading.value &&
    filteredArticles.value.length > 0
  );
});

const isUnreadEmptyState = computed(
  () =>
    store.currentFilter !== 'favorites' &&
    (store.currentFilter === 'unread' || store.showOnlyUnread)
);
const isFavoritesEmptyState = computed(() => store.currentFilter === 'favorites');

const reportUnavailable = computed(
  () =>
    showingPrevious.value ||
    store.isLoading ||
    isFilterLoading.value ||
    visibleArticles.value.length === 0
);
/** Opens the reading report on the articles the list shows. */
function openReadingReport(): void {
  if (reportUnavailable.value) {
    window.showToast(t('article.report.nothingToSummarize'), 'info');
    return;
  }
  reportArticles.value = [...visibleArticles.value];
}

/** The layout the skeleton imitates while the first page loads. */
const skeletonLayout = computed(() =>
  isSocialTimeline.value
    ? 'social'
    : isVideoGrid.value
      ? 'videos'
      : isPodcastList.value
        ? 'audio'
        : 'list'
);
const showSkeleton = computed(
  () =>
    store.isLoading &&
    !showingPrevious.value &&
    !isSearchActive.value &&
    displayedArticles.value.length === 0
);
const loadErrorBlocksList = computed(
  () => !!store.articlesError && !store.isLoading && displayedArticles.value.length === 0
);
const selectedFeed = computed(() =>
  store.currentFeedId === null ? null : store.feeds.find((feed) => feed.id === store.currentFeedId)
);
const currentViewIsEmpty = computed(() => {
  if (store.currentView === 'all') return false;
  const scoped = store.viewScopedFeedIds();
  return scoped !== null && scoped.length === 0;
});

/** What the empty list explains, and what it offers to do about it. */
const emptyState = computed(() => {
  if (store.feeds.length === 0) {
    return {
      icon: PhRssSimple,
      title: t('article.list.noFeeds'),
      description: t('article.list.noFeedsHint'),
      actionLabel: t('article.list.addFeed'),
      action: () => runShortcutAction('addFeed'),
      tone: 'neutral' as const,
    };
  }
  if (isFavoritesEmptyState.value) {
    return {
      icon: PhStar,
      title: t('article.list.noFavorites'),
      description: t('article.list.noFavoritesHint'),
      tone: 'neutral' as const,
    };
  }
  if (isUnreadEmptyState.value) {
    return {
      icon: PhCheckCircle,
      title: t('article.list.allCaughtUp'),
      description: t('article.list.noUnreadArticles'),
      tone: 'success' as const,
    };
  }
  if (currentViewIsEmpty.value) {
    return {
      icon: PhRssSimple,
      title: t('sidebar.view.emptyTitle', { view: t(`sidebar.view.${store.currentView}`) }),
      description: t('article.list.viewEmptyHint'),
      tone: 'neutral' as const,
    };
  }
  const feedError = selectedFeed.value?.last_error;
  return {
    icon: feedError ? PhWarningCircle : PhArticle,
    title: t('article.content.noArticles'),
    description: feedError
      ? t('article.list.feedLastError', { error: feedError })
      : t('article.list.noArticlesHint'),
    actionLabel: t('article.list.refreshNow'),
    action: () => runShortcutAction('refreshFeeds'),
    tone: feedError ? ('error' as const) : ('neutral' as const),
  };
});

async function changeArticleSortOrder(order: ArticleSortOrder): Promise<void> {
  if (order === store.articleSortOrder) return;
  store.setArticleSortOrder(order);
  await reloadArticleOrder();
}

async function changeArticleGrouping(value: string | number): Promise<void> {
  const groupBy = parseArticleGroupBy(String(value));
  if (groupBy === store.articleGroupBy) return;
  store.setArticleGroupBy(groupBy);
  await reloadArticleOrder();
}

async function reloadArticleOrder(): Promise<void> {
  if (activeFilters.value.length > 0) {
    await fetchFilteredArticles(activeFilters.value);
  } else if (!isSearchActive.value) {
    await store.fetchArticles();
  }
  if (listRef.value) {
    listRef.value.scrollTop = 0;
    resetArticleListWindow();
  }
}
</script>

<template>
  <section
    :aria-busy="store.isLoading || isFilterLoading"
    :class="[
      'article-list flex flex-col w-full border-r border-border bg-bg-primary shrink-0 h-full',
      {
        'card-mode': isCardMode && !store.isWideLayout,
        'table-mode': isTableMode && !store.isWideLayout,
        'social-mode': store.isWideLayout,
      },
    ]"
  >
    <div class="border-b border-border bg-bg-primary px-2 sm:px-4">
      <div class="flex min-h-10 items-center justify-between gap-2 py-1.5 sm:py-2">
        <h3
          class="m-0 text-base sm:text-lg font-semibold truncate flex-1"
          :title="articleListTitle"
        >
          {{ articleListTitle }}
        </h3>
        <div class="flex items-center gap-1 sm:gap-2">
          <!-- Clear Read Later button - only shown when viewing Read Later list -->
          <button
            v-if="store.currentFilter === 'readLater'"
            class="text-text-secondary hover:text-red-500 hover:bg-bg-tertiary p-1 sm:p-1.5 rounded transition-colors"
            :title="t('common.clearReadLater')"
            @click="clearReadLater"
          >
            <PhTrash :size="18" class="sm:w-5 sm:h-5" />
          </button>
          <button
            class="text-text-secondary hover:text-text-primary hover:bg-bg-tertiary p-1 sm:p-1.5 rounded transition-colors"
            :title="withShortcut(t('article.action.markAllRead'), 'markAllRead')"
            :disabled="isMarkingAllRead || store.isLoading || isFilterLoading"
            @click="markAllAsRead"
          >
            <PhCheckCircle :size="18" class="sm:w-5 sm:h-5" />
          </button>
          <button
            v-if="store.currentFilter !== 'favorites'"
            class="text-text-secondary hover:text-text-primary hover:bg-bg-tertiary p-1 sm:p-1.5 rounded transition-colors"
            :class="store.showOnlyUnread ? 'text-accent' : ''"
            :title="
              store.showOnlyUnread
                ? t('setting.reading.showAllArticles')
                : t('setting.reading.showOnlyUnread')
            "
            @click="store.toggleShowOnlyUnread()"
          >
            <PhCircle
              :size="18"
              class="sm:w-5 sm:h-5"
              :weight="store.showOnlyUnread ? 'fill' : 'regular'"
            />
          </button>
          <button
            v-if="isSocialTimeline"
            type="button"
            class="text-text-secondary hover:text-text-primary hover:bg-bg-tertiary p-1 sm:p-1.5 rounded transition-colors disabled:opacity-50"
            :title="t('article.report.summarizeTimeline')"
            :aria-label="t('article.report.summarizeTimeline')"
            :disabled="reportUnavailable"
            data-testid="summarize-timeline"
            @click="openReadingReport"
          >
            <PhSparkle :size="18" class="sm:w-5 sm:h-5" />
          </button>
          <ArticleListMoreMenu
            ref="articleMoreMenu"
            :sort-order="store.articleSortOrder"
            :group-by="store.articleGroupBy"
            :filter-count="activeFilters.length"
            :report-disabled="reportUnavailable"
            :selection-disabled="
              showingPrevious || store.isLoading || isFilterLoading || visibleArticles.length === 0
            "
            :selection-active="selectionMode"
            @sort="changeArticleSortOrder"
            @group="changeArticleGrouping"
            @filter="showFilterModal = true"
            @report="openReadingReport"
            @select="selectionMode ? exitSelectionMode() : enterSelectionMode($event)"
          />
          <div
            class="relative"
            @mouseenter="onRefreshTooltipShow"
            @mouseleave="onRefreshTooltipHide"
          >
            <button
              class="text-text-secondary hover:text-text-primary hover:bg-bg-tertiary p-1 sm:p-1.5 rounded transition-colors"
              :title="withShortcut(t('article.action.refresh'), 'refreshFeeds')"
              :aria-describedby="showRefreshTooltip ? refreshTooltipId : undefined"
              @focus="onRefreshTooltipShow"
              @blur="onRefreshTooltipHide"
              @keydown.esc="onRefreshTooltipEscape"
              @click="refreshArticles"
            >
              <PhArrowClockwise
                :size="18"
                class="sm:w-5 sm:h-5"
                :class="store.refreshProgress.isRunning ? 'animate-spin' : ''"
              />
            </button>
            <div
              v-if="
                store.refreshProgress.isRunning &&
                (store.refreshProgress.queue_task_count || 0) +
                  (store.refreshProgress.pool_task_count || 0) >
                  0
              "
              class="absolute -top-1 -right-1 bg-accent text-white text-[9px] sm:text-[10px] font-bold rounded-full min-w-[14px] sm:min-w-[16px] h-3.5 sm:h-4 px-0.5 sm:px-1 flex items-center justify-center"
            >
              {{
                (store.refreshProgress.queue_task_count || 0) +
                (store.refreshProgress.pool_task_count || 0)
              }}
            </div>

            <!-- Task Pool Tooltip -->
            <Transition
              enter-active-class="transition ease-out duration-200"
              enter-from-class="opacity-0 scale-95"
              enter-to-class="opacity-100 scale-100"
              leave-active-class="transition ease-in duration-150"
              leave-from-class="opacity-100 scale-100"
              leave-to-class="opacity-0 scale-95"
            >
              <div
                v-if="
                  showRefreshTooltip &&
                  ((store.refreshProgress.pool_task_count || 0) > 0 ||
                    (store.refreshProgress.queue_task_count || 0) > 0 ||
                    (store.refreshProgress.article_click_count || 0) > 0)
                "
                :id="refreshTooltipId"
                role="tooltip"
                class="overlay-popover absolute right-0 top-full z-50 mt-2 max-h-[60vh] w-72 max-w-[calc(100vw-1rem)] overflow-y-auto overscroll-contain"
              >
                <div class="px-3 py-2">
                  <div class="text-xs font-semibold text-text-primary mb-2 flex items-center gap-2">
                    <PhArrowClockwise :size="12" class="animate-spin-slow" />
                    {{ t('article.action.refreshing') }}
                  </div>

                  <!-- Pool Tasks - Show all tasks sorted alphabetically -->
                  <div v-if="(store.refreshProgress.pool_task_count || 0) > 0" class="mb-2">
                    <div
                      class="mb-1.5 flex items-center gap-1 text-xs font-medium text-text-secondary"
                    >
                      <PhCircle :size="10" class="text-accent" />
                      {{ t('article.progress.activeTasks') }} ({{
                        store.refreshProgress.pool_task_count || 0
                      }})
                    </div>
                    <div class="space-y-0.5">
                      <div
                        v-for="(task, index) in store.refreshProgress.pool_tasks || []"
                        :key="'pool-' + index"
                        class="truncate px-1 py-1 text-xs text-text-primary"
                        :title="task.feed_title"
                      >
                        <div class="flex items-center gap-2">
                          <PhCircle :size="10" class="text-accent animate-pulse flex-shrink-0" />
                          <span class="truncate flex-1">{{ task.feed_title }}</span>
                        </div>
                      </div>
                    </div>
                  </div>

                  <!-- Queue Tasks - Show first 3 -->
                  <div v-if="(store.refreshProgress.queue_task_count || 0) > 0">
                    <div
                      class="mb-1.5 flex items-center gap-1 text-xs font-medium text-text-secondary"
                    >
                      <PhClock :size="10" />
                      {{ t('sidebar.activity.queuedTasks') }} ({{
                        store.refreshProgress.queue_task_count || 0
                      }})
                    </div>
                    <div class="space-y-0.5">
                      <div
                        v-for="(task, index) in store.refreshProgress.queue_tasks || []"
                        :key="'queue-' + index"
                        class="truncate px-1 py-1 text-xs text-text-secondary"
                        :title="task.feed_title"
                      >
                        <div class="flex items-center gap-2">
                          <PhClock :size="10" class="flex-shrink-0" />
                          <span class="truncate flex-1">{{ task.feed_title }}</span>
                        </div>
                      </div>
                    </div>
                  </div>

                  <!-- Article Click Tasks -->
                  <div
                    v-if="(store.refreshProgress.article_click_count || 0) > 0"
                    class="mt-2 pt-2 border-t border-border/50"
                  >
                    <div
                      class="text-[10px] text-text-secondary mb-1.5 font-medium flex items-center gap-1"
                    >
                      <PhLightning :size="10" class="text-accent" />
                      {{ t('sidebar.activity.immediateTasks') }} ({{
                        store.refreshProgress.article_click_count || 0
                      }})
                    </div>
                    <div class="text-xs text-accent bg-accent/10 px-2.5 py-1.5 rounded truncate">
                      <div class="flex items-center gap-2">
                        <PhLightning :size="10" class="flex-shrink-0" />
                        <span class="truncate">{{
                          t('article.content.fetchingArticleContent')
                        }}</span>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </Transition>
          </div>
          <button
            class="md:hidden text-xl sm:text-2xl p-1"
            :title="t('shortcut.toggle.sidebar')"
            :aria-expanded="isSidebarOpen"
            @click="emit('toggleSidebar')"
          >
            <PhList :size="18" class="sm:w-5 sm:h-5" />
          </button>
        </div>
      </div>
      <div
        v-if="selectionMode"
        class="overlay-divider flex flex-wrap items-center gap-x-2 border-t py-2"
        @keydown.enter.stop
        @keydown.space.stop
      >
        <button
          ref="selectVisibleButton"
          type="button"
          class="overlay-button overlay-ghost px-1"
          :aria-pressed="allVisibleArticlesSelected"
          :title="t('article.action.selectAllVisible')"
          :disabled="isApplyingSelection"
          @click="toggleAllVisibleArticles"
        >
          <PhCheckSquare v-if="allVisibleArticlesSelected" :size="17" weight="fill" aria-hidden="true" />
          <PhSquare v-else :size="17" aria-hidden="true" />
          <span>{{ t(allVisibleArticlesSelected ? 'common.action.deselectAll' : 'article.action.selectAllVisible') }}</span>
        </button>
        <span role="status" class="text-xs tabular-nums text-text-secondary">
          {{ t('article.action.selectedArticles', { count: selectedArticleCount }) }}
        </span>
        <div class="ml-auto flex items-center gap-1">
          <div
            class="batch-actions"
            role="toolbar"
            :aria-label="t('article.action.batchActions')"
            data-testid="batch-actions"
          >
            <template v-for="button in batchButtons" :key="button.value">
              <span v-if="button.groupStart" class="batch-actions__divider" aria-hidden="true" />
              <button
                type="button"
                class="batch-actions__button"
                :title="button.label"
                :aria-label="button.label"
                :data-action="button.value"
                :disabled="selectedArticleCount === 0 || isApplyingSelection"
                @click="applySelection(button.value)"
              >
                <component
                  :is="button.icon"
                  :size="17"
                  :weight="button.weight"
                  aria-hidden="true"
                />
              </button>
            </template>
          </div>
          <button
            class="rounded p-1 text-text-secondary hover:bg-bg-tertiary hover:text-text-primary"
            :title="t('common.cancel')"
            :aria-label="t('common.cancel')"
            @click="closeSelectionFromToolbar"
          >
            <PhX :size="17" />
          </button>
        </div>
      </div>
    </div>

    <TranslationQueueStatus v-if="translationSettings.enabled" class="px-3 py-2" />

    <ArticleSearchBar @search="handleSearchResults" @clear="handleSearchClear" />

    <div class="relative flex-1 min-h-0 min-w-0" :class="{ 'cursor-wait': showingPrevious }">
      <div
        v-if="showLoadingIndicator"
        class="absolute inset-x-0 top-0 z-20 flex items-center justify-center gap-2 bg-bg-primary/95 px-3 py-2 text-sm text-text-secondary"
        role="status"
      >
        <PhSpinner :size="16" class="animate-spin" />
        {{ t('article.list.loadingArticles') }}
      </div>
      <div
        ref="listRef"
        class="h-full overflow-y-scroll article-list-scroll"
        :class="{ 'pointer-events-none': showingPrevious }"
        :inert="showingPrevious || undefined"
        @scroll="onListScroll"
      >
        <ListSkeleton v-if="showSkeleton" :layout="skeletonLayout" />

        <StatusPanel
          v-else-if="loadErrorBlocksList"
          :icon="PhWarningCircle"
          tone="error"
          :title="t('article.list.loadFailed')"
          :description="t('article.list.loadFailedHint', { error: store.articlesError ?? '' })"
          :action-label="t('article.list.retry')"
          data-testid="article-list-error"
          @action="store.retryArticles()"
        />

        <StatusPanel
          v-else-if="
            filteredArticles.length === 0 && !store.isLoading && !isFilterLoading && !isSearchActive
          "
          :icon="emptyState.icon"
          :tone="emptyState.tone"
          :title="emptyState.title"
          :description="emptyState.description"
          :action-label="emptyState.actionLabel"
          data-testid="article-list-empty"
          @action="emptyState.action?.()"
        />

        <StatusPanel
          v-if="isSearchActive && filteredArticles.length === 0 && !store.isLoading"
          compact
          :icon="PhMagnifyingGlass"
          :title="t('localSearch.noResults')"
          :description="t('article.list.noSearchResultsHint')"
          data-testid="article-list-search-empty"
        />

        <!-- Virtualised list: the rows outside the window are collapsed into spacers -->
        <div
          v-if="topSpacerHeight > 0"
          class="shrink-0"
          :style="{ height: `${topSpacerHeight}px` }"
          aria-hidden="true"
        />

        <!-- Social view: timeline with full posts -->
        <div
          v-if="isSocialTimeline"
          class="social-timeline"
          role="feed"
          :aria-label="articleListTitle"
          :aria-busy="store.isLoading"
        >
          <template v-for="article in windowItems" :key="article.id">
            <h4 v-if="groupStarts.has(article.id)" class="social-timeline__group">
              {{ groupLabel(article) }}
            </h4>
            <SocialPostItem
              :article="article"
              :disabled="showingPrevious"
              :is-active="
                cardModalArticle?.id === article.id || store.currentArticleId === article.id
              "
              :selection-mode="selectionMode"
              :selected="selectedArticleIds.has(article.id)"
              @click="selectArticle(article, $event)"
              @contextmenu="(e) => handleArticleContextMenu(e, article)"
              @observe-element="(element) => observeListArticle(element, article.id)"
              @hover-mark-as-read="handleHoverMarkAsRead"
              @action="(action) => handleSocialAction(article, action)"
              @open-images="(images, index) => (timelineViewer = { images, index })"
            />
          </template>
        </div>

        <!-- Audio view: episodes with play controls -->
        <div
          v-else-if="isPodcastList"
          class="podcast-list"
          role="feed"
          :aria-label="articleListTitle"
          :aria-busy="store.isLoading"
        >
          <template v-for="article in windowItems" :key="article.id">
            <h4 v-if="groupStarts.has(article.id)" class="social-timeline__group">
              {{ groupLabel(article) }}
            </h4>
            <PodcastEpisodeItem
              :article="article"
              :is-active="
                cardModalArticle?.id === article.id || store.currentArticleId === article.id
              "
              :selection-mode="selectionMode"
              :selected="selectedArticleIds.has(article.id)"
              @click="selectArticle(article, $event)"
              @contextmenu="(e) => handleArticleContextMenu(e, article)"
              @observe-element="(element) => observeListArticle(element, article.id)"
              @action="(action) => handleSocialAction(article, action)"
              @play="playEpisode(article)"
            />
          </template>
        </div>

        <!-- Videos view: grid of video cards -->
        <div
          v-else-if="isVideoGrid"
          class="video-grid"
          role="feed"
          :aria-label="articleListTitle"
          :aria-busy="store.isLoading"
        >
          <template v-for="article in windowItems" :key="article.id">
            <h4 v-if="groupStarts.has(article.id)" class="video-grid__group">
              {{ groupLabel(article) }}
            </h4>
            <VideoCardItem
              :article="article"
              :is-active="
                cardModalArticle?.id === article.id || store.currentArticleId === article.id
              "
              :selection-mode="selectionMode"
              :selected="selectedArticleIds.has(article.id)"
              @click="selectArticle(article, $event)"
              @contextmenu="(e) => handleArticleContextMenu(e, article)"
              @observe-element="(element) => observeListArticle(element, article.id)"
              @action="(action) => handleSocialAction(article, action)"
            />
          </template>
        </div>

        <table
          v-else-if="isTableMode"
          class="article-table w-full table-fixed border-collapse"
          :aria-label="articleListTitle"
        >
          <colgroup>
            <col v-for="column in tableColumns" :key="column" :class="`table-column-${column}`" />
          </colgroup>
          <thead class="sticky top-0 z-10 bg-bg-secondary text-xs text-text-secondary">
            <tr>
              <th
                v-for="column in tableColumns"
                :key="column"
                scope="col"
                class="px-3 py-2 text-left font-medium border-b border-border"
              >
                {{ t(`article.table.${column}`) }}
              </th>
            </tr>
          </thead>
          <tbody>
            <template v-for="article in windowItems" :key="article.id">
              <tr v-if="groupStarts.has(article.id)" class="bg-bg-secondary text-text-secondary">
                <th
                  :colspan="tableColumns.length"
                  scope="rowgroup"
                  class="px-3 py-2 text-left text-sm font-medium"
                >
                  {{ groupLabel(article) }}
                </th>
              </tr>
              <ArticleTableRow
                :disabled="showingPrevious"
                :article="article"
                :columns="tableColumns"
                :is-active="store.currentArticleId === article.id"
                :selection-mode="selectionMode"
                :selected="selectedArticleIds.has(article.id)"
                @click="selectArticle(article, $event)"
                @contextmenu="(event) => handleArticleContextMenu(event, article)"
                @observe-element="(element) => observeListArticle(element, article.id)"
                @hover-mark-as-read="handleHoverMarkAsRead"
              />
            </template>
          </tbody>
        </table>

        <!-- Article list with content-visibility for performance -->
        <!-- Card mode: grid layout -->
        <div v-else-if="isCardMode" class="card-grid-container">
          <template v-for="article in windowItems" :key="article.id">
            <h4
              v-if="groupStarts.has(article.id)"
              class="col-span-full px-1 py-2 text-sm font-medium text-text-secondary"
            >
              {{ groupLabel(article) }}
            </h4>
            <div class="article-card-tile flex min-w-0 flex-col">
              <ArticleCardItem
                :article="article"
                :show-excerpt="!isSearchActive"
                :is-active="
                  cardModalArticle?.id === article.id || recentlyClosedCardId === article.id
                "
                :selection-mode="selectionMode"
                :selected="selectedArticleIds.has(article.id)"
                @click="selectArticle(article, $event)"
                @contextmenu="(e) => handleArticleContextMenu(e, article)"
                @observe-element="(element) => observeListArticle(element, article.id)"
              />
            </div>
          </template>
        </div>
        <!-- Normal/Compact mode: list layout -->
        <div v-else class="article-list-container">
          <template v-for="article in windowItems" :key="article.id">
            <h4
              v-if="groupStarts.has(article.id)"
              class="border-b border-border bg-bg-secondary px-3 py-2 text-sm font-medium text-text-secondary"
            >
              {{ groupLabel(article) }}
            </h4>
            <div class="min-w-0">
              <ArticleItem
                :disabled="showingPrevious"
                :article="article"
                :is-active="store.currentArticleId === article.id"
                :selection-mode="selectionMode"
                :selected="selectedArticleIds.has(article.id)"
                @click="selectArticle(article, $event)"
                @contextmenu="(e) => handleArticleContextMenu(e, article)"
                @observe-element="(element) => observeListArticle(element, article.id)"
                @hover-mark-as-read="handleHoverMarkAsRead"
              />
            </div>
          </template>
        </div>

        <div
          v-if="bottomSpacerHeight > 0"
          class="shrink-0"
          :style="{ height: `${bottomSpacerHeight}px` }"
          aria-hidden="true"
        />

        <!-- Bottom: Mark All Visible as Read button (inserted at end of list) -->
        <Transition
          enter-active-class="transition ease-out duration-200"
          enter-from-class="opacity-0 translate-y-2"
          enter-to-class="opacity-100 translate-y-0"
          leave-active-class="transition ease-in duration-150"
          leave-from-class="opacity-100 translate-y-0"
          leave-to-class="opacity-0 translate-y-2"
        >
          <div v-if="shouldShowBottomMarkAllRead" class="mx-3 mb-3 pt-6 pb-3 text-center">
            <button
              class="inline-flex items-center gap-2 px-4 py-2 bg-accent hover:bg-accent/80 text-white rounded-lg transition-colors text-sm font-medium"
              :disabled="isMarkingAllRead"
              @click="markAllAsRead"
            >
              <PhCheckCircle :size="18" />
              <span>{{ t('article.action.markAllRead') }}</span>
            </button>
            <div class="text-xs text-text-secondary mt-2">
              {{ t('article.list.allArticlesLoaded') }}
            </div>
          </div>
        </Transition>

        <StatusPanel
          v-if="store.articlesError && !store.isLoading && !loadErrorBlocksList"
          compact
          :icon="PhWarningCircle"
          tone="error"
          :title="t('article.list.loadMoreFailed')"
          :description="t('article.list.loadFailedHint', { error: store.articlesError })"
          :action-label="t('article.list.retry')"
          data-testid="article-list-load-more-error"
          @action="store.retryArticles()"
        />

        <div
          v-if="((store.isLoading && !showingPrevious) || isFilterLoading) && !showSkeleton"
          class="p-3 sm:p-4 text-center text-text-secondary"
        >
          <PhSpinner :size="20" class="animate-spin sm:w-6 sm:h-6" />
        </div>
      </div>
    </div>
  </section>

  <Teleport to="body">
    <ImageViewer
      v-if="timelineViewer"
      :src="timelineViewer.images[timelineViewer.index]"
      :images="timelineViewer.images"
      :initial-index="timelineViewer.index"
      @close="timelineViewer = null"
    />
  </Teleport>

  <!-- Card Mode Article Modal -->
  <ArticleDetailModal
    v-if="showCardModal && cardModalArticle"
    :article="cardModalArticle"
    :article-content="cardModalContent"
    :is-loading-content="isCardModalLoading"
    @close="closeCardModal"
    @previous="cardModalPrevious"
    @next="cardModalNext"
    @toggle-read="cardModalToggleRead"
    @toggle-favorite="cardModalToggleFavorite"
    @toggle-read-later="cardModalToggleReadLater"
    @retry-load-content="cardModalRetryLoadContent"
    @reload-content="cardModalReloadContent"
    @related="openCardModal"
  />

  <!-- Filter Modal - Teleported to body to avoid positioning constraints -->
  <Teleport to="body">
    <ReadingReportModal
      v-if="reportArticles"
      :articles="reportArticles"
      :initial-selection="[...selectedArticleIds]"
      @close="reportArticles = null"
    />
    <ArticleFilterModal
      :show="showFilterModal"
      :current-filters="activeFilters"
      @close="showFilterModal = false"
      @apply="handleApplyFilters"
    />
  </Teleport>
</template>

<style scoped>
@reference "../../style.css";
.article-table {
  min-width: 600px;
}
.table-column-title {
  width: auto;
}
.table-column-feed,
.table-column-author {
  width: 18%;
}
.table-column-date {
  width: 22%;
}
.table-column-status {
  width: 90px;
}

@media (min-width: 768px) {
  .article-list.table-mode {
    width: 100% !important;
    min-height: 0;
    height: clamp(160px, var(--table-list-height, 40%), calc(100% - 160px));
    border-right: none;
  }
}
@media (min-width: 768px) {
  .article-list {
    width: min(var(--article-list-width, 400px), max(280px, calc(100% - 280px)));
  }
}

/* Social timeline: full width list, centred column of posts */
.article-list.social-mode {
  @apply flex-1;
  width: auto !important;
  max-width: none !important;
  border-right: none;
}

.batch-actions {
  display: flex;
  align-items: center;
  gap: 0.125rem;
}

.batch-actions__divider {
  width: 1px;
  height: 1.125rem;
  margin: 0 0.25rem;
  background-color: var(--line-strong);
}

.batch-actions__button {
  display: grid;
  width: 1.875rem;
  height: 1.875rem;
  place-items: center;
  border-radius: var(--radius-sm);
  color: var(--text-secondary);
  transition: background-color var(--duration-fast) var(--ease-standard);
}

.batch-actions__button:hover:not(:disabled) {
  background-color: var(--surface-hover);
  color: var(--text-primary);
}

.batch-actions__button:focus-visible {
  outline: 2px solid var(--accent-color);
  outline-offset: 1px;
}

.batch-actions__button:disabled {
  cursor: not-allowed;
  opacity: 0.4;
}

.social-timeline {
  width: 100%;
  max-width: 40rem;
  margin-inline: auto;
  border-inline: 1px solid var(--line-subtle);
  min-height: 100%;
}

.social-timeline__group {
  position: sticky;
  top: 0;
  z-index: 1;
  padding: 0.5rem 1.25rem;
  border-bottom: 1px solid var(--line-subtle);
  background-color: var(--bg-primary);
  font-size: 0.8125rem;
  font-weight: 500;
  color: var(--text-secondary);
}

.podcast-list {
  width: 100%;
  max-width: 48rem;
  min-height: 100%;
  margin-inline: auto;
  /* Room for the mini player over the last episodes. */
  padding-bottom: 6rem;
  border-inline: 1px solid var(--line-subtle);
}

.video-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 17rem), 1fr));
  align-items: start;
  gap: 0.75rem 0.5rem;
  padding: 1rem;
}

.video-grid__group {
  grid-column: 1 / -1;
  margin: 0.5rem 0 0;
  padding: 0 0.375rem;
  font-size: 0.8125rem;
  font-weight: 500;
  color: var(--text-secondary);
}

/* Card mode: full width, no max-width restriction */
.article-list.card-mode {
  @apply flex-1;
  width: auto !important;
  max-width: none !important;
  border-right: none;
}

@media (min-width: 768px) {
  .article-list.card-mode {
    width: auto !important;
    max-width: none !important;
  }
}

.card-grid-container {
  @apply grid items-start gap-3 p-3;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 15rem), 1fr));
}

.article-card-tile {
  container: article-tile / inline-size;
}

.filter-active {
  @apply text-accent border-accent;
  background-color: rgba(59, 130, 246, 0.1);
}

.animate-spin {
  animation: spin 1s linear infinite;
}

@keyframes spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

/* Performance optimization: content-visibility for article list */
.article-list-container {
  content-visibility: auto;
  contain-intrinsic-size: auto 200px;
}

/* Optimize scrolling performance */
.article-list-scroll {
  /* Enable GPU acceleration for smooth scrolling */
  transform: translateZ(0);
  -webkit-transform: translateZ(0);
  /* Optimize scroll performance */
  overflow-anchor: none;
  /* Smooth scrolling behavior */
  scroll-behavior: auto;
}

.article-list {
  /* Enable GPU acceleration for smooth scrolling */
  transform: translateZ(0);
  -webkit-transform: translateZ(0);
}

/* Optimize article card rendering */
.article-card {
  /* Only use will-change when actually animating */
  will-change: auto;
  /* Isolate compositing layers for better performance */
  contain: layout style paint;
  /* Smooth hover transitions */
  transition: background-color 0.15s ease;
}

.article-card:hover {
  /* Enable GPU acceleration during hover */
  transform: translateZ(0);
  -webkit-transform: translateZ(0);
}
</style>
