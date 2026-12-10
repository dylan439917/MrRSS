<script setup lang="ts">
import BaseModal from '@/components/common/BaseModal.vue';
import ModalFooter from '@/components/common/ModalFooter.vue';
import FeedContentOptions from '@/components/modals/feed/parts/FeedContentOptions.vue';
import { nextTick, ref, computed, useTemplateRef, watch, onMounted, onUnmounted } from 'vue';
import { useAppStore } from '@/stores/app';
import { useI18n } from 'vue-i18n';
import { useSyncedFeedEdits } from '@/composables/feed/useSyncedFeedEdits';
import { useSidebarSort, sidebarSortModes } from '@/composables/ui/useSidebarSort';
import { withShortcut } from '@/composables/ui/shortcutBindings';
import { useCategoryOrder } from '@/composables/ui/useCategoryOrder';
import { useDragDrop } from '@/composables/ui/useDragDrop';
import { useSidebar } from '@/composables/core/useSidebar';
import { useSettings } from '@/composables/core/useSettings';
import { useArticleFilter } from '@/composables/article/useArticleFilter';
import { useSavedFilters } from '@/composables/article/useSavedFilters';
import SidebarCategory from './SidebarCategory.vue';
import SavedFilterItem from './SavedFilterItem.vue';
import SidebarViewSwitcher from './SidebarViewSwitcher.vue';
import SidebarSmartLists from './SidebarSmartLists.vue';
import SidebarFooter from './SidebarFooter.vue';
import FeedViewDialog from './FeedViewDialog.vue';
import SavedFilterModal from '@/components/modals/filter/SavedFilterModal.vue';
import {
  PhX,
  PhPencil,
  PhCheck,
  PhPushPin,
  PhPushPinSlash,
  PhFloppyDisk,
  PhSortAscending,
  PhCaretDown,
  PhMagnifyingGlass,
  PhSidebarSimple,
  PhCommand,
} from '@phosphor-icons/vue';
import type { Feed } from '@/types/models';
import type { FilterCondition, SavedFilter } from '@/types/filter';

const props = defineProps<{
  isExpanded?: boolean;
  isPinned?: boolean;
}>();
const extraction = useTemplateRef<InstanceType<typeof FeedContentOptions>>('extraction');

const emit = defineEmits<{
  expand: [];
  collapse: [];
  pin: [];
  unpin: [];
}>();

const store = useAppStore();
const { t } = useI18n();
const syncedEdits = useSyncedFeedEdits();
const { settings, fetchSettings } = useSettings();

// Saved filters
const {
  savedFilters,
  fetchSavedFilters,
  createSavedFilter,
  updateSavedFilter,
  deleteSavedFilter,
  parseConditions,
} = useSavedFilters();

const { activeFilters, fetchFilteredArticles } = useArticleFilter();

// Safe computed for active filters check
const hasActiveFilters = computed(() => {
  return activeFilters.value && activeFilters.value.length > 0;
});

// Deep compare two arrays of filter conditions
function conditionsEqual(a: FilterCondition[], b: FilterCondition[]): boolean {
  if (a.length !== b.length) return false;

  for (let i = 0; i < a.length; i++) {
    const condA = a[i];
    const condB = b[i];

    // Compare each field
    if (
      condA.field !== condB.field ||
      condA.operator !== condB.operator ||
      condA.value !== condB.value ||
      condA.negate !== condB.negate
    ) {
      return false;
    }

    // Compare values array if exists
    const valuesA = condA.values || [];
    const valuesB = condB.values || [];
    if (valuesA.length !== valuesB.length) return false;

    for (let j = 0; j < valuesA.length; j++) {
      if (valuesA[j] !== valuesB[j]) {
        return false;
      }
    }
  }
  return true;
}

// Safe current filters value for modal
const currentFiltersValue = computed(() => {
  return activeFilters.value || [];
});

// Create a computed Set of active filter IDs for efficient lookup
const activeFilterIds = computed(() => {
  if (!activeFilters.value || activeFilters.value.length === 0) {
    return new Set<number>();
  }
  const ids = new Set<number>();
  for (const filter of safeSavedFilters.value) {
    const savedConditions = parseConditions(filter.conditions);
    if (conditionsEqual(savedConditions, activeFilters.value)) {
      ids.add(filter.id);
    }
  }
  return ids;
});

const isFilterActive = (filter: SavedFilter) => {
  return activeFilterIds.value.has(filter.id);
};

// Safe computed for saved filters
const safeSavedFilters = computed(() => {
  return Array.isArray(savedFilters.value) ? savedFilters.value : [];
});

// Saved filters UI state
const showSaveFilterModal = ref(false);
const showEditFilterModal = ref(false);
const editingFilter = ref<SavedFilter | null>(null);
const draggingFilterId = ref<number | null>(null);

// Compact mode setting (layout_mode === 'compact')
const { entries: categoryEntries } = useCategoryOrder();
const { mode: sidebarSortMode, setMode: setSidebarSortMode } = useSidebarSort();
const sortMenuRef = ref<HTMLElement | null>(null);
const showSortMenu = ref(false);
const currentSidebarSortLabel = computed(() => t(`sidebar.order.${sidebarSortMode.value}`));

const compactMode = computed(() => {
  return settings.value.layout_mode === 'compact';
});

// Initialize settings on mount
onMounted(async () => {
  try {
    await fetchSettings();
    await fetchSavedFilters();
  } catch (e) {
    console.error('Error loading settings in FeedList:', e);
  }

  // Listen for layout mode changes
  window.addEventListener('layout-mode-changed', handleLayoutModeChange);
  // Listen for category expansion events
  window.addEventListener('categories-expanded', handleCategoriesExpanded);
  document.addEventListener('click', handleSortMenuClickOutside);
});

// Handle layout mode changes
function handleLayoutModeChange() {
  fetchSettings().catch((e) => {
    console.error('Error re-fetching settings after layout mode change:', e);
  });
}

// Handle categories expanded event
function handleCategoriesExpanded() {
  // Reload openCategories from localStorage
  const savedCategories = localStorage.getItem('openCategories');
  if (savedCategories) {
    const categories = JSON.parse(savedCategories);
    openCategories.value = new Set(categories);
  }
}

onUnmounted(() => {
  window.removeEventListener('layout-mode-changed', handleLayoutModeChange);
  window.removeEventListener('categories-expanded', handleCategoriesExpanded);
  document.removeEventListener('click', handleSortMenuClickOutside);
  if (autoExpandTimeout) clearTimeout(autoExpandTimeout);
});

function handleSortMenuClickOutside(event: MouseEvent) {
  if (
    showSortMenu.value &&
    event.target instanceof Node &&
    !sortMenuRef.value?.contains(event.target)
  ) {
    showSortMenu.value = false;
  }
}

function closeSidebarSortMenu() {
  showSortMenu.value = false;
  sortMenuRef.value?.querySelector('button')?.focus({ preventScroll: true });
}

function dismissSidebarSortMenu(event: KeyboardEvent) {
  if (!showSortMenu.value) return;
  event.stopPropagation();
  event.preventDefault();
  closeSidebarSortMenu();
}

async function toggleSidebarSortMenu(event: MouseEvent) {
  if (showSortMenu.value) return closeSidebarSortMenu();
  showSortMenu.value = true;
  if (event.detail !== 0) return;
  await nextTick();
  sortMenuRef.value?.querySelector<HTMLButtonElement>('[aria-pressed="true"]')?.focus({ preventScroll: true });
}

function selectSidebarSortMode(mode: string) {
  closeSidebarSortMenu();
  void setSidebarSortMode(mode);
}

// Edit mode for drag reordering
const isEditMode = ref(false);

// Local state to track if user is actively dragging
const isDragging = ref(false);
let dropHandled = false;

function toggleEditMode() {
  isEditMode.value = !isEditMode.value;
}

const {
  contentOptionsFeed,
  viewChoiceFeed,
  tree,
  categoryUnreadCounts,
  feedUnreadCounts,
  toggleCategory,
  isCategoryOpen: checkIsCategoryOpen,
  searchQuery,
  onFeedContextMenu,
  onCategoryContextMenu,
  openCategories,
} = useSidebar();

// Track if we should collapse after selection
let shouldCollapseAfterSelection = false;

// Watch for feed/category selection to auto-collapse
watch(
  () => store.currentFeedId,
  (newVal, oldVal) => {
    // Only collapse if:
    // 1. Not pinned
    // 2. Is currently expanded
    // 3. The change was triggered by user action (not initial load or programmatic change)
    // 4. We haven't just collapsed (prevent double-collapse)
    if (!props.isPinned && props.isExpanded && shouldCollapseAfterSelection && newVal !== oldVal) {
      shouldCollapseAfterSelection = false;
      setTimeout(() => {
        emit('collapse');
      }, 200);
    }
  }
);

watch(
  () => store.currentCategory,
  (newVal, oldVal) => {
    // Only collapse if:
    // 1. Not pinned
    // 2. Is currently expanded
    // 3. The change was triggered by user action
    // 4. We haven't just collapsed
    if (!props.isPinned && props.isExpanded && shouldCollapseAfterSelection && newVal !== oldVal) {
      shouldCollapseAfterSelection = false;
      setTimeout(() => {
        emit('collapse');
      }, 200);
    }
  }
);

// Mark that we should collapse after a feed/category is selected
function handleFeedOrCategorySelect() {
  if (!props.isPinned) {
    shouldCollapseAfterSelection = true;
  }
}

// Wrapper functions for feed/category selection
function handleSelectFeed(feedId: number) {
  handleFeedOrCategorySelect();
  store.setFeed(feedId);
}

function handleSelectCategory(category: string) {
  handleFeedOrCategorySelect();
  store.setCategory(category);
}

// Drag and drop functionality
const {
  draggingFeedId,
  dragOverCategory,
  dropPreview,
  onDragStart,
  onDragEnd,
  onDragOver: onDragOverComposable,
  onDragLeave: onDragLeaveComposable,
  onDrop,
} = useDragDrop();

// Handle drag events
function handleDragStart(feedId: number, event: Event) {
  if (sidebarSortMode.value !== 'manual') {
    event.preventDefault();
    window.showToast(t('sidebar.order.manualRequired'), 'info');
    return;
  }
  const feed = store.feeds?.find((f) => f.id === feedId);
  // FreshRSS feeds are moved on the server; feeds of other accounts stay put.
  if (feed?.is_freshrss_source && feed.sync_provider !== 'freshrss') {
    event.preventDefault();
    window.showToast(t('setting.freshrss.feedLocked'), 'info');
    return;
  }

  isDragging.value = true;
  dropHandled = false;
  onDragStart(feedId, event);
}

function handleDragEnd() {
  isDragging.value = false;
  onDragEnd();
}

function handleDragOver(categoryName: string, feedId: number | null, event: Event) {
  onDragOverComposable(categoryName, feedId, event);
}

function handleCategoryDragOver(categoryName: string, event: Event) {
  onDragOverComposable(categoryName, null, event);
}

function handleDragLeave(categoryName: string, event: Event) {
  onDragLeaveComposable(categoryName, event);
}

async function handleDrop(categoryName: string, feeds: any[]) {
  if (dropHandled) {
    return;
  }

  dropHandled = true;

  const draggedFeed = store.feeds?.find((f) => f.id === draggingFeedId.value);

  // Prevent dropping into FreshRSS categories
  const targetCategoryFeeds = feeds.filter(
    (f) => f.category === categoryName || (categoryName === 'uncategorized' && !f.category)
  );
  const hasFreshRSSFeedInTarget = targetCategoryFeeds.some((f) => f.is_freshrss_source);
  const isFreshRSSCategoryByName =
    categoryName.endsWith(' (FreshRSS)') || categoryName.match(/ \(FreshRSS \d+\)$/);

  if (draggedFeed && !draggedFeed.is_freshrss_source) {
    if (hasFreshRSSFeedInTarget || isFreshRSSCategoryByName) {
      window.showToast(t('setting.freshrss.feedLocked'), 'info');
      isDragging.value = false;
      return;
    }
  }

  if (draggedFeed && draggedFeed.is_freshrss_source) {
    if (!hasFreshRSSFeedInTarget && !isFreshRSSCategoryByName && targetCategoryFeeds.length > 0) {
      window.showToast(t('setting.freshrss.feedLocked'), 'info');
      isDragging.value = false;
      return;
    }
  }

  try {
    const result = await onDrop(categoryName, feeds);

    if (result.success) {
      await store.fetchFeeds();
      if (result.outcome && draggedFeed) syncedEdits.announce(result.outcome, draggedFeed);
      else window.showToast(t('modal.feed.feedReordered'), 'success');
    } else if (result.reason === 'mixed_category') {
      window.showToast(t('setting.freshrss.feedLocked'), 'info');
    } else {
      window.showToast(t('common.errors.reorderingFeed') + ': ' + result.error, 'error');
    }
  } finally {
    isDragging.value = false;
  }
}

// Auto-expand collapsed categories when dragging over them
let autoExpandTimeout: ReturnType<typeof setTimeout> | null = null;
watch(dragOverCategory, (newCategory) => {
  if (autoExpandTimeout) {
    clearTimeout(autoExpandTimeout);
    autoExpandTimeout = null;
  }

  if (newCategory && isDragging.value) {
    const isClosed = !checkIsCategoryOpen(newCategory);

    if (isClosed) {
      autoExpandTimeout = setTimeout(() => {
        if (dragOverCategory.value === newCategory && isDragging.value) {
          toggleCategory(newCategory);
        }
      }, 300);
    }
  }
});

watch(draggingFeedId, (newValue, oldValue) => {
  if (oldValue !== null && newValue === null && !dropHandled) {
    setTimeout(() => {
      isDragging.value = false;
    }, 100);
  }
});

// Drawer type based on current filter
const drawerType = computed(() => {
  switch (store.currentFilter) {
    case 'all':
    case 'unread':
    case 'favorites':
    case 'readLater':
    case 'imageGallery':
      return 'feeds';
    default:
      return 'feeds';
  }
});

// Filter tree based on current filter
const filteredTree = computed(() => {
  if (drawerType.value !== 'feeds' || !tree.value) return { tree: {}, uncategorized: [] };

  const imageModeOnly = store.currentFilter === 'imageGallery';
  const view = store.currentView;
  // The gallery lists every image-mode feed; elsewhere the sidebar follows the view.
  const visible = (f: Feed) =>
    imageModeOnly ? !!f.is_image_mode : view === 'all' || store.feedViews.get(f.id) === view;

  // Filter feeds in categories
  const filteredTree: Record<string, any> = {};

  const treeData = tree.value.tree || {};
  for (const [name, data] of Object.entries(treeData)) {
    const filteredFeeds = data._feeds.filter(visible);

    // Filter children recursively
    const filterChildren = (children: Record<string, any>): Record<string, any> => {
      const result: Record<string, any> = {};
      for (const [childName, childData] of Object.entries(children)) {
        const childFeeds = childData._feeds.filter(visible);
        const childChildren = filterChildren(childData._children);

        if (childFeeds.length > 0 || Object.keys(childChildren).length > 0) {
          result[childName] = {
            ...childData,
            _feeds: childFeeds,
            _children: childChildren,
          };
        }
      }
      return result;
    };

    const filteredChildren = filterChildren(data._children);

    if (filteredFeeds.length > 0 || Object.keys(filteredChildren).length > 0) {
      filteredTree[name] = {
        ...data,
        _feeds: filteredFeeds,
        _children: filteredChildren,
      };
    }
  }

  // Filter uncategorized feeds
  const uncategorizedFeeds = tree.value?.uncategorized || [];
  const filteredUncategorized = uncategorizedFeeds.filter(visible);

  return {
    tree: filteredTree,
    uncategorized: filteredUncategorized,
  };
});

const openCommandPalette = () => window.dispatchEvent(new CustomEvent('toggle-command-palette'));

// Accessible name of the sidebar region.
const drawerTitle = computed(() => t('sidebar.feedList.feeds'));
// Visible heading: the active view.
const viewTitle = computed(() =>
  store.currentFilter === 'imageGallery'
    ? t('sidebar.activity.imageGallery')
    : t(`sidebar.view.${store.currentView}`)
);
const isViewEmpty = computed(
  () =>
    !searchQuery.value &&
    store.feeds.length > 0 &&
    Object.keys(filteredTree.value.tree).length === 0 &&
    filteredTree.value.uncategorized.length === 0
);

function handleClose() {
  // Always allow closing, regardless of pinned state
  // Pinned state only affects positioning, not ability to close
  emit('collapse');
}

function handleTogglePin() {
  if (props.isPinned) {
    emit('unpin');
  } else {
    emit('pin');
  }
}

// Saved filters functions
async function applySavedFilter(filter: SavedFilter) {
  // Check if this filter is currently applied
  const isCurrentlyActive = isFilterActive(filter);

  if (isCurrentlyActive) {
    // Cancel the filter if clicking the currently applied one
    activeFilters.value = [];
    await fetchFilteredArticles([]);
  } else {
    // Apply the filter
    const conditions = parseConditions(filter.conditions);
    activeFilters.value = conditions;
    await fetchFilteredArticles(conditions);
  }
}

async function handleSaveFilter(name: string, conditions: FilterCondition[]) {
  try {
    const result = await createSavedFilter(name, conditions);
    if (result) {
      window.showToast(t('sidebar.savedFilters.filterSaved'), 'success');
      await fetchSavedFilters();
    }
  } catch (e) {
    // Show the error message from server
    const errorMessage = e instanceof Error ? e.message : t('sidebar.savedFilters.saveFailed');
    window.showToast(errorMessage, 'error');
  }
}

async function handleEditFilter(name: string, conditions: FilterCondition[]) {
  if (!editingFilter.value) return;

  const success = await updateSavedFilter(editingFilter.value.id, name, conditions);
  if (success) {
    window.showToast(t('sidebar.savedFilters.filterUpdated'), 'success');
    await fetchSavedFilters();
    closeEditModal();
  } else {
    window.showToast(t('sidebar.savedFilters.updateFailed'), 'error');
  }
}

async function handleDeleteFilter(filter: SavedFilter) {
  const confirmed = await window.showConfirm({
    title: t('sidebar.savedFilters.deleteConfirmTitle'),
    message: t('sidebar.savedFilters.deleteConfirmMessage', { name: filter.name }),
    isDanger: true,
  });

  if (confirmed) {
    const success = await deleteSavedFilter(filter.id);
    if (success) {
      window.showToast(t('sidebar.savedFilters.filterDeleted'), 'success');
      await fetchSavedFilters();
    } else {
      window.showToast(t('sidebar.savedFilters.deleteFailed'), 'error');
    }
  }
}

// Handle saved filter context menu using global context menu system
function onFilterContextMenu(event: MouseEvent, filter: SavedFilter) {
  event.preventDefault();
  event.stopPropagation();

  const menuItems = [
    {
      label: t('common.edit'),
      action: 'edit',
      icon: 'PhPencil',
    },
    {
      label: t('common.delete'),
      action: 'delete',
      icon: 'PhTrash',
      danger: true,
    },
  ];

  window.dispatchEvent(
    new CustomEvent('open-context-menu', {
      detail: {
        x: event.clientX,
        y: event.clientY,
        subject: filter.name,
        items: menuItems,
        data: filter,
        callback: handleFilterAction,
      },
    })
  );
}

async function handleFilterAction(action: string, filter: SavedFilter) {
  switch (action) {
    case 'edit':
      editingFilter.value = filter;
      showEditFilterModal.value = true;
      break;
    case 'delete':
      await handleDeleteFilter(filter);
      break;
  }
}

function openSaveModal() {
  showSaveFilterModal.value = true;
}

function closeSaveModal() {
  showSaveFilterModal.value = false;
}

function openEditModal(filter: SavedFilter) {
  editingFilter.value = filter;
  showEditFilterModal.value = true;
}

function closeEditModal() {
  showEditFilterModal.value = false;
  editingFilter.value = null;
}

// Drag and drop for saved filters
function handleFilterDragStart(filterId: number) {
  draggingFilterId.value = filterId;
}

function handleFilterDragEnd() {
  draggingFilterId.value = null;
}
</script>

<template>
  <Transition
    enter-active-class="transition-all duration-300 ease-[cubic-bezier(0.4,0,0.2,1)]"
    enter-from-class="opacity-0 -translate-x-5"
    enter-to-class="opacity-100 translate-x-0"
    leave-active-class="transition-all duration-300 ease-[cubic-bezier(0.4,0,0.2,1)]"
    leave-from-class="opacity-100 translate-x-0"
    leave-to-class="opacity-0 -translate-x-5"
  >
    <div
      v-if="isExpanded || isPinned"
      role="complementary"
      :aria-label="drawerTitle"
      class="unified-sidebar w-[280px] min-w-[280px] max-w-[80vw] md:w-[280px] md:min-w-[280px] flex flex-col h-full flex-shrink-0 relative feed-drawer-width z-20"
      :class="
        isPinned
          ? 'bg-surface-sidebar border-r border-line-subtle'
          : 'overlay-surface feed-drawer-floating'
      "
    >
      <!-- Header: active view and sidebar actions -->
      <div class="sidebar-header">
        <h2 class="sidebar-header__title" :title="viewTitle">
          {{ viewTitle }}
        </h2>
        <div class="flex shrink-0 items-center gap-0.5">
          <!-- Command palette -->
          <button
            type="button"
            class="sidebar-icon-btn"
            :title="withShortcut(t('commandPalette.open'), 'commandPalette')"
            :aria-label="t('commandPalette.open')"
            @click="openCommandPalette"
          >
            <PhCommand :size="16" />
          </button>
          <!-- Pin/Unpin Button -->
          <button
            type="button"
            class="sidebar-icon-btn"
            :aria-pressed="isPinned"
            :title="isPinned ? t('sidebar.feedList.unpin') : t('sidebar.feedList.pin')"
            @click="handleTogglePin"
          >
            <PhPushPinSlash v-if="isPinned" :size="16" />
            <PhPushPin v-else :size="16" />
          </button>
          <div
            ref="sortMenuRef"
            v-if="drawerType === 'feeds'"
            class="relative"
            @keydown.esc="dismissSidebarSortMenu"
            @keydown.enter.stop
            @keydown.space.stop
          >
            <button
              type="button"
              class="sidebar-icon-btn"
              :title="`${t('sidebar.order.sort')}: ${currentSidebarSortLabel}`"
              :aria-label="t('sidebar.order.sort')"
              :aria-expanded="showSortMenu"
              @click="toggleSidebarSortMenu"
            >
              <PhSortAscending :size="16" />
            </button>
            <Transition
              enter-active-class="transition duration-100 ease-out"
              enter-from-class="-translate-y-1 opacity-0"
              enter-to-class="translate-y-0 opacity-100"
              leave-active-class="transition duration-75 ease-in"
              leave-from-class="translate-y-0 opacity-100"
              leave-to-class="-translate-y-1 opacity-0"
            >
              <div
                v-if="showSortMenu"
                class="overlay-popover absolute right-0 top-full z-30 w-48 p-1.5"
              >
                <button
                  v-for="mode in sidebarSortModes"
                  :key="mode"
                  type="button"
                  class="overlay-menu-item"
                  :aria-pressed="sidebarSortMode === mode"
                  @click="selectSidebarSortMode(mode)"
                >
                  <PhCheck
                    :size="14"
                    class="shrink-0"
                    :class="sidebarSortMode === mode ? 'opacity-100' : 'opacity-0'"
                  />
                  <span>{{ t(`sidebar.order.${mode}`) }}</span>
                </button>
              </div>
            </Transition>
          </div>
          <!-- Collapse Button -->
          <button
            type="button"
            class="sidebar-icon-btn"
            :title="withShortcut(t('sidebar.activity.collapseFeedList'), 'toggleFeedList')"
            :aria-label="t('sidebar.activity.collapseFeedList')"
            @click="handleClose"
          >
            <PhSidebarSimple :size="16" />
          </button>
        </div>
      </div>

      <div class="shrink-0 px-2 pb-2">
        <SidebarViewSwitcher />
      </div>
      <div class="shrink-0 border-b border-line-subtle px-2 pb-2">
        <SidebarSmartLists />
      </div>

      <!-- Drawer Content -->
      <div class="flex-1 overflow-hidden flex flex-col">
        <!-- Feeds Drawer (for all filters including imageGallery) -->
        <template v-if="drawerType === 'feeds'">
          <!-- Search Box -->
          <div class="shrink-0 px-2 py-2">
            <div class="list-search-row sidebar-search">
              <div class="relative min-w-0 flex-1">
                <input
                  v-model="searchQuery"
                  type="text"
                  :aria-label="t('common.search.searchFeeds')"
                  :placeholder="t('common.search.searchFeeds')"
                  class="list-search-input list-search-input--with-icon"
                />
                <button
                  v-if="searchQuery"
                  type="button"
                  :aria-label="t('common.clear')"
                  :title="t('common.clear')"
                  class="list-search-clear list-search-clear--with-icon"
                  @click="searchQuery = ''"
                >
                  <PhX :size="12" />
                </button>
                <span class="list-search-icon" aria-hidden="true">
                  <PhMagnifyingGlass :size="16" />
                </span>
              </div>
              <!-- Edit Toggle Button -->
              <button
                type="button"
                class="list-search-action"
                :title="isEditMode ? t('common.done') : t('common.edit')"
                :aria-pressed="isEditMode"
                @click="toggleEditMode"
              >
                <PhPencil v-if="!isEditMode" :size="16" />
                <PhCheck v-else :size="16" />
              </button>
            </div>
          </div>

          <!-- Categories List -->
          <div
            class="categories-list sidebar-hover-scrollbar flex-1 overflow-y-auto overflow-x-hidden px-1"
          >
            <div v-if="isViewEmpty && !isDragging" class="sidebar-empty" role="status">
              <p class="font-medium text-text-secondary">
                {{ t('sidebar.view.emptyTitle', { view: viewTitle }) }}
              </p>
              <p class="mt-1 text-xs text-text-tertiary">{{ t('sidebar.view.emptyHint') }}</p>
            </div>
            <SidebarCategory
              v-for="[name, data] in categoryEntries(filteredTree.tree)"
              :key="name"
              :name="name"
              :feeds="data._feeds"
              :children="data._children"
              :level="0"
              :is-open="checkIsCategoryOpen(name)"
              :is-active="store.currentCategory === name"
              :unread-count="categoryUnreadCounts[name] || 0"
              :current-feed-id="store.currentFeedId"
              :feed-unread-counts="feedUnreadCounts"
              :category-counts="categoryUnreadCounts"
              :category-entries="categoryEntries"
              :is-drag-over="dragOverCategory === name"
              :is-edit-mode="isEditMode"
              :drop-preview="dropPreview"
              :dragging-feed-id="draggingFeedId"
              :drag-over-path="dragOverCategory"
              :is-category-open="checkIsCategoryOpen"
              :compact-mode="compactMode"
              @toggle="() => toggleCategory(name)"
              @select-category="() => handleSelectCategory(name)"
              @select-feed="(feedId: number) => handleSelectFeed(feedId)"
              @category-context-menu="(e: MouseEvent) => onCategoryContextMenu(e, name)"
              @child-toggle="toggleCategory"
              @child-select-category="(category: string) => handleSelectCategory(category)"
              @child-context-menu="(e: MouseEvent, path: string) => onCategoryContextMenu(e, path)"
              @feed-context-menu="onFeedContextMenu"
              @dragstart="(feedId: number, e: Event) => handleDragStart(feedId, e)"
              @dragend="handleDragEnd"
              @feed-drag-over="handleDragOver"
              @category-drag-over="
                (categoryName: string, e: Event) => handleCategoryDragOver(categoryName, e)
              "
              @dragleave="(categoryName: string, e: Event) => handleDragLeave(categoryName, e)"
              @drop="handleDrop"
            />

            <!-- Uncategorized -->
            <SidebarCategory
              v-if="filteredTree.uncategorized.length > 0 || isDragging"
              :name="t('sidebar.feedList.uncategorized')"
              :feeds="filteredTree.uncategorized"
              :is-open="
                checkIsCategoryOpen('uncategorized') ||
                (filteredTree.uncategorized.length === 0 && isDragging)
              "
              :is-active="store.currentCategory === ''"
              :is-uncategorized="true"
              :unread-count="categoryUnreadCounts['uncategorized'] || 0"
              :current-feed-id="store.currentFeedId"
              :feed-unread-counts="feedUnreadCounts"
              :category-counts="categoryUnreadCounts"
              :category-entries="categoryEntries"
              :is-drag-over="dragOverCategory === 'uncategorized'"
              :is-edit-mode="isEditMode"
              :drop-preview="dropPreview"
              :dragging-feed-id="draggingFeedId"
              :drag-over-path="dragOverCategory"
              :is-category-open="checkIsCategoryOpen"
              :compact-mode="compactMode"
              @toggle="toggleCategory('uncategorized')"
              @select-category="(path: string) => handleSelectCategory(path)"
              @select-feed="(feedId: number) => handleSelectFeed(feedId)"
              @category-context-menu="(e: MouseEvent) => onCategoryContextMenu(e, 'uncategorized')"
              @feed-context-menu="onFeedContextMenu"
              @dragstart="(feedId: number, e: Event) => handleDragStart(feedId, e)"
              @dragend="handleDragEnd"
              @feed-drag-over="handleDragOver"
              @category-drag-over="
                (categoryName: string, e: Event) => handleCategoryDragOver(categoryName, e)
              "
              @dragleave="(categoryName: string, e: Event) => handleDragLeave(categoryName, e)"
              @drop="handleDrop"
            />
          </div>

          <!-- Saved Filters Section - positioned at bottom, only show when viewing All Articles -->
          <div
            v-if="
              store.currentFilter === 'all' && (hasActiveFilters || safeSavedFilters.length > 0)
            "
            class="flex-shrink-0 max-h-[50%] flex flex-col border-t border-border"
          >
            <!-- Saved Filters Header -->
            <div
              :class="[
                'flex-shrink-0 transition-colors duration-200 bg-bg-secondary cursor-default flex items-center justify-between',
                compactMode ? 'px-1.5 sm:px-2 py-1 sm:py-1.5' : 'px-3 py-1.5 sm:px-3 sm:py-2',
              ]"
            >
              <div class="flex items-center gap-1.5 sm:gap-2">
                <span class="font-semibold text-xs sm:text-sm text-text-secondary">
                  {{ t('sidebar.savedFilters.title') }}
                </span>
              </div>

              <!-- Save Current Filter Button -->
              <button
                :class="[
                  'bg-transparent border-0 cursor-pointer text-text-secondary rounded transition-all duration-200 flex items-center justify-center hover:not(:disabled):bg-bg-tertiary hover:not(:disabled):text-accent disabled:opacity-40 disabled:cursor-not-allowed',
                  'w-8 h-8',
                ]"
                :disabled="!hasActiveFilters"
                :title="
                  !hasActiveFilters
                    ? t('sidebar.savedFilters.conditionsRequired')
                    : t('sidebar.savedFilters.saveCurrentFilter')
                "
                @click="openSaveModal"
              >
                <PhFloppyDisk :size="18" />
              </button>
            </div>

            <!-- Saved Filters List -->
            <div
              :class="[
                'sidebar-hover-scrollbar flex-1 overflow-y-auto min-h-0',
                compactMode ? 'py-0.5 sm:py-1' : 'pt-1 pb-1 sm:pt-1.5 sm:pb-1.5',
              ]"
            >
              <SavedFilterItem
                v-for="filter in safeSavedFilters"
                :key="filter.id"
                :filter="filter"
                :is-active="isFilterActive(filter)"
                :is-dragging="draggingFilterId === filter.id"
                :is-edit-mode="isEditMode"
                :compact-mode="compactMode"
                @click="applySavedFilter(filter)"
                @contextmenu="onFilterContextMenu($event, filter)"
                @dragstart="handleFilterDragStart(filter.id)"
                @dragend="handleFilterDragEnd"
                @edit="openEditModal"
                @delete="handleDeleteFilter"
              />
            </div>
          </div>
        </template>
      </div>

      <SidebarFooter />
    </div>
  </Transition>

  <!-- Save Filter Modal (Teleported to body) -->
  <Teleport to="body">
    <SavedFilterModal
      :show="showSaveFilterModal"
      :current-filters="currentFiltersValue"
      @close="closeSaveModal"
      @save="handleSaveFilter"
    />
  </Teleport>

  <!-- Edit Filter Modal (Teleported to body) -->
  <Teleport to="body">
    <SavedFilterModal
      :show="showEditFilterModal"
      :edit-filter="editingFilter"
      @close="closeEditModal"
      @save="handleEditFilter"
    />
  </Teleport>
  <Teleport to="body">
    <FeedViewDialog v-if="viewChoiceFeed" :feed="viewChoiceFeed" @close="viewChoiceFeed = null" />
  </Teleport>
  <Teleport to="body">
    <BaseModal
      v-if="contentOptionsFeed"
      size="lg"
      :loading="extraction?.saving"
      :before-close="() => !extraction?.saving"
      @close="contentOptionsFeed = null"
    >
      <template #header>
        <h3 class="text-base font-semibold sm:text-lg">{{ t('modal.feed.contentOptions') }}</h3>
        <p class="mt-1 break-words text-sm text-text-secondary">{{ contentOptionsFeed.title }}</p>
      </template>
      <div class="px-4 py-3 sm:px-5 sm:py-4">
        <FeedContentOptions ref="extraction" :feed-id="contentOptionsFeed.id" standalone />
      </div>
      <template #footer>
        <ModalFooter
          :secondary-button="{ label: t('common.close'), disabled: extraction?.saving }"
          :primary-button="{ label: t('modal.feed.saveContentOptions'), disabled: !extraction?.canSave, loading: extraction?.saving }"
          @secondary-click="contentOptionsFeed = null"
          @primary-click="extraction?.save()"
        />
      </template>
    </BaseModal>
  </Teleport>
</template>

<style scoped>
.sidebar-header {
  display: flex;
  min-height: 2.75rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.375rem 0.5rem 0.375rem 0.875rem;
}

.sidebar-header__title {
  margin: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: calc(0.9375rem * var(--ui-font-scale, 1));
  font-weight: 600;
  color: var(--text-primary);
}

.sidebar-icon-btn {
  display: flex;
  width: 1.75rem;
  height: 1.75rem;
  align-items: center;
  justify-content: center;
  border-radius: var(--radius-sm);
  color: var(--text-secondary);
  transition:
    background-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.sidebar-icon-btn:hover {
  background-color: var(--surface-hover);
  color: var(--text-primary);
}

.sidebar-icon-btn[aria-pressed='true'] {
  color: var(--accent-color);
}

.sidebar-search {
  overflow: hidden;
  border-radius: var(--radius-md);
  background-color: var(--surface-hover);
}

.sidebar-search .list-search-input {
  background-color: transparent;
}

.sidebar-empty {
  margin: 1rem 0.75rem;
  padding: 1rem;
  border: 1px dashed var(--line-strong);
  border-radius: var(--radius-lg);
  font-size: calc(0.8125rem * var(--ui-font-scale, 1));
  text-align: center;
}

.feed-drawer-floating {
  border-radius: 0 var(--overlay-dialog-radius) var(--overlay-dialog-radius) 0;
}

.sidebar-hover-scrollbar {
  scrollbar-gutter: stable;
}

.sidebar-hover-scrollbar::-webkit-scrollbar {
  width: 10px;
}

.sidebar-hover-scrollbar::-webkit-scrollbar-button {
  display: none;
  width: 0;
  height: 0;
}

.sidebar-hover-scrollbar::-webkit-scrollbar-track {
  background: transparent;
}

.sidebar-hover-scrollbar::-webkit-scrollbar-thumb {
  background-color: transparent;
  background-clip: padding-box;
  border: 3px solid transparent;
  border-radius: 9999px;
}

.sidebar-hover-scrollbar:hover::-webkit-scrollbar-thumb,
.sidebar-hover-scrollbar:focus-within::-webkit-scrollbar-thumb {
  background-color: var(--scrollbar-thumb);
}

.sidebar-hover-scrollbar::-webkit-scrollbar-thumb:hover {
  background-color: var(--scrollbar-thumb-hover);
}

/* Responsive width for feed drawer on medium screens */
@media (max-width: 1400px) {
  .feed-drawer-width {
    width: 240px !important;
    min-width: 240px !important;
  }
}

@media (max-width: 767px) {
  .feed-drawer-width {
    width: min(17rem, calc(100vw - 3.25rem)) !important;
    min-width: min(17rem, calc(100vw - 3.25rem)) !important;
  }
}
</style>
